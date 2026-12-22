// Package plantest provides media libraries and fake media backends for playback and download tests.
package plantest

import (
	"context"
	"encoding/json"
	"errors"
	"iter"
	"net/netip"
	"os"
	"path/filepath"
	"strconv"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/mmcdole/kivo/internal/activity"
	"github.com/mmcdole/kivo/internal/auth"
	"github.com/mmcdole/kivo/internal/cachedir"
	"github.com/mmcdole/kivo/internal/catalog"
	"github.com/mmcdole/kivo/internal/catalog/catalogtest"
	"github.com/mmcdole/kivo/internal/config"
	"github.com/mmcdole/kivo/internal/events"
	"github.com/mmcdole/kivo/internal/id"
	"github.com/mmcdole/kivo/internal/markers"
	"github.com/mmcdole/kivo/internal/media"
	"github.com/mmcdole/kivo/internal/mediaplan"
	"github.com/mmcdole/kivo/internal/previews"
	"github.com/mmcdole/kivo/internal/query"
	"github.com/mmcdole/kivo/internal/store"
	"github.com/mmcdole/kivo/internal/subtitles"
	"github.com/mmcdole/kivo/internal/transcode"
	"github.com/mmcdole/kivo/internal/users"
	"github.com/mmcdole/kivo/internal/userstate"
)

var ctx = context.Background()

var LAN = netip.MustParseAddr("192.168.1.20")

// Every2s is a complete keyframe index with a keyframe every 2 seconds.
type Every2s struct{}

func (Every2s) Keyframes(context.Context, string) ([]media.Keyframe, bool, error) {
	var out []media.Keyframe
	for t := time.Duration(0); t < 3*time.Hour; t += 2 * time.Second {
		out = append(out, media.Keyframe{Time: t})
	}
	return out, true, nil
}

// InstantMedia yields every fragment at once: one per 2 s keyframe for
// copied video, and one per grid step for encoded video. The transcode
// package's own tests cover its job mechanics. An accelerator listed in
// Busy fails as its job starts. With FailAfter set, every encoded job
// fails after that many fragments.
type InstantMedia struct {
	Mu        sync.Mutex
	Busy      map[media.Accelerator]bool
	Fail      error // when set, every job fails as it starts, with this kind of error
	FailKind  error // midstream failure, defaults to ErrEncoderFailed
	FailAfter int
	requests  []media.TranscodeRequest
	Converts  []media.ConvertRequest
	Hold      chan struct{} // conversions wait until it's closed
}

func (m *InstantMedia) Transcode(ctx context.Context, req media.TranscodeRequest) (media.Output, error) {
	m.Mu.Lock()
	defer m.Mu.Unlock()
	m.requests = append(m.requests, req)
	if m.Busy[req.Accelerator] {
		return nil, &media.Error{Op: "transcode", Kind: media.ErrEncoderBusy}
	}
	if m.Fail != nil {
		return nil, &media.Error{Op: "transcode", Kind: m.Fail}
	}
	o := &instantOutput{failKind: m.FailKind, start: req.Start, step: 2 * time.Second, split: req.Video.Codec != "" && len(req.Audio) > 0 && !req.MuxedAudio}
	if req.Video.Codec != media.Copy {
		o.step, o.failAfter = req.SegmentDuration, m.FailAfter
	}
	return o, nil
}

// Convert writes the source's name and the video's codec once Hold is
// closed. It fails the same way a transcode would.
func (m *InstantMedia) Convert(ctx context.Context, req media.ConvertRequest) error {
	m.Mu.Lock()
	m.Converts = append(m.Converts, req)
	busy, fail, hold := m.Busy[req.Accelerator], m.Fail, m.Hold
	m.Mu.Unlock()
	if hold != nil {
		select {
		case <-hold:
		case <-ctx.Done():
			return &media.Error{Op: "convert", Kind: media.ErrCancelled}
		}
	}
	if busy {
		return &media.Error{Op: "convert", Kind: media.ErrEncoderBusy}
	}
	if fail != nil {
		return &media.Error{Op: "convert", Kind: fail}
	}
	req.Reached(time.Hour)
	return os.WriteFile(req.Dst, []byte(req.Path+" as "+string(req.Video.Codec)), 0o644)
}

