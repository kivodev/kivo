package downloads

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/mmcdole/kivo/internal/catalog"
	"github.com/mmcdole/kivo/internal/catalog/catalogtest"
	"github.com/mmcdole/kivo/internal/config"
	"github.com/mmcdole/kivo/internal/delivery"
	"github.com/mmcdole/kivo/internal/events"
	"github.com/mmcdole/kivo/internal/id"
	"github.com/mmcdole/kivo/internal/media"
	"github.com/mmcdole/kivo/internal/mediaplan"
	"github.com/mmcdole/kivo/internal/mediaplan/plantest"
	"github.com/mmcdole/kivo/internal/store"
	"github.com/mmcdole/kivo/internal/subtitles"
	"github.com/mmcdole/kivo/internal/tasks"
	"github.com/mmcdole/kivo/internal/transcode"
	"github.com/mmcdole/kivo/internal/users"
)

var ctx = context.Background()

type fixture struct {
	Viewer users.Viewer
	*plantest.Fixture
	dl     *Service
	runner *tasks.Runner
}

func (f *fixture) currentViewer() users.Viewer {
	f.T.Helper()
	v, err := f.Users.Viewer(ctx, f.Caller.User)
	if err != nil {
		f.T.Fatal(err)
	}
	return v
}

func newFixture(t *testing.T, free uint64) *fixture {
	t.Helper()
	f := &fixture{Fixture: plantest.New(t, free)}
	f.Viewer = f.currentViewer()
	f.dl = f.service(plantest.Discard{})
	return f
}

func (f *fixture) service(r tasks.Enqueuer) *Service {
	return New(f.Builder.DB, Deps{Planner: f.Planner(), Users: f.Users, Events: f.Bus, Catalog: f.Builder.Catalog,
		Transcoder: f.Transcoder, Markers: f.Markers, Tasks: r})
}

// iPhone is what an iPhone plays offline: MP4, H.264 and HEVC with HDR,
// AAC and Dolby Digital. It draws WebVTT and ASS itself.
var iPhone = plantest.Alike([]string{"mp4"}, true, []delivery.VideoEntry{plantest.Safari.Video[0], plantest.Safari.Video[1]},
	[]delivery.AudioEntry{{Codec: "aac", MaxChannels: 2}, {Codec: "ac3", MaxChannels: 2}, {Codec: "eac3", MaxChannels: 2}},
	plantest.VTTFile, plantest.ASSFile)

// downloads gives the fixture's service a task runner that prepares
// downloads and runs until the test ends.
func (f *fixture) downloads() {
	f.T.Helper()
	stop := f.runTasks()
	f.T.Cleanup(stop)
}

// runTasks gives the fixture a new service and a task runner with its
// tasks. It returns a function that stops the runner and waits for it,
// the way a stopping server does.
func (f *fixture) runTasks() (stop func()) {
	f.T.Helper()
	r := tasks.New(f.Builder.DB, f.Cfg, events.NewBus(), tasks.Options{})
	f.runner = r
	f.dl = f.service(r)
	r.AddGroups(f.dl.Tasks())
	runCtx, cancel := context.WithCancel(ctx)
	done := make(chan struct{})
	go func() { _ = r.Run(runCtx); close(done) }()
	return func() { cancel(); <-done }
}

// heardDownloads reports whether user's clients were told that their
// downloads changed. It waits out changed's interval.
func (f *fixture) heardDownloads(user id.ID) bool {
	deadline := time.After(3 * time.Second)
	for {
		select {
		case e := <-f.Sub.C():
			if e.Kind == events.DownloadsChanged && e.Scope.User == user {
				return true
			}
		case <-deadline:
			return false
		}
	}
}

func (f *fixture) download(work id.ID, quality string) (Status, error) {
	return f.dl.Request(ctx, f.Caller, f.Viewer, Request{Work: work, Caps: iPhone, Quality: quality})
}

func (f *fixture) mustDownload(work id.ID, quality string) Status {
	f.T.Helper()
	d, err := f.download(work, quality)
	if err != nil {
		f.T.Fatal(err)
	}
	return d
}

// await waits for a download to reach a state.
func (f *fixture) await(download id.ID, want State) Status {
	f.T.Helper()
	for deadline := time.Now().Add(5 * time.Second); ; time.Sleep(time.Millisecond) {
		d, err := f.dl.Status(ctx, f.Caller, download)
		if err != nil {
			f.T.Fatal(err)
		}
		if d.State == want {
			return d
		}
		if time.Now().After(deadline) {
			f.T.Fatalf("download %+v, want %s", d, want)
		}
	}
}

// onDisk writes a file's content where the catalog says it is, after
// moving its library's folder to a temporary one.
func (f *fixture) onDisk(file id.ID, content string) {
	f.T.Helper()
	f.Exec("UPDATE library_folder SET path = ? WHERE id = (SELECT folder_id FROM media_file WHERE id = ?)", f.T.TempDir(), file)
	cf, err := f.Builder.Catalog.File(ctx, file)
	if err != nil {
		f.T.Fatal(err)
	}
	p := cf.Path()
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		f.T.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
		f.T.Fatal(err)
	}
}

// sized sets a file's size, the way a scan records it.
func (f *fixture) sized(file id.ID, size int64) {
	f.Exec("UPDATE media_file SET size = ? WHERE id = ?", size, file)
}