func (m *InstantMedia) Last() media.TranscodeRequest {
	m.Mu.Lock()
	defer m.Mu.Unlock()
	return m.requests[len(m.requests)-1]
}

type instantOutput struct {
	start, step time.Duration
	failKind    error
	failAfter   int
	split       bool // the audio is apart from the video, as the media package splits it
}

func (o *instantOutput) Init() (media.Init, error) {
	init := media.Init{Data: []byte("init")}
	if o.split {
		init.Audio = []byte("audio init")
	}
	return init, nil
}
func (o *instantOutput) Segments() iter.Seq2[media.Segment, error] {
	return func(yield func(media.Segment, error) bool) {
		n := 0
		for t := o.start; t < 2*time.Hour; t += o.step {
			if n++; o.failAfter > 0 && n > o.failAfter {
				kind := o.failKind
				if kind == nil {
					kind = media.ErrEncoderFailed
				}
				yield(media.Segment{}, &media.Error{Op: "transcode", Kind: kind})
				return
			}
			seg := media.Segment{Start: t, Data: []byte("x")}
			if o.split {
				seg.Audio = []byte("a")
			}
			if !yield(seg, nil) {
				return
			}
		}
	}
}
func (o *instantOutput) Cues(int) ([]media.Cue, error)  { return nil, nil }
func (o *instantOutput) Pause() error                   { return nil }
func (o *instantOutput) Resume() error                  { return nil }
func (o *instantOutput) Diagnostics() media.Diagnostics { return media.Diagnostics{} }
func (o *instantOutput) Close() error                   { return nil }

// QSV is an Intel GPU, as the accelerator test reports it. It encodes
// H.264 and HEVC, and tone-maps and draws subtitles on the accelerator.
var QSV = media.Caps{
	Accelerator: "qsv:/dev/dri/renderD128", Backend: media.QSV, Name: "Intel UHD Graphics 630",
	Encoders: []media.EncoderCaps{{Codec: media.H264, GOP: media.GridGOP}, {Codec: media.HEVC, GOP: media.FixedGOP}},
	Decoders: []media.VideoFormat{{Codec: media.H264, BitDepth: 8}, {Codec: media.HEVC, BitDepth: 10}},
	ToneMap:  media.OnAccelerator, BurnIn: media.OnAccelerator,
}

var CPU = media.Caps{Backend: media.Software, Name: "CPU", Encoders: []media.EncoderCaps{{Codec: media.H264, GOP: media.GridGOP}}, ToneMap: media.OnCPU, BurnIn: media.OnCPU}

type FakeAccelerators struct {
	Caps media.Capabilities
	// Later, when set, replaces Caps after the first call.
	Later *media.Capabilities
	Calls atomic.Int32
}

func (h *FakeAccelerators) Capabilities() media.Capabilities {
	if h.Calls.Add(1) > 1 && h.Later != nil {
		return *h.Later
	}
	return h.Caps
}

// noMedia is the media for markers, previews and subtitles. The tasks they
// ask for are dropped, so it never reads a file.
type noMedia struct{}

func (noMedia) Sample(context.Context, media.SampleRequest) (media.Sample, error) {
	return media.Sample{}, errors.ErrUnsupported
}
func (noMedia) Chromaprint(context.Context) bool { return false }
func (noMedia) Capabilities() media.Capabilities { return media.Capabilities{} }
func (noMedia) Previews(context.Context, media.PreviewsRequest) (media.Previews, error) {
	return media.Previews{}, errors.ErrUnsupported
}
func (noMedia) Subtitles(context.Context, media.SubtitlesRequest) error { return errors.ErrUnsupported }