func TestADownloadIsTheOriginalOrAConversion(t *testing.T) {
	f := newFixture(t, 0)
	f.downloads()
	// 3 Mbps over two hours is under 1080p's estimate.
	small := f.Movie("Heat", "mp4", 3_000_000)
	f.onDisk(small.File, "the movie")
	d := f.mustDownload(small.Work, "high")
	if d.State != Ready || d.Decision.Delivery != delivery.File || d.Quality != "high" {
		t.Fatalf("an mp4 smaller than the estimate: %+v", d)
	}
	// Its size and ETag come from the file on disk.
	if p := d.Parts[0]; p.Size != int64(len("the movie")) || p.ETag == "" || p.SHA256 != "" || d.Size != p.Size || !d.SizeExact {
		t.Fatalf("the original's part: %+v", d.Parts)
	}
	file, err := f.dl.File(ctx, f.Viewer, d.ID, 0)
	if err != nil || file.Type != "video/mp4" || file.ETag != d.Parts[0].ETag {
		t.Fatalf("the original: %+v %v", file, err)
	}

	// Asking again, as an app does when the answer was lost, returns the
	// same download.
	if again := f.mustDownload(small.Work, "high"); again.ID != d.ID {
		t.Fatalf("asked again: %s, then %s", d.ID, again.ID)
	}

	mkv := f.Movie("Ronin", "mkv", 3_000_000)
	d = f.mustDownload(mkv.Work, "high")
	if d.Decision.Delivery != delivery.Conversion || d.Decision.Summary() != delivery.DirectStream {
		t.Fatalf("an mkv for AVPlayer: %+v", d.Decision)
	}
	if _, err := f.dl.File(ctx, f.Viewer, d.ID, 0); err != nil && !errors.Is(err, mediaplan.ErrNotReady) {
		t.Fatalf("before it's ready: %v", err)
	}
	d = f.await(d.ID, Ready)
	p := d.Parts[0]
	if p.Size == 0 || len(p.SHA256) != 64 || p.ETag != `"`+p.SHA256+`"` || d.Size != p.Size || !d.SizeExact || d.Expires.Before(time.Now().Add(6*24*time.Hour)) {
		t.Fatalf("ready: %+v", d)
	}
	file, err = f.dl.File(ctx, f.Viewer, d.ID, 0)
	if err != nil || file.Type != "video/mp4" || file.ETag != p.ETag {
		t.Fatalf("file: %+v %v", file, err)
	}
	if b, _ := os.ReadFile(file.Path); !strings.HasSuffix(string(b), " as copy") {
		t.Fatalf("converted %q", b)
	}
	if entries, _ := os.ReadDir(f.TranscodeDir); len(entries) != 0 {
		t.Fatalf("a conversion touched the plays' segments: %v", entries)
	}
	if _, err := f.dl.File(ctx, f.Viewer, d.ID, 1); !errors.Is(err, mediaplan.ErrNotFound) {
		t.Fatalf("no second part: %v", err)
	}
}

func TestDownloadsArePreparedOneAtATimeInLine(t *testing.T) {
	f := newFixture(t, 0)
	f.Media.Hold = make(chan struct{})
	f.downloads()
	a := f.mustDownload(f.Movie("Heat", "mkv", 1).Work, "high")
	b := f.mustDownload(f.Movie("Ronin", "mkv", 1).Work, "high")
	c := f.mustDownload(f.Movie("Thief", "mkv", 1).Work, "high")
	f.await(a.ID, Preparing)
	if got := f.await(b.ID, Queued); got.Progress != 0 || got.Remaining != 0 {
		t.Fatalf("second in line: %+v", got)
	}
	f.await(c.ID, Queued)
	if !f.heardDownloads(f.Caller.User) {
		t.Fatal("the user didn't hear its downloads move")
	}
	if err := f.streamMovie(t, "Arrival"); err != nil {
		t.Fatalf("a stream beside a converting download: %v", err)
	}

	// Removing the first download stops it, and the next one takes its
	// place. Its conversion has stopped by the time Delete returns.
	if err := f.dl.Delete(ctx, f.Caller, a.ID); err != nil {
		t.Fatal(err)
	}
	f.dl.mu.Lock()
	_, still := f.dl.preparing[a.ID]
	f.dl.mu.Unlock()
	if still {
		t.Fatal("removed, its preparation is still running")
	}
	if _, err := f.dl.Status(ctx, f.Caller, a.ID); !errors.Is(err, mediaplan.ErrNotFound) {
		t.Fatalf("removed: %v", err)
	}
	f.await(b.ID, Preparing)
	f.await(c.ID, Queued)
	close(f.Media.Hold)
	f.await(b.ID, Ready)
	f.await(c.ID, Ready)
	var converted []string
	for _, r := range f.Media.Converts {
		converted = append(converted, filepath.Base(filepath.Dir(r.Path)))
	}
	if !slices.Equal(converted, []string{"Heat (2000)", "Ronin (2000)", "Thief (2000)"}) {
		t.Fatalf("converted in the order %v", converted)
	}
	if names, _ := f.Transcoder.Downloads(); len(names) != 2 {
		t.Fatalf("cache/downloads holds %v", names)
	}
}

// A download that settles tells its own user, and the user whose download
// starts next, but not another user whose download is still in line.
func TestASettledDownloadTellsOnlyItsUser(t *testing.T) {
	f := newFixture(t, 0)
	f.Media.Hold = make(chan struct{})
	defer close(f.Media.Hold)
	f.downloads()
	m, sub := f.subtitled()
	hold := make(chan struct{})
	f.Extractions.Set(nil, hold)
	a, err := f.dl.Request(ctx, f.Caller, f.Viewer, Request{Work: m.Work, SubtitleTrack: &sub, Caps: iPhone})
	if err != nil {
		t.Fatal(err)
	}
	b := f.mustDownload(f.Movie("Ronin", "mkv", 1).Work, "high")
	f.await(a.ID, Preparing)
	f.await(b.ID, Queued)

	// Another user's download waits behind both.
	var friend id.ID
	f.Builder.Write(func(ctx context.Context, tx *store.Tx) error {
		u, err := f.Users.CreateUser(ctx, tx, users.NewUser{Username: "friend", Grants: users.Grants{All: true}})
		friend = u.ID
		return err
	})
	f.Exec(`INSERT INTO download (id, user_id, session_id, work_id, version_id, request, delivered, state, created_at, queued_at)
		SELECT ?, ?, session_id, work_id, version_id, request, delivered, 'queued', created_at, queued_at + 3600000 FROM download WHERE id = ?`,
		id.New(), friend, b.ID)
	f.Published(events.DownloadsChanged)

	close(hold)
	f.await(a.ID, Ready)
	f.await(b.ID, Preparing)
	if !f.heardDownloads(f.Caller.User) {
		t.Fatal("the user didn't hear its downloads move")
	}
	if f.heardDownloads(friend) {
		t.Fatal("another user with a download in line heard of it")
	}
}

func TestAPreparingDownloadSaysHowLongItHasLeft(t *testing.T) {
	p := &preparation{total: time.Hour}
	if done, left := p.progressLocked(time.Now()); done != 0 || left != 0 {
		t.Fatalf("not started: %v %v", done, left)
	}
	now := time.Now()
	p.started, p.reached = now.Add(-5*time.Second), 6*time.Minute
	if done, left := p.progressLocked(now); done != 0.1 || left != 0 {
		t.Fatalf("too soon to tell: %v %v", done, left)
	}
	p.started = now.Add(-2 * time.Minute)
	if done, left := p.progressLocked(now); done != 0.1 || left != 18*time.Minute {
		t.Fatalf("a tenth in two minutes: %v %v", done, left)
	}
}

func TestAReadyConversionIsKeptUntilFetchedOrExpired(t *testing.T) {
	f := newFixture(t, 0)
	f.downloads()
	a := f.await(f.mustDownload(f.Movie("Heat", "mkv", 1).Work, "high").ID, Ready)
	b := f.await(f.mustDownload(f.Movie("Ronin", "mkv", 1).Work, "high").ID, Ready)
	fa, _ := f.dl.File(ctx, f.Viewer, a.ID, 0)
	fb, _ := f.dl.File(ctx, f.Viewer, b.ID, 0)

	// Ending a stream and pruning leave a ready conversion intact.
	t.Run("stream", func(t *testing.T) {
		if err := f.streamMovie(t, "Arrival"); err != nil {
			t.Fatal(err)
		}
	})
	if err := f.dl.Prune(ctx); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(fa.Path); err != nil {
		t.Fatalf("a ready conversion went: %v", err)
	}

	// The device has every file, so the server deletes its copy.
	if err := f.dl.Delete(ctx, f.Caller, a.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Dir(fa.Path)); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("fetched, its conversion is still there: %v", err)
	}

	// Seven days after the download is ready, the prune deletes it, along
	// with any conversion that has no download.
	f.Exec("UPDATE download SET settled_at = ?", time.Now().Add(-keepDownload-time.Hour).UnixMilli())
	stray := filepath.Join(filepath.Dir(filepath.Dir(fb.Path)), id.New().String())
	if err := os.Mkdir(stray, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := f.dl.Prune(ctx); err != nil {
		t.Fatal(err)
	}
	if _, err := f.dl.Status(ctx, f.Caller, b.ID); !errors.Is(err, mediaplan.ErrNotFound) {
		t.Fatalf("expired: %v", err)
	}
	if names, _ := f.Transcoder.Downloads(); len(names) != 0 {
		t.Fatalf("cache/downloads holds %v", names)
	}
}

func TestADownloadSurvivesARestart(t *testing.T) {
	f := newFixture(t, 0)
	f.Media.Hold = make(chan struct{})
	stop := f.runTasks()
	d := f.mustDownload(f.Movie("Heat", "mkv", 1).Work, "high")
	f.await(d.ID, Preparing)

	// Preparing is live progress. The durable queue is already ready for
	// a restart, even if the process stops without a final write.
	if row, err := f.dl.q.GetDownload(ctx, d.ID); err != nil || State(row.State) != Queued {
		t.Fatalf("stored state during conversion: %q, %v", row.State, err)
	}

	// The server stops partway through.
	stop()
	if got, _ := f.dl.Status(ctx, f.Caller, d.ID); got.State != Queued {
		t.Fatalf("stopped part way: %+v", got)
	}
	if names, _ := f.Transcoder.Downloads(); len(names) != 0 {
		t.Fatalf("a conversion cut short left %v", names)
	}

	// After the restart, its preparation starts again on its own.
	f.Media.Hold = nil
	f.downloads()
	got := f.await(d.ID, Ready)
	if got.Parts[0].SHA256 == "" || len(f.Media.Converts) != 2 {
		t.Fatalf("after a restart: %+v, %d conversions", got, len(f.Media.Converts))
	}
}

// Stop the worker after the encoder succeeds, while the transcoder
// still has to publish and hash the completed file.
type cancelAfterConvert struct {
	*plantest.InstantMedia
	cancel context.CancelFunc
}

func (m cancelAfterConvert) Convert(ctx context.Context, req media.ConvertRequest) error {
	err := m.InstantMedia.Convert(ctx, req)
	m.cancel()
	return err
}

func TestStoppingAfterConversionLeavesOnlyTheQueuedDownload(t *testing.T) {
	f := newFixture(t, 0)
	run, cancel := context.WithCancel(ctx)
	defer cancel()
	f.Transcoder = mustTranscoder(t, cancelAfterConvert{f.Media, cancel}, 0)
	f.dl = f.service(plantest.Discard{})
	d := f.mustDownload(f.Movie("Heat", "mkv", 1).Work, "high")
	if err := f.dl.prepare(run, d.ID); !errors.Is(err, context.Canceled) {
		t.Fatalf("stopping: %v", err)
	}
	if names, err := f.Transcoder.Downloads(); err != nil || len(names) != 0 {
		t.Fatalf("unpublished conversion left on disk: %v, %v", names, err)
	}
	f.await(d.ID, Queued)
	if err := f.dl.prepare(ctx, d.ID); err != nil {
		t.Fatal(err)
	}
	f.await(d.ID, Ready)
}

func TestConversionIsDiscardedWhenReadyCannotCommit(t *testing.T) {
	f := newFixture(t, 0)
	d := f.mustDownload(f.Movie("Heat", "mkv", 1).Work, "high")
	f.Exec(`CREATE TRIGGER reject_ready BEFORE UPDATE ON download WHEN NEW.state = 'ready'
		BEGIN SELECT RAISE(ABORT, 'reject ready'); END`)
	if err := f.dl.prepare(ctx, d.ID); err == nil || !strings.Contains(err.Error(), "reject ready") {
		t.Fatalf("writing ready: %v", err)
	}
	if names, err := f.Transcoder.Downloads(); err != nil || len(names) != 0 {
		t.Fatalf("unpublished conversion left on disk: %v, %v", names, err)
	}
	f.await(d.ID, Queued)
	f.Exec("DROP TRIGGER reject_ready")
	if err := f.dl.prepare(ctx, d.ID); err != nil {
		t.Fatal(err)
	}
	f.await(d.ID, Ready)
}

func TestAFailedDownloadSaysWhyAndRetries(t *testing.T) {
	f := newFixture(t, 0)
	f.downloads()
	f.Media.Fail = media.ErrEncoderFailed
	d := f.mustDownload(f.Movie("Heat", "mkv", 1).Work, "high")
	if got := f.await(d.ID, Failed); got.Reason != delivery.RefuseTranscodeFailed {
		t.Fatalf("failed: %+v", got)
	}
	if _, err := f.dl.File(ctx, f.Viewer, d.ID, 0); !errors.Is(err, mediaplan.ErrNotReady) {
		t.Fatalf("a failed conversion's file: %v", err)
	}
	f.Media.Mu.Lock()
	f.Media.Fail = nil
	f.Media.Mu.Unlock()
	again, err := f.dl.Retry(ctx, f.Caller, f.Viewer, d.ID)
	if err != nil || again.ID != d.ID || again.State == Failed || again.Reason != "" {
		t.Fatalf("retried: %+v %v", again, err)
	}
	f.await(d.ID, Ready)

	// A full disk is reported as the reason.
	f.Transcoder = mustTranscoder(t, f.Media, 1<<20)
	f.downloads()
	d = f.mustDownload(f.Movie("Ronin", "mkv", 1).Work, "high")
	if got := f.await(d.ID, Failed); got.Reason != delivery.RefuseStorageFull {
		t.Fatalf("a full disk: %+v", got)
	}
}