// ExtractMedia is the subtitles package's media. It writes each requested
// track as ffmpeg would, or fails with fail, and counts the reads. While
// hold is set, a read waits for it to close.
type ExtractMedia struct {
	mu    sync.Mutex
	fail  error
	hold  chan struct{}
	reads int
}

func (m *ExtractMedia) Subtitles(_ context.Context, req media.SubtitlesRequest) error {
	m.mu.Lock()
	m.reads++
	fail, hold := m.fail, m.hold
	m.mu.Unlock()
	if hold != nil {
		<-hold
	}
	if fail != nil {
		return fail
	}
	for _, t := range req.Tracks {
		body := map[media.SubtitleFormat]string{
			media.SRT: "1\n00:00:01,000 --> 00:00:02,000\nHello\n",
			media.ASS: "[Events]\nFormat: Layer, Start, End, Style, Name, MarginL, MarginR, MarginV, Effect, Text\nDialogue: 0,0:00:01.00,0:00:02.00,Default,,0,0,0,,Hi\n",
		}[t.Format]
		if err := os.WriteFile(t.Path, []byte(body), 0o644); err != nil {
			return err
		}
	}
	return nil
}

func (m *ExtractMedia) Set(fail error, hold chan struct{}) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.fail, m.hold = fail, hold
}

func (m *ExtractMedia) Count() int {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.reads
}

// Fixture shares a catalog, user and media services across the services under test.
type Fixture struct {
	T          *testing.T
	Media      *InstantMedia
	Accel      *FakeAccelerators
	Builder    *catalogtest.Builder
	Users      *users.Service
	Activity   *activity.Service
	Auth       *auth.Service
	State      *userstate.Service
	Cfg        *config.Store
	Transcoder *transcode.Transcoder
	// Markers gives plays their chapters and markers, and drops the tasks
	// a play asks for.
	Markers *markers.Service
	// Subtitles and Previews give plays what they prepared and made. That's
	// nothing, unless a test puts it in cache with Extract or makePreviews,
	// or a download has the subtitles package extract it through
	// Extractions.
	Subtitles   *subtitles.Service
	Extractions *ExtractMedia
	Previews    *previews.Service
	Requested   *requests // the files the subtitles service was asked to prepare

	Cache        string // the cache/ directory of subtitles and previews
	TranscodeDir string // where the transcoder keeps each play's segments
	SubDir       string // where downloaded subtitles are kept

	Bus    *events.Bus // the service's event bus
	Sub    *events.Sub // receives every event on bus
	Caller auth.Caller
	Folder id.ID
}

// Published returns the events of the given kind published since the
// last call, and drops the others.
func (f *Fixture) Published(kind events.Kind) []events.Event {
	var out []events.Event
	for len(f.Sub.C()) > 0 {
		if e := <-f.Sub.C(); e.Kind == kind {
			out = append(out, e)
		}
	}
	return out
}

// FreeSpace returns transcode options for a disk with free bytes free. Zero
// reads the real disk.
func FreeSpace(free uint64) transcode.Options {
	if free == 0 {
		return transcode.Options{}
	}
	return transcode.Options{Free: func(string) (uint64, error) { return free, nil }}
}