// An app asking again after an update, when it reports what it plays
// differently, gets the download it has. One asked for another way, at
// another quality or with other tracks, is a download of its own.
func TestAskingAgainWithOtherCapabilitiesReturnsTheSameDownload(t *testing.T) {
	f := newFixture(t, 0)
	f.Media.Hold = make(chan struct{})
	f.downloads()
	defer close(f.Media.Hold)
	m, sub := f.subtitled()
	d := f.mustDownload(m.Work, "standard")
	updated := iPhone
	updated.Audio = append(slices.Clone(iPhone.Audio), delivery.AudioEntry{Codec: "flac", MaxChannels: 2})
	again, err := f.dl.Request(ctx, f.Caller, f.Viewer, Request{Work: m.Work, Caps: updated, Quality: "standard"})
	if err != nil || again.ID != d.ID {
		t.Fatalf("asked again after an update: %s, then %s %v", d.ID, again.ID, err)
	}
	for name, r := range map[string]Request{
		"quality":  {Work: m.Work, Caps: iPhone, Quality: "high"},
		"subtitle": {Work: m.Work, Caps: iPhone, Quality: "standard", SubtitleTrack: &sub},
		"settings": {Work: m.Work, Caps: iPhone, Quality: "standard", Settings: delivery.Settings{BurnSubtitles: true}},
	} {
		if other, err := f.dl.Request(ctx, f.Caller, f.Viewer, r); err != nil || other.ID == d.ID {
			t.Errorf("asked with another %s: %s, then %s %v", name, d.ID, other.ID, err)
		}
	}
}

// A download in line is prepared with the audio and subtitle it chose when
// it was asked for, though its user prefers others by then.
func TestAQueuedDownloadKeepsItsTracksWhenPreferencesChange(t *testing.T) {
	f := newFixture(t, 0)
	a := f.dualAudioEpisode()
	f.Extract(a.file, "", false)
	d, err := f.dl.Request(ctx, f.Caller, f.Viewer, Request{Work: a.work, Caps: tv, Quality: "standard"})
	if err != nil || d.State != Queued || selectedOf(d.Decision, media.Audio) != a.eng || selectedOf(d.Decision, media.Subtitle) != a.signs {
		t.Fatalf("asked with no preference: %+v %v", d, err)
	}
	audio, subtitles, mode := "ja", "fr", users.SubtitlesAlways
	change := users.PlaybackChange{AudioLanguage: &audio, SubtitleLanguage: &subtitles, SubtitleMode: &mode}
	if err := f.Users.EditPreferences(ctx, f.Viewer, users.PreferencesChange{Playback: &change}); err != nil {
		t.Fatal(err)
	}
	viewer := f.currentViewer()
	pref, err := f.dl.deps.Planner.Preferred(ctx, viewer, f.Detail(viewer, a.work))
	if err != nil {
		t.Fatal(err)
	}
	for _, tr := range pref.Versions {
		if tr.Audio != a.jpn || tr.Subtitle != a.fre {
			t.Fatalf("a play now starts with %+v, want Japanese with French subtitles", tr)
		}
	}
	if err := f.dl.prepare(ctx, d.ID); err != nil {
		t.Fatal(err)
	}
	got := f.await(d.ID, Ready)
	if selectedOf(got.Decision, media.Audio) != a.eng || selectedOf(got.Decision, media.Subtitle) != a.signs {
		t.Fatalf("prepared with audio %v and subtitle %v, want the English %v and its signs %v",
			selectedOf(got.Decision, media.Audio), selectedOf(got.Decision, media.Subtitle), a.eng, a.signs)
	}
	if c := f.converts(); len(c) != 1 || len(c[0].Audio) != 1 || c[0].Audio[0].Language != "eng" {
		t.Fatalf("converted %+v", c)
	}

	// Subtitles chosen off stay off.
	off := id.ID{}
	d, err = f.dl.Request(ctx, f.Caller, f.Viewer, Request{Work: a.work, SubtitleTrack: &off, Caps: tv, Quality: "standard"})
	if err != nil {
		t.Fatal(err)
	}
	if err := f.dl.prepare(ctx, d.ID); err != nil {
		t.Fatal(err)
	}
	if got := f.await(d.ID, Ready); selectedOf(got.Decision, media.Subtitle) != off {
		t.Fatalf("subtitles off, prepared with %v", selectedOf(got.Decision, media.Subtitle))
	}
}

// A download whose version is gone when its turn comes fails, saying its
// file couldn't be read.
func TestADownloadWhoseVersionIsGoneFails(t *testing.T) {
	f := newFixture(t, 0)
	d := f.mustDownload(f.Movie("Heat", "mkv", 1).Work, "high")
	f.Exec("UPDATE download SET version_id = ?", id.New()) // as if the version was replaced by another
	if err := f.dl.prepare(ctx, d.ID); err != nil {
		t.Fatal(err)
	}
	if got := f.await(d.ID, Failed); got.Reason != delivery.RefuseSourceUnreadable {
		t.Fatalf("its version gone: %+v", got)
	}
}

func TestADownloadIsAskedForOnceItsRowCommits(t *testing.T) {
	f := newFixture(t, 0)
	asked := &asks{f: f}
	f.dl = f.service(asked)
	d := f.mustDownload(f.Movie("Heat", "mkv", 1).Work, "high")
	if got := asked.list(); len(got) != 1 || got[0] != TaskPrepareDownloads+" "+d.ID.String()+" seen" {
		t.Fatalf("asked %v", got)
	}

	// Startup will pick up the unfinished download.
	if open, err := f.dl.q.OpenDownloads(ctx); err != nil || !slices.Equal(open, []id.ID{d.ID}) {
		t.Fatalf("open downloads: %v %v", open, err)
	}
}

func TestAnUnreadableFileCanBeRetried(t *testing.T) {
	f := newFixture(t, 0)
	f.Media.Fail = media.ErrSourceUnreadable
	d := f.mustDownload(f.Movie("Heat", "mkv", 1).Work, "high")
	if err := f.dl.prepare(ctx, d.ID); err != nil {
		t.Fatal(err)
	}
	if got, _ := f.dl.Status(ctx, f.Caller, d.ID); got.State != Failed || got.Reason != delivery.RefuseSourceUnreadable {
		t.Fatalf("after preparation: %+v", got)
	}
	if open, _ := f.dl.q.OpenDownloads(ctx); slices.Contains(open, d.ID) {
		t.Fatalf("a failed download is still pending: %v", open)
	}
	f.Media.Fail = nil
	if got, err := f.dl.Retry(ctx, f.Caller, f.Viewer, d.ID); err != nil || got.State != Queued {
		t.Fatalf("retry: %+v, %v", got, err)
	}
	if err := f.dl.prepare(ctx, d.ID); err != nil {
		t.Fatal(err)
	}
	if got, err := f.dl.Status(ctx, f.Caller, d.ID); err != nil || got.State != Ready {
		t.Fatalf("after retry: %+v, %v", got, err)
	}
}

// asks records each request, with whether the download was already
// readable outside the transaction that created it.
type asks struct {
	f  *fixture
	mu sync.Mutex
	l  []string
}

func (a *asks) Enqueue(task string, items ...id.ID) {
	for _, i := range items {
		seen := "unseen"
		if _, err := a.f.dl.q.GetDownload(ctx, i); err == nil {
			seen = "seen"
		}
		a.mu.Lock()
		a.l = append(a.l, task+" "+i.String()+" "+seen)
		a.mu.Unlock()
	}
}

func (a *asks) list() []string {
	a.mu.Lock()
	defer a.mu.Unlock()
	return slices.Clone(a.l)
}

// mustTranscoder returns a transcoder for media on a disk with free bytes
// free.
func mustTranscoder(t *testing.T, m transcode.Media, free uint64) *transcode.Transcoder {
	t.Helper()
	opt := plantest.FreeSpace(free)
	opt.Keys = plantest.Every2s{}
	tc, err := transcode.New(transcode.Deps{Media: m, Dir: t.TempDir(), Downloads: t.TempDir()}, opt)
	if err != nil {
		t.Fatal(err)
	}
	return tc
}

// subtitled adds an MP4 movie with an embedded SubRip track, and returns
// the movie and the track. An iPhone downloads the movie as the original,
// with the track as a WebVTT file.
func (f *fixture) subtitled() (catalogtest.Item, id.ID) {
	f.T.Helper()
	m := f.Builder.Movie(f.Folder, "Heat", 1995)
	f.ProbeWith(m.File, "mp4", 2*time.Hour, 1_000_000,
		media.Track{Index: 0, Kind: media.Video, Codec: "h264", Profile: "High", Width: 1920, Height: 1080, BitDepth: 8},
		media.Track{Index: 1, Kind: media.Audio, Codec: "aac", Channels: 2, Default: true},
		media.Track{Index: 2, Kind: media.Subtitle, Codec: "subrip", Language: "eng"},
	)
	file, _ := f.Builder.Catalog.File(ctx, m.File)
	return m, file.Tracks[2].ID
}

// A download whose subtitle isn't extracted extracts it during
// preparation, showing the step, and asks for nothing.
func TestADownloadExtractsItsSubtitle(t *testing.T) {
	f := newFixture(t, 0)
	f.downloads()
	m, sub := f.subtitled()
	hold := make(chan struct{})
	release := sync.OnceFunc(func() { close(hold) })
	defer release()
	f.Extractions.Set(nil, hold)
	d, err := f.dl.Request(ctx, f.Caller, f.Viewer, Request{Work: m.Work, SubtitleTrack: &sub, Caps: iPhone})
	if err != nil {
		t.Fatal(err)
	}
	if d.Decision.Delivery != delivery.File || d.State == Ready || selectedOf(d.Decision, media.Subtitle) != sub {
		t.Fatalf("the original, its subtitle to extract: %+v", d)
	}
	f.await(d.ID, Preparing)
	for deadline := time.Now().Add(5 * time.Second); ; time.Sleep(time.Millisecond) {
		// The download reports its step. The runner counts the downloads.
		if items := f.runner.Activity(TaskPrepareDownloads); len(items) == 1 && items[d.ID].Step == StepExtractSubtitles {
			if items[d.ID].Done != 0 || items[d.ID].Total != 0 {
				t.Fatalf("its count: %+v", items[d.ID])
			}
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("items %+v, want the download extracting its subtitles", f.runner.Activity(TaskPrepareDownloads))
		}
	}
	release()
	d = f.await(d.ID, Ready)
	if i := slices.IndexFunc(d.ExternalSubtitles, func(s mediaplan.ExternalSubtitle) bool { return s.Track == sub }); i < 0 || !d.ExternalSubtitles[i].Ready || d.ExternalSubtitles[i].Format != "vtt" {
		t.Fatalf("its subtitle: %+v", d.ExternalSubtitles)
	}
	if _, err := f.dl.Subtitle(ctx, f.Viewer, d.ID, d.ExternalSubtitles[0].Name); err != nil {
		t.Fatal(err)
	}
	if n, asked := f.Extractions.Count(), f.Requested.Take(); n != 1 || len(asked) != 0 {
		t.Fatalf("extracted %d times, asked for %v", n, asked)
	}
}

// When a file's subtitle extraction failed for good, a download fails at
// once if it needs its own subtitle. If the failed track is another track
// it delivers as a file, the download goes without that track and doesn't
// read the file again.
func TestADownloadOfUnextractableSubtitlesDoesntWait(t *testing.T) {
	f := newFixture(t, 0)
	f.downloads()
	m, sub := f.subtitled()
	f.Extractions.Set(&media.Error{Op: "x", Kind: media.ErrUnsupported}, nil)
	if err := f.Subtitles.Prepare(ctx, m.File); !errors.Is(err, subtitles.ErrUnextractable) {
		t.Fatalf("prepare: %v", err)
	}
	f.Extractions.Set(nil, nil)

	start := time.Now()
	d, err := f.dl.Request(ctx, f.Caller, f.Viewer, Request{Work: m.Work, SubtitleTrack: &sub, Caps: iPhone})
	if err != nil {
		t.Fatal(err)
	}
	if got := f.await(d.ID, Failed); got.Reason != delivery.RefuseSubtitlesUnavailable {
		t.Fatalf("its own subtitle unextractable: %+v", got)
	}

	off := id.ID{}
	d, err = f.dl.Request(ctx, f.Caller, f.Viewer, Request{Work: m.Work, SubtitleTrack: &off, Caps: iPhone})
	if err != nil {
		t.Fatal(err)
	}
	got := f.await(d.ID, Ready)
	if i := slices.IndexFunc(got.ExternalSubtitles, func(s mediaplan.ExternalSubtitle) bool { return s.Track == sub }); i < 0 || got.ExternalSubtitles[i].Ready {
		t.Fatalf("another track unextractable: %+v", got.ExternalSubtitles)
	}
	if n := f.Extractions.Count(); n != 1 || time.Since(start) > 3*time.Second {
		t.Fatalf("read %d times, took %s", n, time.Since(start))
	}
}