// New returns a Fixture whose transcode disk has free bytes free.
// Zero reads the real disk.
func New(t *testing.T, free uint64) *Fixture {
	t.Helper()
	f := &Fixture{T: t, Builder: catalogtest.New(t), Media: &InstantMedia{Busy: map[media.Accelerator]bool{}}, Accel: &FakeAccelerators{}, Requested: &requests{}, Bus: events.NewBus()}
	t.Cleanup(f.Bus.Close)
	f.Sub = f.Bus.Subscribe(func(events.Scope) bool { return true })
	t.Cleanup(f.Sub.Close)
	f.Users = users.New(f.Builder.DB)
	var err error
	if f.Cfg, err = config.Open(ctx, f.Builder.DB, config.Options{}); err != nil {
		t.Fatal(err)
	}
	f.Activity = activity.New(f.Builder.DB, events.NewBus())
	f.Auth = auth.New(f.Builder.DB, auth.Deps{Users: f.Users, Settings: f.Cfg, Activity: f.Activity})
	iss, err := f.Auth.Setup(ctx, auth.SignInRequest{Username: "admin", Password: "correct horse battery", RemoteIP: LAN, Kind: auth.SessionBrowser})
	if err != nil {
		t.Fatal(err)
	}
	f.Caller = iss.Session.Caller()
	f.State = userstate.New(f.Builder.DB, userstate.Deps{Catalog: f.Builder.Catalog, Settings: f.Cfg, Activity: f.Activity, Events: events.NewBus()})
	f.TranscodeDir = filepath.Join(t.TempDir(), "tc")
	opt := FreeSpace(free)
	opt.Keys = Every2s{}
	if f.Transcoder, err = transcode.New(transcode.Deps{Media: f.Media, Dir: f.TranscodeDir, Downloads: filepath.Join(t.TempDir(), "downloads")}, opt); err != nil {
		t.Fatal(err)
	}
	f.Cache, f.SubDir, f.Extractions = t.TempDir(), t.TempDir(), &ExtractMedia{}
	cache := cachedir.New(f.Cache)
	f.Markers = markers.New(f.Builder.DB, markers.Deps{Catalog: f.Builder.Catalog, Media: noMedia{}, Tasks: Discard{}, Cache: cache})
	f.Subtitles = subtitles.New(f.Builder.DB, subtitles.Deps{
		Catalog: f.Builder.Catalog, Settings: f.Cfg, Media: f.Extractions, Tasks: f.Requested, Cache: cache, SubtitleDir: f.SubDir,
	})
	f.Previews = previews.New(f.Builder.DB, previews.Deps{Catalog: f.Builder.Catalog, Media: noMedia{}, Tasks: Discard{}, Cache: cache})
	_, f.Folder = f.Builder.Library(catalog.Movies)
	return f
}

// FolderOf returns the folder of a new library of kind, for the works the
// fixture's movies library doesn't hold.
func (f *Fixture) FolderOf(kind catalog.LibraryKind) id.ID {
	f.T.Helper()
	_, folder := f.Builder.Library(kind)
	return folder
}

// Movie adds a two-hour movie in container ("mkv" or "mp4") with H.264 and
// AAC, at the given bitrate.
func (f *Fixture) Movie(title, container string, bitrate int) catalogtest.Item {
	f.T.Helper()
	m := f.Builder.Movie(f.Folder, title, 2000)
	f.Probe(m.File, container, 2*time.Hour, bitrate)
	return m
}

func (f *Fixture) Probe(file id.ID, container string, dur time.Duration, bitrate int) {
	f.T.Helper()
	f.ProbeWith(file, container, dur, bitrate,
		media.Track{Index: 0, Kind: media.Video, Codec: "h264", Profile: "High", Width: 1920, Height: 1080, BitDepth: 8},
		media.Track{Index: 1, Kind: media.Audio, Codec: "aac", Channels: 2, Default: true},
	)
}

func (f *Fixture) Exec(q string, args ...any) {
	f.T.Helper()
	f.Builder.Write(func(ctx context.Context, tx *store.Tx) error { _, err := tx.ExecContext(ctx, q, args...); return err })
}

// HDRMovie adds a two-hour 4K HEVC Main 10 HDR10 movie in mkv, with AAC
// and the given subtitle tracks after it.
func (f *Fixture) HDRMovie(title string, subs ...media.Track) catalogtest.Item {
	f.T.Helper()
	m := f.Builder.Movie(f.Folder, title, 2000)
	tracks := append([]media.Track{
		{Index: 0, Kind: media.Video, Codec: "hevc", Profile: "Main 10", Width: 3840, Height: 2160, BitDepth: 10, Range: media.HDR10, FrameRate: 23.976},
		{Index: 1, Kind: media.Audio, Codec: "aac", Channels: 2, Default: true},
	}, subs...)
	f.ProbeWith(m.File, "mkv", 2*time.Hour, 40_000_000, tracks...)
	return m
}