func TestAskingForTheSameDownloadAtOnceKeepsOne(t *testing.T) {
	f := newFixture(t, 0)
	f.downloads()
	book := f.Builder.Work(catalog.WorkInput{Kind: catalog.KindBook, Title: "Dune"})
	file := f.Builder.File(f.FolderOf(catalog.Audiobooks), "Dune/Dune.m4b")
	f.Builder.Version([]id.ID{file}, book)
	f.ProbeWith(file, "mp4", 20*time.Hour, 64_000, media.Track{Index: 0, Kind: media.Audio, Codec: "aac", Channels: 2, Default: true})
	f.onDisk(file, "the book")

	// Taps that reach the server together, before any has its answer: the
	// database is busy writing while they arrive, so each looks for the
	// download before any has stored it.
	const taps = 3
	var mu sync.Mutex
	ids := map[id.ID]bool{}
	var wg sync.WaitGroup
	if err := f.Builder.DB.Write(ctx, func(context.Context, *store.Tx) error {
		for range taps {
			wg.Go(func() {
				d, err := f.download(book, "")
				if err != nil {
					t.Error(err)
					return
				}
				mu.Lock()
				ids[d.ID] = true
				mu.Unlock()
			})
		}
		time.Sleep(200 * time.Millisecond)
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	wg.Wait()
	if len(ids) != 1 {
		t.Fatalf("%d taps made %d downloads", taps, len(ids))
	}
}

func TestDownloadRefusals(t *testing.T) {
	f := newFixture(t, 0)
	f.downloads()
	book := f.Builder.Work(catalog.WorkInput{Kind: catalog.KindBook, Title: "Dune"})
	file := f.Builder.File(f.FolderOf(catalog.Audiobooks), "Dune/Dune.flac")
	f.Builder.Version([]id.ID{file}, book)
	f.ProbeWith(file, "flac", 20*time.Hour, 900_000, media.Track{Index: 0, Kind: media.Audio, Codec: "flac", Channels: 2, Default: true})
	_, err := f.download(book, "")
	var refused *mediaplan.RefusedError
	if !errors.As(err, &refused) || !errors.Is(err, mediaplan.ErrNotPlayable) || refused.Reason != delivery.RefuseFileUnplayable ||
		refused.Unmet == nil || *refused.Unmet != (delivery.Unmet{Field: "codec", Limit: "aac,ac3,eac3", Actual: "flac"}) {
		var unmet *delivery.Unmet
		if refused != nil {
			unmet = refused.Unmet
		}
		t.Fatalf("a book AVPlayer can't play: %v %+v", err, unmet)
	}
	d, err := f.dl.Request(ctx, f.Caller, f.Viewer, Request{Work: book, Caps: plantest.Alike([]string{"flac"}, false, nil, []delivery.AudioEntry{{Codec: "flac", MaxChannels: 2}}), Quality: "standard"})
	if err != nil || d.Decision.Delivery != delivery.File || d.State != Ready || d.Quality != "original" {
		t.Fatalf("a book the device plays is its original: %+v %v", d, err)
	}
}

func TestEstimateKeepsOriginalWhenConversionIsUnsupported(t *testing.T) {
	f := newFixture(t, 0)
	movie := f.HDRMovie("Dune")
	caps := plantest.Alike([]string{"mkv", "mp4"}, false, []delivery.VideoEntry{{Codec: "hevc", Profiles: []string{"Main 10"}, HDR: []media.DynamicRange{media.HDR10}}}, []delivery.AudioEntry{{Codec: "aac", MaxChannels: 2}})
	got, err := f.dl.Estimate(ctx, f.Caller, f.Viewer, caps, delivery.Settings{}, []mediaplan.Selection{{Work: movie.Work}})
	if err != nil {
		t.Fatal(err)
	}
	if e := got[0]; !e.Playable || len(e.Options) != 1 || e.Options[0].Quality != "original" || !e.Options[0].AsIs {
		t.Fatalf("HEVC-only device: %+v", e)
	}
}

func TestEstimates(t *testing.T) {
	f := newFixture(t, 0)
	f.downloads()
	// 2 hours at 5 Mbps is 4.5 GB.
	heat := f.Movie("Heat", "mp4", 5_000_000)
	f.sized(heat.File, 4_500_000_000)
	book := f.Builder.Work(catalog.WorkInput{Kind: catalog.KindBook, Title: "Dune"})
	bookFile := f.Builder.File(f.FolderOf(catalog.Audiobooks), "Dune/Dune.m4b")
	f.Builder.Version([]id.ID{bookFile}, book)
	f.ProbeWith(bookFile, "mp4", 20*time.Hour, 64_000, media.Track{Index: 0, Kind: media.Audio, Codec: "aac", Channels: 2, Default: true})
	f.sized(bookFile, 576_000_000)
	gone := id.New()

	got, err := f.dl.Estimate(ctx, f.Caller, f.Viewer, iPhone, delivery.Settings{}, []mediaplan.Selection{{Work: heat.Work}, {Work: book}, {Work: gone}})
	if err != nil {
		t.Fatal(err)
	}
	stereo := int64(2*time.Hour/time.Second) * 128_000 / 8
	want := []EstimateOption{
		{Quality: "original", Size: 4_500_000_000, AsIs: true, Delivery: delivery.File},
		{Quality: "high", Size: 4_500_000_000, AsIs: true, Delivery: delivery.File},
		{Quality: "standard", Size: int64(2*time.Hour/time.Second)*3_000_000/8 + stereo, Delivery: delivery.Conversion},
	}
	if e := got[0]; !e.Playable || e.Version != heat.Version || !slices.Equal(e.Options, want) {
		t.Fatalf("a movie:\n got %+v\nwant %+v", e, want)
	}
	if e := got[1]; !e.Playable || !slices.Equal(e.Options, []EstimateOption{{Quality: "original", Size: 576_000_000, AsIs: true, Delivery: delivery.File}}) {
		t.Fatalf("a book: %+v", e)
	}
	if e := got[2]; e.Playable || len(e.Options) != 0 {
		t.Fatalf("a work that isn't there: %+v", e)
	}

	// The Standard estimate is what a Standard download says before it's
	// ready: the most it can come to.
	d := f.mustDownload(heat.Work, "standard")
	if d.Decision.Delivery != delivery.Conversion || d.Size != want[2].Size || d.SizeExact {
		t.Fatalf("a Standard download: %+v", d)
	}
}

func TestAConversionOnABusyAcceleratorRunsOnTheCPU(t *testing.T) {
	f := newFixture(t, 0)
	f.Accel.Caps = media.Capabilities{Tested: true, Accelerators: []media.Caps{plantest.QSV}, CPU: plantest.CPU}
	f.Media.Busy[plantest.QSV.Accelerator] = true
	f.Setting(func(s *config.Settings) { s.VideoTranscodeLimit = 1 })
	f.downloads()
	d := f.mustDownload(f.HDRMovie("Dune").Work, "high")
	if v, _ := d.Decision.Selected("video"); v.Method() != delivery.Transcode || v.Video.Codec != media.HEVC || v.Video.Bitrate != 8_000_000 {
		t.Fatalf("decided %+v", v)
	}
	d = f.await(d.ID, Ready)
	f.Media.Mu.Lock()
	first, retry := f.Media.Converts[0], f.Media.Converts[len(f.Media.Converts)-1]
	f.Media.Mu.Unlock()
	if first.Accelerator != plantest.QSV.Accelerator || retry.Accelerator != "" || retry.Video.Codec != media.H264 {
		t.Fatalf("on the GPU %+v, then %+v", first, retry)
	}
	if !f.HasProblem("gpuFailed") {
		t.Fatal("missing accelerator failure in the activity feed")
	}
	// Once ready, it reports the codec and encoder its file was made with.
	if v, _ := d.Decision.Selected("video"); v.Codec != media.H264 || v.Video.Codec != media.H264 || v.Encoder != "CPU" {
		t.Fatalf("ready, it reports %s by %q, want the H.264 the CPU encoded", v.Codec, v.Encoder)
	}
	// A conversion doesn't count as one of the server's video transcodes.
	if err := f.streamMovie(t, "Arrival"); err != nil {
		t.Fatalf("a stream beside a converted download: %v", err)
	}
}

func TestAvailability(t *testing.T) {
	f := newFixture(t, 0)
	heat, ronin := f.Movie("Heat", "mp4", 1), f.Movie("Ronin", "mp4", 1)
	check := func(v users.Viewer, want ...bool) {
		t.Helper()
		got, err := f.dl.Available(ctx, v, []KeptVersion{
			{heat.Work, heat.Version},
			{heat.Work, ronin.Version}, // a version of another work
			{ronin.Work, id.New()},     // a deleted version
		})
		if err != nil || !slices.Equal(got, want) {
			t.Fatalf("available %v %v, want %v", got, err, want)
		}
	}
	check(f.Viewer, true, false, false)

	other, _ := f.Builder.Library(catalog.Movies)
	if err := f.Users.Update(ctx, id.ID{}, f.Caller.User, users.Change{Grants: &users.Grants{Libraries: []id.ID{other}}}); err != nil {
		t.Fatal(err)
	}
	check(f.currentViewer(), false, false, false)
	if err := f.Users.Update(ctx, id.ID{}, f.Caller.User, users.Change{Grants: &users.Grants{All: true}}); err != nil {
		t.Fatal(err)
	}
}

// selectedOf is the track of a kind a decision selected, or the zero ID.
func selectedOf(d delivery.Decision, kind media.TrackKind) id.ID {
	t, _ := d.Selected(kind)
	return t.Track
}

func TestDownloadsPrepareTwoAtOnceOnAnAccelerator(t *testing.T) {
	f := newFixture(t, 0)
	if n := f.dl.preparingAtOnce(config.Settings{}); n != 1 {
		t.Fatalf("on the CPU: %d", n)
	}
	f.Accel.Caps = media.Capabilities{Tested: true, Accelerators: []media.Caps{plantest.QSV}, CPU: plantest.CPU}
	if n := f.dl.preparingAtOnce(config.Settings{}); n != 2 {
		t.Fatalf("on an accelerator: %d", n)
	}
	f.Setting(func(s *config.Settings) { s.Accelerator = config.AcceleratorNone })
	if n := f.dl.preparingAtOnce(config.Settings{}); n != 1 {
		t.Fatalf("with acceleration off: %d", n)
	}
}

// The Tasks page shows the current step and how many downloads are
// still queued or running. Recovery picks up pending work after restart.
func TestTheTasksPageCountsOutstandingDownloads(t *testing.T) {
	f := newFixture(t, 0)
	f.Media.Hold = make(chan struct{})
	r := tasks.New(f.Builder.DB, f.Cfg, events.NewBus(), tasks.Options{})
	f.runner = r
	f.dl = f.service(r)
	r.AddGroups(f.dl.Tasks())
	// All three are asked for before the runner starts, so they're in
	// line when the first is prepared.
	var last Status
	for _, title := range []string{"Heat", "Ronin", "Thief"} {
		last = f.mustDownload(f.Movie(title, "mkv", 1).Work, "high")
	}
	runCtx, cancel := context.WithCancel(ctx)
	done := make(chan struct{})
	go func() { _ = r.Run(runCtx); close(done) }()
	stop := func() { cancel(); <-done }

	type report struct {
		Step string
		Left int
	}
	status := func() tasks.RequestStatus {
		all, err := f.runner.Tasks(ctx)
		if err != nil {
			t.Fatal(err)
		}
		for _, s := range all {
			if s.Name == TaskPrepareDownloads && len(s.Requests) > 0 {
				return s.Requests[0]
			}
		}
		return tasks.RequestStatus{}
	}
	// at waits until the nth conversion has begun, or until the task is
	// idle when n is 0, then checks what the task reports.
	at := func(n int, want report) {
		t.Helper()
		for deadline := time.Now().Add(5 * time.Second); ; time.Sleep(time.Millisecond) {
			f.Media.Mu.Lock()
			converts := len(f.Media.Converts)
			f.Media.Mu.Unlock()
			s := status()
			if n == 0 && s.Count == 0 || n > 0 && converts == n && s.Step == StepConvert {
				got := report{s.Step, s.Count}
				if got != want {
					t.Errorf("conversion %d: %+v, want %+v", n, got, want)
				}
				return
			}
			if time.Now().After(deadline) {
				t.Fatalf("waiting for conversion %d: %+v", n, s)
			}
		}
	}
	// next lets the conversion in flight finish and holds the next one.
	next := func() {
		f.Media.Mu.Lock()
		was := f.Media.Hold
		f.Media.Hold = make(chan struct{})
		f.Media.Mu.Unlock()
		close(was)
	}

	at(1, report{StepConvert, 3})
	next()
	at(2, report{StepConvert, 2})
	next()
	at(3, report{StepConvert, 1})
	next()
	f.await(last.ID, Ready)
	at(0, report{})

	f.mustDownload(f.Movie("Sicario", "mkv", 1).Work, "high")
	at(4, report{StepConvert, 1})
	next()
	at(0, report{})

	// The server stops while one download converts and another waits.
	first := f.mustDownload(f.Movie("Collateral", "mkv", 1).Work, "high")
	f.mustDownload(f.Movie("Insider", "mkv", 1).Work, "high")
	f.await(first.ID, Preparing)
	at(5, report{StepConvert, 2})
	stop()
	f.downloads()
	at(6, report{StepConvert, 2})
	next()
	at(7, report{StepConvert, 1})
	next()
	at(0, report{})
}

func TestAnotherWorksVersionIsNotFound(t *testing.T) {
	f := newFixture(t, 0)
	heat := f.Movie("Heat", "mp4", 8_000_000)
	ronin := f.Movie("Ronin", "mp4", 8_000_000)
	v := f.currentViewer()
	if _, err := f.dl.Request(ctx, f.Caller, v, Request{Work: heat.Work, Version: ronin.Version, Caps: iPhone}); !errors.Is(err, mediaplan.ErrNotFound) {
		t.Fatalf("downloading another work's version: %v", err)
	}
}

func TestAChosenTrackNamesItsVersion(t *testing.T) {
	f := newFixture(t, 0)
	m, smallVersion, audio, _ := f.TwoVersions()
	var off id.ID
	// A download must resolve the same version even with subtitles explicitly off.
	download := Request{Work: m.Work, AudioTrack: &audio, SubtitleTrack: &off, Caps: iPhone}
	d, err := f.dl.Request(ctx, f.Caller, f.Viewer, download)
	if err != nil {
		t.Fatal(err)
	}
	if d.Version != smallVersion || selectedOf(d.Decision, media.Audio) != audio || !selectedOf(d.Decision, media.Subtitle).IsZero() {
		t.Fatalf("download with audio and subtitles off: version %v, tracks %+v", d.Version, d.Decision.Tracks)
	}
	download.Version = m.Version
	if _, err := f.dl.Request(ctx, f.Caller, f.Viewer, download); !errors.Is(err, mediaplan.ErrNotFound) {
		t.Fatalf("download with another version's track: %v", err)
	}
}

func TestDownloadStopsServingReassignedVersion(t *testing.T) {
	f := newFixture(t, 0)
	m := f.Movie("Heat", "mp4", 1)
	f.onDisk(m.File, "movie")
	d := f.mustDownload(m.Work, "high")
	other := f.Movie("Ronin", "mp4", 1)
	f.Builder.Version([]id.ID{f.Builder.File(f.Folder, "Heat alternate.mp4")}, m.Work)
	f.Builder.Version([]id.ID{m.File}, other.Work)
	if ok, err := f.dl.deps.Planner.Visible(ctx, f.Viewer, m.Work); err != nil || !ok {
		t.Fatalf("original work must remain visible: %v", err)
	}
	if _, err := f.dl.File(ctx, f.Viewer, d.ID, 0); !errors.Is(err, mediaplan.ErrNotFound) {
		t.Fatalf("served reassigned version: %v", err)
	}
}

func TestRetryLostToRemoval(t *testing.T) {
	f := newFixture(t, 0)
	d := f.mustDownload(f.Movie("Heat", "mkv", 1).Work, "high")
	f.Exec("UPDATE download SET state = ?, settled_at = 1, reason = ?", string(Failed), string(delivery.RefuseTranscodeFailed))
	// Simulate removal after reading the failed row, before updating it.
	f.Exec("CREATE TRIGGER remove_retry BEFORE UPDATE ON download BEGIN DELETE FROM download WHERE id = OLD.id; SELECT RAISE(IGNORE); END")
	if _, err := f.dl.Retry(ctx, f.Caller, f.Viewer, d.ID); !errors.Is(err, mediaplan.ErrNotFound) {
		t.Fatalf("retry after removal: %v", err)
	}
}

func TestDownloadKeepsPlannerRefusal(t *testing.T) {
	for _, busy := range []bool{false, true} {
		f := newFixture(t, 0)
		f.Accel.Caps = media.Capabilities{Tested: true, Accelerators: []media.Caps{plantest.QSV}, CPU: plantest.CPU}
		caps := plantest.Alike([]string{"mp4"}, false, []delivery.VideoEntry{{Codec: "hevc", Profiles: []string{"Main"}, MaxBitDepth: 8}}, iPhone.Audio)
		d, err := f.dl.Request(ctx, f.Caller, f.Viewer, Request{Work: f.HDRMovie("Dune").Work, Caps: caps, Quality: "high"})
		if err != nil {
			t.Fatal(err)
		}
		if busy {
			f.Media.Busy[plantest.QSV.Accelerator] = true
		} else {
			f.Accel.Caps = media.Capabilities{Tested: true, CPU: plantest.CPU}
		}
		if err := f.dl.prepare(ctx, d.ID); err != nil {
			t.Fatal(err)
		}
		if got := f.await(d.ID, Failed); got.Reason != delivery.RefuseFileUnplayable {
			t.Errorf("busy=%v, refusal=%s", busy, got.Reason)
		}
	}
}

func TestPruneKeepsRetriedDownload(t *testing.T) {
	f := newFixture(t, 0)
	d := f.mustDownload(f.Movie("Heat", "mkv", 1).Work, "high")
	f.Exec("UPDATE download SET state = ?, settled_at = 1, reason = ?", string(Failed), string(delivery.RefuseTranscodeFailed))
	if _, err := f.dl.Retry(ctx, f.Caller, f.Viewer, d.ID); err != nil {
		t.Fatal(err)
	}
	if err := f.dl.Prune(ctx); err != nil {
		t.Fatal(err)
	}
	if got, err := f.dl.Status(ctx, f.Caller, d.ID); err != nil || got.State != Queued {
		t.Fatalf("requeued download: %v %v", got.State, err)
	}
}