func (f *Fixture) ProbeWith(file id.ID, container string, dur time.Duration, bitrate int, tracks ...media.Track) {
	f.T.Helper()
	names := map[string]string{"mkv": "matroska,webm", "mp4": "mov,mp4,m4a,3gp,3g2,mj2", "flac": "flac"}
	var stored []catalog.Track
	for _, t := range tracks {
		info, _ := json.Marshal(t)
		stored = append(stored, catalog.Track{Index: t.Index, Type: string(t.Kind), Codec: string(t.Codec), Language: t.Language, Title: t.Title, Default: t.Default, Forced: t.Forced, HearingImpaired: t.HearingImpaired, Info: info})
	}
	cur, err := f.Builder.Catalog.File(ctx, file)
	if err != nil {
		f.T.Fatal(err)
	}
	f.Builder.Write(func(ctx context.Context, tx *store.Tx) error {
		return f.Builder.Catalog.SetProbe(ctx, tx, file, cur.Generation, catalog.Probe{Summary: catalog.ProbeSummary{Container: names[container], Duration: dur, Bitrate: bitrate}, Tracks: stored})
	})
}

func (f *Fixture) Setting(fn func(*config.Settings)) {
	f.T.Helper()
	if err := f.Cfg.Update(ctx, func(s *config.Settings) error { fn(s); return nil }); err != nil {
		f.T.Fatal(err)
	}
}

// requests records the files the subtitles service was asked to extract
// first.
type requests struct {
	mu    sync.Mutex
	files []id.ID
}

func (r *requests) Enqueue(_ string, files ...id.ID) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.files = append(r.files, files...)
}

// Take returns the files asked for since the last call.
func (r *requests) Take() []id.ID {
	r.mu.Lock()
	defer r.mu.Unlock()
	files := r.files
	r.files = nil
	return files
}

// Extract puts a file's subtitles where the subtitles package keeps them
// once extracted. It writes each embedded subtitle track in the formats
// it's served in. Given a font, it also writes a list naming that font as
// the one the ASS track uses, and puts the font in the font store if
// stored is true. It returns the folder holding the subtitles.
func (f *Fixture) Extract(file id.ID, font string, stored bool) string {
	f.T.Helper()
	cf, err := f.Builder.Catalog.File(ctx, file)
	if err != nil {
		f.T.Fatal(err)
	}
	dir := cachedir.Results{Dir: filepath.Join(f.Cache, "subtitles")}.Path(file, cf.Generation)
	f.Put(dir, "", "")
	for _, t := range cf.Tracks {
		format, ok := media.Codec(t.Codec).SubtitleFormat()
		if !ok || media.TrackKind(t.Type) != media.Subtitle {
			continue
		}
		if format.Text() {
			f.Put(dir, strconv.Itoa(t.Index)+"."+media.VTT.Ext(), "")
		}
		if format == media.ASS || format == media.PGS {
			f.Put(dir, strconv.Itoa(t.Index)+"."+format.Ext(), "")
		}
	}
	if font != "" {
		f.Put(dir, "fonts.json", `["`+font+`"]`)
		if stored {
			f.Put(filepath.Join(f.Cache, "fonts", font[:2]), font, "")
		}
	}
	return dir
}

// Put writes a file named name in dir, creating dir first. An empty name
// only creates dir.
func (f *Fixture) Put(dir, name, data string) {
	f.T.Helper()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		f.T.Fatal(err)
	}
	if name == "" {
		return
	}
	if err := os.WriteFile(filepath.Join(dir, name), []byte(data), 0o644); err != nil {
		f.T.Fatal(err)
	}
}

// Stream returns the ID of a file's embedded track at a stream index. A
// negative index returns the zero ID, which means off.
func (f *Fixture) Stream(file id.ID, index int) id.ID {
	f.T.Helper()
	if index < 0 {
		return id.ID{}
	}
	cf, err := f.Builder.Catalog.File(ctx, file)
	if err != nil {
		f.T.Fatal(err)
	}
	for _, tr := range cf.Tracks {
		if tr.Index == index {
			return tr.ID
		}
	}
	f.T.Fatalf("no track %d in %+v", index, cf.Tracks)
	return id.ID{}
}

// Anime is a file with English and Japanese audio, and full, forced and
// SDH English subtitles.
func (f *Fixture) Anime(file id.ID) {
	f.T.Helper()
	f.ProbeWith(file, "mkv", 25*time.Minute, 4_000_000,
		media.Track{Index: 0, Kind: media.Video, Codec: "h264", Profile: "High", Width: 1920, Height: 1080, BitDepth: 8},
		media.Track{Index: 1, Kind: media.Audio, Codec: "aac", Channels: 2, Language: "eng", Default: true},
		media.Track{Index: 2, Kind: media.Audio, Codec: "aac", Channels: 2, Language: "jpn"},
		media.Track{Index: 3, Kind: media.Subtitle, Codec: "subrip", Language: "eng", Default: true},
		media.Track{Index: 4, Kind: media.Subtitle, Codec: "subrip", Language: "eng", Forced: true},
		media.Track{Index: 5, Kind: media.Subtitle, Codec: "subrip", Language: "eng", HearingImpaired: true},
	)
}

// Discard drops task requests so tests can run individual tasks themselves.
type Discard struct{}

func (Discard) Enqueue(string, ...id.ID) {}

// Detail loads the work page as seen by the viewer.
func (f *Fixture) Detail(v users.Viewer, work id.ID) *query.WorkDetail {
	f.T.Helper()
	d, err := query.New(f.Builder.DB).Detail(ctx, v, work)
	if err != nil {
		f.T.Fatal(err)
	}
	return &d
}

// Planner builds a planner with the fixture's current transcoder.
func (f *Fixture) Planner() *mediaplan.Planner {
	return mediaplan.New(mediaplan.Deps{Users: f.Users, Catalog: f.Builder.Catalog, Userstate: f.State, Settings: f.Cfg, Transcoder: f.Transcoder, Subtitles: f.Subtitles, Accelerators: f.Accel, Problems: f.Activity.RecordProblem})
}

// TwoVersions returns a film and a smaller version with Japanese audio and English subtitles.
func (f *Fixture) TwoVersions() (catalogtest.Item, id.ID, id.ID, id.ID) {
	f.T.Helper()
	m := f.Builder.Movie(f.Folder, "Akira", 1988)
	f.Anime(m.File)
	small := f.Builder.File(f.Folder, "Akira (1988)/Akira 576p.mkv")
	smallVersion := f.Builder.Version([]id.ID{small}, m.Work)
	f.ProbeWith(small, "mkv", 25*time.Minute, 1_500_000,
		media.Track{Index: 0, Kind: media.Video, Codec: "h264", Profile: "High", Width: 720, Height: 576, BitDepth: 8},
		media.Track{Index: 1, Kind: media.Audio, Codec: "aac", Channels: 2, Language: "eng", Default: true},
		media.Track{Index: 2, Kind: media.Audio, Codec: "aac", Channels: 2, Language: "jpn"},
		media.Track{Index: 3, Kind: media.Subtitle, Codec: "subrip", Language: "eng"},
	)
	return m, smallVersion, f.Stream(small, 2), f.Stream(small, 3)
}

// HasProblem reports whether the activity feed recorded the given problem.
func (f *Fixture) HasProblem(code string) bool {
	events, _, err := f.Activity.List(f.T.Context(), "", activity.Position{}, 20)
	if err != nil {
		f.T.Fatal(err)
	}
	for _, e := range events {
		if e.Kind == activity.ProblemRaised && e.Code == code {
			return true
		}
	}
	return false
}
