package playback

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/netip"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/mmcdole/kivo/internal/auth"
	"github.com/mmcdole/kivo/internal/cachedir"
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
	"github.com/mmcdole/kivo/internal/transcode"
	"github.com/mmcdole/kivo/internal/users"
	"github.com/mmcdole/kivo/internal/userstate"
)

var ctx = context.Background()

var (
	lan    = plantest.LAN
	remote = netip.MustParseAddr("203.0.113.5")
)

type fixture struct {
	Viewer users.Viewer
	*plantest.Fixture
	svc *Service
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
	f.svc = New(f.Builder.DB, f.deps())
	t.Cleanup(func() { f.svc.endAll(ctx) })
	return f
}

func (f *fixture) useTranscoder(opt transcode.Options) {
	f.T.Helper()
	tc, err := transcode.New(transcode.Deps{Media: f.Media, Dir: f.TranscodeDir, Downloads: f.T.TempDir()}, opt)
	if err != nil {
		f.T.Fatal(err)
	}
	f.Transcoder = tc
	f.svc = New(f.Builder.DB, f.deps())
}

// deps returns the fixture's services.
func (f *fixture) deps() Deps {
	return Deps{
		Users: f.Users, Auth: f.Auth, Userstate: f.State, Settings: f.Cfg, Markers: f.Markers,
		Activity: f.Activity, Planner: f.Planner(), Previews: f.Previews, Events: f.Bus,
	}
}

func (f *fixture) start(work id.ID, ip netip.Addr) (Started, error) {
	return f.svc.Start(ctx, f.Caller, f.Viewer, StartRequest{Work: work, Caps: plantest.Browser, ClientIP: ip})
}

func (f *fixture) mustStart(work id.ID) Started {
	f.T.Helper()
	s, err := f.start(work, lan)
	if err != nil {
		f.T.Fatal(err)
	}
	return s
}

// audioOf is the audio track a play selected, or the zero ID.
func audioOf(s Started) id.ID {
	t, _ := s.Decision.Selected(media.Audio)
	return t.Track
}

// subtitleOf is the subtitle track a play selected, or the zero ID for
// off.
func subtitleOf(s Started) id.ID {
	t, _ := s.Decision.Selected(media.Subtitle)
	return t.Track
}

// choiceOf is how a play shows one of its choices: a track, or the zero ID
// for subtitles off.
func choiceOf(s Started, track id.ID) delivery.TrackDecision {
	i := slices.IndexFunc(s.Decision.Tracks, func(t delivery.TrackDecision) bool {
		return t.Track == track && (!track.IsZero() || t.Type == media.Subtitle)
	})
	if i < 0 {
		return delivery.TrackDecision{}
	}
	return s.Decision.Tracks[i]
}

// externalOf is a play's external subtitle file for a track, if it has
// one.
func externalOf(s Started, track id.ID) (mediaplan.ExternalSubtitle, bool) {
	i := slices.IndexFunc(s.ExternalSubtitles, func(d mediaplan.ExternalSubtitle) bool { return d.Track == track })
	if i < 0 {
		return mediaplan.ExternalSubtitle{}, false
	}
	return s.ExternalSubtitles[i], true
}

func TestDirectPlayAndRemux(t *testing.T) {
	f := newFixture(t, 0)
	mp4 := f.Movie("Heat", "mp4", 8_000_000)
	s := f.mustStart(mp4.Work)
	if s.Decision.Delivery != delivery.File || s.Decision.Summary() != delivery.DirectPlay || s.Duration != 2*time.Hour {
		t.Fatalf("mp4: %+v", s)
	}
	if m, err := f.svc.File(ctx, s.ID, 0); err != nil || filepath.Base(m.Path) == "" || m.Type != "video/mp4" {
		t.Fatalf("file: %+v %v", m, err)
	}

	mkv := f.Movie("Ronin", "mkv", 8_000_000)
	s = f.mustStart(mkv.Work)
	if s.Decision.Delivery != delivery.Stream || s.Decision.Summary() != delivery.DirectStream {
		t.Fatalf("mkv: %+v", s.Decision)
	}
	pl, err := f.svc.HLS(ctx, s.ID, "main.m3u8")
	if err != nil || len(pl.Data) == 0 || pl.Type != "application/vnd.apple.mpegurl" {
		t.Fatalf("playlist: %v", err)
	}
	if m, err := f.svc.HLS(ctx, s.ID, "3.m4s"); err != nil || m.Type != "video/mp4" {
		t.Fatalf("segment: %+v %v", m, err)
	}
	if m, err := f.svc.HLS(ctx, s.ID, "audio-3.m4s"); err != nil || m.Type != "audio/mp4" {
		t.Fatalf("audio segment: %+v %v", m, err)
	}
	if _, err := f.svc.HLS(ctx, s.ID, "../etc/passwd.m3u8"); !errors.Is(err, mediaplan.ErrNotFound) {
		t.Fatalf("bad name: %v", err)
	}
}

// A client that asks for muxed audio gets the stream without an audio
// rendition, its audio inside the video's segments.
func TestMuxedAudioStream(t *testing.T) {
	f := newFixture(t, 0)
	mkv := f.Movie("Ronin", "mkv", 8_000_000)
	caps := plantest.Browser
	caps.Stream.MuxedAudio = true
	s, err := f.svc.Start(ctx, f.Caller, f.Viewer, StartRequest{Work: mkv.Work, Caps: caps, ClientIP: lan})
	if err != nil || s.Decision.Delivery != delivery.Stream {
		t.Fatalf("start: %+v %v", s.Decision, err)
	}
	if pl, err := f.svc.HLS(ctx, s.ID, transcode.PlaylistName); err != nil || strings.Contains(string(pl.Data), "TYPE=AUDIO") {
		t.Fatalf("playlist: %v\n%s", err, pl.Data)
	}
	if m, err := f.svc.HLS(ctx, s.ID, "3.m4s"); err != nil || m.Type != "video/mp4" {
		t.Fatalf("segment: %+v %v", m, err)
	}
	// A remux starts asynchronously. Reading the segment above ensures
	// the job has reached the media backend before we inspect its request.
	if !f.Media.Last().MuxedAudio {
		t.Fatal("the job splits the audio")
	}
	if _, err := f.svc.HLS(ctx, s.ID, "audio-3.m4s"); !errors.Is(err, mediaplan.ErrNotFound) {
		t.Fatalf("audio segment: %v", err)
	}
}

func TestStartSkipsResumePastEnd(t *testing.T) {
	f := newFixture(t, 0)
	m := f.Movie("Heat", "mp4", 8_000_000)
	s := f.mustStart(m.Work)
	if err := f.svc.Stop(ctx, f.Caller, f.Viewer, s.ID, StopRequest{Position: ptr(90 * time.Minute)}); err != nil {
		t.Fatal(err)
	}
	f.Probe(m.File, "mp4", time.Hour, 8_000_000)
	if got := f.mustStart(m.Work).Start; got != 0 {
		t.Fatalf("started at %v, want beginning", got)
	}
	if pos, _, err := f.State.Resume(ctx, f.Caller.User, m.Work, m.Version); err != nil || pos != 90*time.Minute {
		t.Fatalf("saved position %v (%v), want 90m", pos, err)
	}
}

func TestStartResumesAndStopSaves(t *testing.T) {
	f := newFixture(t, 0)
	m := f.Movie("Heat", "mp4", 8_000_000)
	s := f.mustStart(m.Work)
	if err := f.svc.Heartbeat(ctx, f.Caller, s.ID, Heartbeat{Position: 30 * time.Minute}); err != nil {
		t.Fatal(err)
	}
	if err := f.svc.Stop(ctx, f.Caller, f.Viewer, s.ID, StopRequest{Position: ptr(41 * time.Minute)}); err != nil {
		t.Fatal(err)
	}
	if s2 := f.mustStart(m.Work); s2.Start != 41*time.Minute {
		t.Fatalf("resumed at %v", s2.Start)
	}
}

func ptr[T any](v T) *T { return &v }

func TestAnAdminEndsAPlayWhereItWas(t *testing.T) {
	f := newFixture(t, 0)
	m := f.Movie("Heat", "mp4", 8_000_000)
	s := f.mustStart(m.Work)
	if err := f.svc.Heartbeat(ctx, f.Caller, s.ID, Heartbeat{Position: 30 * time.Minute}); err != nil {
		t.Fatal(err)
	}
	if err := f.svc.endAny(ctx, s.ID, "Server maintenance"); err != nil {
		t.Fatal(err)
	}
	if err := f.svc.endAny(ctx, s.ID, ""); !errors.Is(err, ErrNoPlay) {
		t.Fatalf("ending it again: %v", err)
	}
	if ended := f.Published(events.PlayEnded); len(ended) != 1 || ended[0].Scope.User != f.Viewer.User() ||
		ended[0].Data != (Ended{Play: s.ID, Message: "Server maintenance"}) {
		t.Fatalf("ended %+v", ended)
	}
	// The owner's position stands, and a stop without a position keeps it
	// too.
	s = f.mustStart(m.Work)
	if s.Start != 30*time.Minute {
		t.Fatalf("resumed at %v", s.Start)
	}
	if err := f.svc.Stop(ctx, f.Caller, f.Viewer, s.ID, StopRequest{}); err != nil || f.mustStart(m.Work).Start != 30*time.Minute {
		t.Fatalf("a stop without a position: %v", err)
	}
}

func TestAHeartbeatThatFailsToWriteKeepsThePlay(t *testing.T) {
	f := newFixture(t, 0)
	m := f.Movie("Heat", "mp4", 8_000_000)
	s := f.mustStart(m.Work)
	failed, cancel := context.WithCancel(ctx)
	cancel()
	if err := f.svc.Heartbeat(failed, f.Caller, s.ID, Heartbeat{Position: 10 * time.Minute}); err == nil {
		t.Fatal("a heartbeat wrote with a cancelled context")
	}
	if err := f.svc.Heartbeat(ctx, f.Caller, s.ID, Heartbeat{Position: 10*time.Minute + 10*time.Second}); err != nil {
		t.Fatalf("the next heartbeat: %v", err)
	}
	if pos, _, _ := f.State.Resume(ctx, f.Caller.User, m.Work, m.Version); pos != 10*time.Minute+10*time.Second {
		t.Fatalf("position %v after the next heartbeat", pos)
	}
}

func TestAHeartbeatRacingAStopIsRefused(t *testing.T) {
	f := newFixture(t, 0)
	m := f.Movie("Heat", "mp4", 8_000_000)
	s := f.mustStart(m.Work)
	// A heartbeat finds the play, and then the stop ends it before the
	// heartbeat reports.
	pl, _, err := f.svc.owned(f.Caller, s.ID)
	if err != nil {
		t.Fatal(err)
	}
	if err := f.svc.Stop(ctx, f.Caller, f.Viewer, s.ID, StopRequest{Position: ptr(115 * time.Minute)}); err != nil {
		t.Fatal(err)
	}
	if err := f.svc.heartbeat(ctx, pl, Heartbeat{Position: 116 * time.Minute}); !errors.Is(err, ErrNoPlay) {
		t.Fatalf("late heartbeat: %v", err)
	}
	var count int
	if err := f.Builder.DB.Reader().QueryRow(`SELECT play_count FROM user_state WHERE user_id = ? AND work_id = ?`, f.Caller.User, m.Work).Scan(&count); err != nil || count != 1 {
		t.Fatalf("play count %d, %v; want 1", count, err)
	}
}

// The plays page is told about a start, each heartbeat, and the end.
func TestChangedHearsWhatNowPlayingShows(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f := newFixture(t, 0)
		told := func(what string) {
			t.Helper()
			time.Sleep(time.Second) // the interval between playsChanged events
			synctest.Wait()
			if got := f.Published(events.PlaysChanged); len(got) != 1 || !got[0].Scope.AdminOnly {
				t.Fatalf("%s: told %+v; want playsChanged once", what, got)
			}
		}
		s := f.mustStart(f.Movie("Heat", "mp4", 1).Work)
		told("a start")
		if err := f.svc.Heartbeat(ctx, f.Caller, s.ID, Heartbeat{Position: time.Minute, State: StatePaused}); err != nil {
			t.Fatal(err)
		}
		told("a heartbeat")
		if err := f.svc.Stop(ctx, f.Caller, f.Viewer, s.ID, StopRequest{}); err != nil {
			t.Fatal(err)
		}
		told("the end")
	})
}

func TestOnlyTheOwnerControlsAPlay(t *testing.T) {
	f := newFixture(t, 0)
	s := f.mustStart(f.Movie("Heat", "mp4", 1).Work)
	other := auth.Caller{User: id.New(), Session: id.New()}
	if err := f.svc.Heartbeat(ctx, other, s.ID, Heartbeat{}); !errors.Is(err, ErrNoPlay) {
		t.Fatalf("heartbeat: %v", err)
	}
	if err := f.svc.Stop(ctx, other, users.Viewer{}, s.ID, StopRequest{}); !errors.Is(err, ErrNoPlay) {
		t.Fatalf("stop: %v", err)
	}
	if _, err := f.svc.Fallback(ctx, other, users.Viewer{}, s.ID, FailReport{}); !errors.Is(err, ErrNoPlay) {
		t.Fatalf("fallback: %v", err)
	}
	if err := f.svc.Heartbeat(ctx, f.Caller, s.ID, Heartbeat{}); err != nil {
		t.Fatalf("the owner: %v", err)
	}
}

func TestUnknownAndExpiredAreTheSame(t *testing.T) {
	f := newFixture(t, 0)
	// An HLS play expires at playTimeout and looks identical to an unknown play.
	hls := f.mustStart(f.Movie("Ronin", "mkv", 1).Work)
	f.svc.mu.Lock()
	f.svc.plays[hls.ID].seen = time.Now().Add(-playTimeout - time.Second)
	f.svc.mu.Unlock()
	_, expiredHLS := f.svc.HLS(ctx, hls.ID, "main.m3u8")
	_, unknownHLS := f.svc.HLS(ctx, id.New(), "main.m3u8")
	if !errors.Is(expiredHLS, ErrNoPlay) || expiredHLS.Error() != unknownHLS.Error() {
		t.Fatalf("expired hls %v, unknown %v", expiredHLS, unknownHLS)
	}
	f.svc.endExpired(ctx)
	if len(f.svc.Plays()) != 0 {
		t.Fatal("endExpired kept an expired play")
	}

	// A direct-file play expires permanently at dormantTimeout and looks
	// identical to an unknown play.
	direct := f.mustStart(f.Movie("Heat", "mp4", 1).Work)
	f.svc.mu.Lock()
	f.svc.plays[direct.ID].seen = time.Now().Add(-dormantTimeout - time.Second)
	f.svc.mu.Unlock()
	_, expiredFile := f.svc.File(ctx, direct.ID, 0)
	_, unknownFile := f.svc.File(ctx, id.New(), 0)
	if !errors.Is(expiredFile, ErrNoPlay) || expiredFile.Error() != unknownFile.Error() {
		t.Fatalf("expired file %v, unknown %v", expiredFile, unknownFile)
	}
	f.svc.endExpired(ctx)
	if len(f.svc.Plays()) != 0 {
		t.Fatal("endExpired kept an expired direct play")
	}
}

// An expired play's transcode is closed: its job is stopped and its
// segments are removed.
func TestExpiryStopsTheTranscode(t *testing.T) {
	f := newFixture(t, 0)
	s := f.mustStart(f.Movie("Ronin", "mkv", 1).Work) // a remux
	f.svc.mu.Lock()
	pl := f.svc.plays[s.ID]
	f.svc.mu.Unlock()
	if pl.tc == nil {
		t.Fatal("the play has no transcode")
	}
	if _, err := pl.tc.Segment(ctx, "0.m4s"); err != nil || pl.tc.Job().State == "" {
		t.Fatalf("the first segment: %v, job %q", err, pl.tc.Job().State)
	}
	f.svc.mu.Lock()
	pl.seen = time.Now().Add(-playTimeout - time.Second)
	f.svc.mu.Unlock()
	f.svc.endExpired(ctx)
	if st := pl.tc.Job().State; st != "" {
		t.Fatalf("an expired play's job is %s", st)
	}
	if _, err := pl.tc.Segment(ctx, "1.m4s"); !errors.Is(err, transcode.ErrClosed) {
		t.Fatalf("a segment after expiry: %v", err)
	}
	if _, err := f.svc.HLS(ctx, s.ID, "1.m4s"); !errors.Is(err, ErrNoPlay) {
		t.Fatalf("hls after expiry: %v", err)
	}
	if ended := f.Published(events.PlayEnded); len(ended) != 1 || ended[0].Data != (Ended{Play: s.ID}) {
		t.Fatalf("ended %+v", ended)
	}
	if entries, err := os.ReadDir(f.TranscodeDir); err != nil || len(entries) != 0 {
		t.Fatalf("segment folders left: %v %v", entries, err)
	}
}

func TestStopRetriesFailedPark(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f := newFixture(t, 0)
		m := f.Movie("Heat", "mp4", 1)
		start := f.mustStart(m.Work)
		failed, abort := context.WithCancel(ctx)
		abort()
		if err := f.svc.Heartbeat(failed, f.Caller, start.ID, Heartbeat{Position: 30 * time.Minute}); err == nil {
			t.Fatal("heartbeat should fail")
		}
		time.Sleep(playTimeout + time.Second)

		// Hold the writer so the park cannot commit before Stop arrives.
		stopped := make(chan error, 1)
		f.Builder.Write(func(_ context.Context, _ *store.Tx) error {
			parking, cancel := context.WithCancel(ctx)
			go f.svc.endExpired(parking)
			synctest.Wait()
			go func() { stopped <- f.svc.Stop(ctx, f.Caller, f.Viewer, start.ID, StopRequest{}) }()
			synctest.Wait()
			cancel()
			synctest.Wait()
			select {
			case err := <-stopped:
				t.Fatalf("Stop returned before the save completed: %v", err)
			default:
			}
			return nil
		})
		if err := <-stopped; err != nil {
			t.Fatal(err)
		}
		if pos, _, err := f.State.Resume(ctx, f.Caller.User, m.Work, m.Version); err != nil || pos != 30*time.Minute {
			t.Fatalf("resume after stop = %v, %v", pos, err)
		}
	})
}

func TestLateParkLeavesFinalPositionForStop(t *testing.T) {
	ctx := t.Context()
	f := newFixture(t, 0)
	m := f.Movie("Heat", "mp4", 1)
	start := f.mustStart(m.Work)
	pl, _, err := f.svc.owned(f.Caller, start.ID)
	if err != nil {
		t.Fatal(err)
	}
	if !f.svc.take(pl, ptr(35*time.Minute)) {
		t.Fatal("stop lost play")
	}
	if err := f.svc.park(ctx, pl); err != nil {
		t.Fatal(err)
	}
	if pl.pendingAt.IsZero() {
		t.Fatal("late park claimed the stop's final position")
	}
	if err := f.svc.close(ctx, pl, endStopped, ""); err != nil {
		t.Fatal(err)
	}
	if pos, _, err := f.State.Resume(ctx, f.Caller.User, m.Work, m.Version); err != nil || pos != 35*time.Minute {
		t.Fatalf("resume after stop = %v, %v", pos, err)
	}
}

func TestDirectFilePlayGoesDormantAndWakes(t *testing.T) {
	f := newFixture(t, 0)
	f.Exec(`UPDATE user SET stream_limit = 1 WHERE id = ?`, f.Caller.User)
	m := f.Movie("Heat", "mp4", 1)
	s := f.mustStart(m.Work)
	if err := f.svc.Heartbeat(ctx, f.Caller, s.ID, Heartbeat{Position: 25 * time.Minute, State: StatePaused}); err != nil {
		t.Fatal(err)
	}
	f.Published(events.PlayEnded) // drain

	// Idle past playTimeout moves the direct-file play to dormant: it leaves
	// Plays(), frees its stream slot, saves progress, and does not emit
	// PlayEnded so a paused player stays open.
	f.svc.mu.Lock()
	f.svc.plays[s.ID].seen = time.Now().Add(-playTimeout - time.Second)
	f.svc.mu.Unlock()
	f.svc.endExpired(ctx)

	if len(f.svc.Plays()) != 0 {
		t.Fatalf("dormant play still listed in Plays(): %+v", f.svc.Plays())
	}
	if ended := f.Published(events.PlayEnded); len(ended) != 0 {
		t.Fatalf("moving to dormant published PlayEnded: %+v", ended)
	}
	if pos, _, _ := f.State.Resume(ctx, f.Caller.User, m.Work, m.Version); pos != 25*time.Minute {
		t.Fatalf("saved position %v, want 25m", pos)
	}

	// A heartbeat that found the play before the sweep cannot bypass wake.
	f.svc.mu.Lock()
	idle := f.svc.plays[s.ID]
	f.svc.mu.Unlock()
	if err := f.svc.heartbeat(ctx, idle, Heartbeat{Position: 30 * time.Minute}); !errors.Is(err, ErrNoPlay) {
		t.Fatalf("late heartbeat on a dormant play: %v", err)
	}

	// Stream slot is free while dormant.
	other := f.mustStart(f.Movie("Ronin", "mp4", 1).Work)
	if err := f.svc.Stop(ctx, f.Caller, f.Viewer, other.ID, StopRequest{}); err != nil {
		t.Fatal(err)
	}
	f.Published(events.PlayEnded) // drain other's stop

	// Fetching the file wakes the dormant play back into Plays().
	if m, err := f.svc.File(ctx, s.ID, 0); err != nil || m.Type != "video/mp4" {
		t.Fatalf("file on dormant play: %+v %v", m, err)
	}
	if plays := f.svc.Plays(); len(plays) != 1 || plays[0].ID != s.ID {
		t.Fatalf("plays after File wake: %+v", plays)
	}

	// Sending a heartbeat while dormant wakes it and saves the new position.
	f.svc.mu.Lock()
	f.svc.plays[s.ID].seen = time.Now().Add(-playTimeout - time.Second)
	f.svc.mu.Unlock()
	f.svc.endExpired(ctx)
	if err := f.svc.Heartbeat(ctx, f.Caller, s.ID, Heartbeat{Position: 35 * time.Minute, State: StatePlaying}); err != nil {
		t.Fatalf("heartbeat on dormant play: %v", err)
	}
	if plays := f.svc.Plays(); len(plays) != 1 || plays[0].ID != s.ID || plays[0].State != StatePlaying {
		t.Fatalf("plays after Heartbeat wake: %+v", plays)
	}
	if pos, _, _ := f.State.Resume(ctx, f.Caller.User, m.Work, m.Version); pos != 35*time.Minute {
		t.Fatalf("saved position after heartbeat wake %v, want 35m", pos)
	}

	// An earlier sweep might still be finishing the park after the wake.
	// It must leave the new heartbeat for the next stop to flush.
	pl, _, err := f.svc.owned(f.Caller, s.ID)
	if err != nil {
		t.Fatal(err)
	}
	if err := f.svc.park(ctx, pl); err != nil {
		t.Fatal(err)
	}
	f.svc.mu.Lock()
	dirty := !pl.pendingAt.IsZero()
	f.svc.mu.Unlock()
	if !dirty {
		t.Fatal("late park flushed progress from the resumed play")
	}

	// Past playTimeout before the expiry ticker runs still serves File().
	f.svc.mu.Lock()
	f.svc.plays[s.ID].seen = time.Now().Add(-playTimeout - time.Second)
	f.svc.mu.Unlock()
	if _, err := f.svc.File(ctx, s.ID, 0); err != nil {
		t.Fatalf("file before expiry sweep: %v", err)
	}

	// Stopping a dormant play revokes the lease and saves the stop position,
	// even when another active play is holding the user's stream limit.
	f.svc.mu.Lock()
	f.svc.plays[s.ID].seen = time.Now().Add(-playTimeout - time.Second)
	f.svc.mu.Unlock()
	f.svc.endExpired(ctx)
	blocker := f.mustStart(f.Movie("Thief", "mp4", 1).Work)
	if err := f.svc.Stop(ctx, f.Caller, f.Viewer, s.ID, StopRequest{Position: ptr(42 * time.Minute)}); err != nil {
		t.Fatalf("stop on dormant play: %v", err)
	}
	if pos, _, _ := f.State.Resume(ctx, f.Caller.User, m.Work, m.Version); pos != 42*time.Minute {
		t.Fatalf("saved position after dormant stop %v, want 42m", pos)
	}
	if ended := f.Published(events.PlayEnded); len(ended) != 1 || ended[0].Data != (Ended{Play: s.ID}) {
		t.Fatalf("ended after dormant stop: %+v", ended)
	}
	if _, err := f.svc.File(ctx, s.ID, 0); !errors.Is(err, ErrNoPlay) {
		t.Fatalf("file after dormant stop: %v", err)
	}
	if err := f.svc.Heartbeat(ctx, f.Caller, s.ID, Heartbeat{Position: 43 * time.Minute}); !errors.Is(err, ErrNoPlay) {
		t.Fatalf("heartbeat after dormant stop: %v", err)
	}
	if plays := f.svc.Plays(); len(plays) != 1 || plays[0].ID != blocker.ID {
		t.Fatalf("active plays after stopping dormant play: %+v", plays)
	}
}

func TestDormantPlayRespectsStreamLimit(t *testing.T) {
	f := newFixture(t, 0)
	f.Exec(`UPDATE user SET stream_limit = 1 WHERE id = ?`, f.Caller.User)
	first := f.mustStart(f.Movie("Heat", "mp4", 1).Work)
	f.svc.mu.Lock()
	f.svc.plays[first.ID].seen = time.Now().Add(-playTimeout - time.Second)
	f.svc.mu.Unlock()
	f.svc.endExpired(ctx)

	second := f.mustStart(f.Movie("Ronin", "mp4", 1).Work)

	var limit *StreamLimitError
	if _, err := f.svc.File(ctx, first.ID, 0); !errors.As(err, &limit) || len(limit.Plays) != 1 || limit.Plays[0].ID != second.ID {
		t.Fatalf("file wake over limit: %v", err)
	}
	if err := f.svc.Heartbeat(ctx, f.Caller, first.ID, Heartbeat{Position: 10 * time.Minute}); !errors.As(err, &limit) || len(limit.Plays) != 1 || limit.Plays[0].ID != second.ID {
		t.Fatalf("heartbeat wake over limit: %v", err)
	}
	if plays := f.svc.Plays(); len(plays) != 1 || plays[0].ID != second.ID {
		t.Fatalf("refused wake should not activate play: %+v", plays)
	}

	// Stopping the active play allows the dormant play to wake again.
	if err := f.svc.Stop(ctx, f.Caller, f.Viewer, second.ID, StopRequest{}); err != nil {
		t.Fatal(err)
	}
	if _, err := f.svc.File(ctx, first.ID, 0); err != nil {
		t.Fatalf("file wake after freeing slot: %v", err)
	}
	if plays := f.svc.Plays(); len(plays) != 1 || plays[0].ID != first.ID {
		t.Fatalf("plays after wake: %+v", plays)
	}
}

func TestDormantPlayRespectsRevocationAndAdminStop(t *testing.T) {
	for name, revoke := range map[string]func(f *fixture){
		"session signed out": func(f *fixture) {
			if err := f.Auth.SignOut(ctx, f.Caller); err != nil {
				f.T.Fatal(err)
			}
		},
		"owner disabled": func(f *fixture) {
			f.Builder.Write(func(ctx context.Context, tx *store.Tx) error {
				_, err := f.Users.CreateUser(ctx, tx, users.NewUser{Username: "other", Admin: true, Grants: users.Grants{All: true}})
				return err
			})
			if err := f.Users.Update(ctx, id.ID{}, f.Caller.User, users.Change{Disabled: new(true)}); err != nil {
				f.T.Fatal(err)
			}
		},
		"grant removed": func(f *fixture) {
			other, _ := f.Builder.Library(catalog.Movies)
			if err := f.Users.Update(ctx, id.ID{}, f.Caller.User, users.Change{Grants: &users.Grants{Libraries: []id.ID{other}}}); err != nil {
				f.T.Fatal(err)
			}
		},
	} {
		t.Run(name, func(t *testing.T) {
			f := newFixture(t, 0)
			s := f.mustStart(f.Movie("Heat", "mp4", 1).Work)
			f.svc.mu.Lock()
			f.svc.plays[s.ID].seen = time.Now().Add(-playTimeout - time.Second)
			f.svc.mu.Unlock()
			f.svc.endExpired(ctx)

			revoke(f)
			if _, err := f.svc.File(ctx, s.ID, 0); !errors.Is(err, ErrNoPlay) {
				t.Fatalf("file after revocation: %v", err)
			}
			if len(f.svc.Plays()) != 0 {
				t.Fatal("revoked dormant play was re-activated")
			}
		})
	}

	t.Run("admin stop", func(t *testing.T) {
		f := newFixture(t, 0)
		s := f.mustStart(f.Movie("Heat", "mp4", 1).Work)
		if err := f.svc.Heartbeat(ctx, f.Caller, s.ID, Heartbeat{Position: 15 * time.Minute}); err != nil {
			t.Fatal(err)
		}
		f.svc.mu.Lock()
		f.svc.plays[s.ID].seen = time.Now().Add(-playTimeout - time.Second)
		f.svc.mu.Unlock()
		f.svc.endExpired(ctx)
		f.Published(events.PlayEnded) // drain

		otherAdmin := auth.Caller{User: id.New(), Session: id.New()}
		if err := f.svc.Stop(ctx, otherAdmin, f.Viewer, s.ID, StopRequest{Message: "Server maintenance"}); err != nil {
			t.Fatalf("admin stop of dormant play: %v", err)
		}
		if ended := f.Published(events.PlayEnded); len(ended) != 1 || ended[0].Scope.User != f.Viewer.User() ||
			ended[0].Data != (Ended{Play: s.ID, Message: "Server maintenance"}) {
			t.Fatalf("ended %+v", ended)
		}
		if _, err := f.svc.File(ctx, s.ID, 0); !errors.Is(err, ErrNoPlay) {
			t.Fatalf("file after admin stop: %v", err)
		}
		var stopped *StoppedError
		if err := f.svc.Heartbeat(ctx, f.Caller, s.ID, Heartbeat{Position: 16 * time.Minute}); !errors.As(err, &stopped) || stopped.Message != "Server maintenance" {
			t.Fatalf("heartbeat after admin stop: %v", err)
		}
		if err := f.svc.Stop(ctx, otherAdmin, f.Viewer, s.ID, StopRequest{}); !errors.Is(err, ErrNoPlay) {
			t.Fatalf("stopping again: %v", err)
		}
	})
}

func TestDormantPlayExpiresAfterDormantTimeout(t *testing.T) {
	f := newFixture(t, 0)
	s := f.mustStart(f.Movie("Heat", "mp4", 1).Work)
	f.svc.mu.Lock()
	f.svc.plays[s.ID].seen = time.Now().Add(-playTimeout - time.Second)
	f.svc.mu.Unlock()
	f.svc.endExpired(ctx)
	if ended := f.Published(events.PlayEnded); len(ended) != 0 {
		t.Fatalf("PlayEnded on park: %+v", ended)
	}

	f.svc.mu.Lock()
	f.svc.plays[s.ID].seen = time.Now().Add(-dormantTimeout - time.Second)
	f.svc.mu.Unlock()

	_, expired := f.svc.File(ctx, s.ID, 0)
	_, unknown := f.svc.File(ctx, id.New(), 0)
	if !errors.Is(expired, ErrNoPlay) || expired.Error() != unknown.Error() {
		t.Fatalf("expired %v, unknown %v", expired, unknown)
	}
	if err := f.svc.Heartbeat(ctx, f.Caller, s.ID, Heartbeat{Position: time.Minute}); !errors.Is(err, ErrNoPlay) {
		t.Fatalf("heartbeat past dormantTimeout: %v", err)
	}
	if err := f.svc.Stop(ctx, f.Caller, f.Viewer, s.ID, StopRequest{}); !errors.Is(err, ErrNoPlay) {
		t.Fatalf("stop past dormantTimeout: %v", err)
	}

	f.svc.endExpired(ctx)
	f.svc.mu.Lock()
	remaining := len(f.svc.plays)
	f.svc.mu.Unlock()
	if remaining != 0 {
		t.Fatalf("play registry still has %d entries after sweep", remaining)
	}
	if ended := f.Published(events.PlayEnded); len(ended) != 1 || ended[0].Data != (Ended{Play: s.ID}) {
		t.Fatalf("PlayEnded on dormant expiry: %+v", ended)
	}
}

func TestRevocationAppliesAtTheNextRequest(t *testing.T) {
	for name, revoke := range map[string]func(f *fixture){
		"session signed out": func(f *fixture) {
			if err := f.Auth.SignOut(ctx, f.Caller); err != nil {
				f.T.Fatal(err)
			}
		},
		"owner disabled": func(f *fixture) {
			f.Builder.Write(func(ctx context.Context, tx *store.Tx) error { // a second admin, so the first can be disabled
				_, err := f.Users.CreateUser(ctx, tx, users.NewUser{Username: "other", Admin: true, Grants: users.Grants{All: true}})
				return err
			})
			if err := f.Users.Update(ctx, id.ID{}, f.Caller.User, users.Change{Disabled: new(true)}); err != nil {
				f.T.Fatal(err)
			}
		},
		"grant removed": func(f *fixture) {
			other, _ := f.Builder.Library(catalog.Movies)
			if err := f.Users.Update(ctx, id.ID{}, f.Caller.User, users.Change{Grants: &users.Grants{Libraries: []id.ID{other}}}); err != nil {
				f.T.Fatal(err)
			}
		},
	} {
		t.Run(name, func(t *testing.T) {
			f := newFixture(t, 0)
			s := f.mustStart(f.Movie("Heat", "mkv", 1).Work)
			if _, err := f.svc.HLS(ctx, s.ID, "0.m4s"); err != nil {
				t.Fatal(err)
			}
			revoke(f)
			if _, err := f.svc.HLS(ctx, s.ID, "1.m4s"); !errors.Is(err, ErrNoPlay) {
				t.Fatalf("next segment: %v", err)
			}
		})
	}
}

func TestARestartEndsPlays(t *testing.T) {
	f := newFixture(t, 0)
	m := f.Movie("Heat", "mp4", 1)
	s := f.mustStart(m.Work)
	if err := f.svc.Heartbeat(ctx, f.Caller, s.ID, Heartbeat{Position: 20 * time.Minute, State: StatePaused}); err != nil {
		t.Fatal(err)
	}
	// The old process is gone without ending its plays, so the position is
	// the one the heartbeat wrote.
	restarted := New(f.Builder.DB, f.deps())
	if _, err := restarted.File(ctx, s.ID, 0); !errors.Is(err, ErrNoPlay) {
		t.Fatalf("an old play after a restart: %v", err)
	}
	f.svc = restarted
	if s2 := f.mustStart(m.Work); s2.Start != 20*time.Minute {
		t.Fatalf("a new play starts at %v, want the saved 20m", s2.Start)
	}
}

func TestStreamLimitCountsPausedPlays(t *testing.T) {
	f := newFixture(t, 0)
	f.Exec(`UPDATE user SET stream_limit = 1 WHERE id = ?`, f.Caller.User)
	first := f.mustStart(f.Movie("Heat", "mp4", 1).Work)
	if err := f.svc.Heartbeat(ctx, f.Caller, first.ID, Heartbeat{State: StatePaused}); err != nil {
		t.Fatal(err)
	}
	_, err := f.start(f.Movie("Ronin", "mp4", 1).Work, lan)
	var limit *StreamLimitError
	if !errors.As(err, &limit) || len(limit.Plays) != 1 || limit.Plays[0].ID != first.ID || limit.Plays[0].State != StatePaused {
		t.Fatalf("over the limit: %v", err)
	}
}

// A play still starting holds its stream, so two simultaneous starts
// can't both pass a limit of one. A start that fails gives the stream
// back.
func TestStartingPlaysHoldAStream(t *testing.T) {
	f := newFixture(t, 0)
	f.Exec(`UPDATE user SET stream_limit = 1 WHERE id = ?`, f.Caller.User)
	if err := f.svc.reserveStream(f.Caller.User, 1); err != nil {
		t.Fatal(err)
	}
	var limit *StreamLimitError
	if _, err := f.start(f.Movie("Heat", "mp4", 1).Work, lan); !errors.As(err, &limit) {
		t.Fatalf("while another play starts: %v", err)
	}
	f.svc.mu.Lock()
	f.svc.releaseLocked(reservation{user: f.Caller.User})
	f.svc.mu.Unlock()

	f.Media.Fail = media.ErrSourceUnreadable
	if _, err := f.start(f.HDRMovie("Dune").Work, lan); err == nil {
		t.Fatal("an unreadable source started")
	}
	f.Media.Fail = nil
	s := f.mustStart(f.Movie("Ronin", "mp4", 1).Work)

	// A fallback ends the failed play before its new one takes the stream.
	if _, err := f.svc.Fallback(ctx, f.Caller, f.Viewer, s.ID, FailReport{Position: time.Minute}); err != nil {
		t.Fatalf("a fallback at the limit: %v", err)
	}
}

// TestServerRemoteCap checks that the server's remote streaming limit caps
// a remote play of a user without a cap of their own, and that a user's
// own cap wins, as Jellyfin's user and server limits do.
func TestServerRemoteCap(t *testing.T) {
	f := newFixture(t, 0)
	f.Setting(func(s *config.Settings) { s.RemoteQualityCap = 8_000_000 })
	over := f.Movie("Ronin", "mp4", 30_000_000)
	if s, err := f.start(over.Work, remote); err != nil || s.Cap != (delivery.Limit{MaxBitrate: 8_000_000, Reason: delivery.ReasonRemoteQualityLimit}) {
		t.Fatalf("the server's cap: %+v %v", s, err)
	}
	if s, err := f.start(over.Work, lan); err != nil || s.Cap != (delivery.Limit{}) {
		t.Fatalf("on the LAN: %+v %v", s, err)
	}
	f.Exec(`UPDATE user SET remote_quality_cap = 20000000 WHERE id = ?`, f.Caller.User)
	if s, err := f.start(over.Work, remote); err != nil || s.Cap.MaxBitrate != 20_000_000 {
		t.Fatalf("the user's own cap: %+v %v", s, err)
	}
}

func TestRemoteCap(t *testing.T) {
	f := newFixture(t, 0)
	f.Exec(`UPDATE user SET remote_quality_cap = 10000000 WHERE id = ?`, f.Caller.User)
	under := f.Movie("Heat", "mp4", 8_000_000)
	s, err := f.start(under.Work, remote)
	if err != nil || s.Local || s.MaxBitrate != 10_000_000 || s.Decision.Summary() != delivery.DirectPlay {
		t.Fatalf("under the cap: %+v %v", s, err)
	}
	over := f.Movie("Ronin", "mp4", 30_000_000)
	s, err = f.start(over.Work, remote)
	if err != nil {
		t.Fatal(err)
	}
	if v, _ := s.Decision.Selected("video"); v.Method() != delivery.Transcode || v.Reason != delivery.ReasonRemoteQualityLimit || v.Video.Bitrate > 10_000_000 {
		t.Fatalf("over the cap: %+v", v)
	}
	if s.Cap != (delivery.Limit{MaxBitrate: 10_000_000, Reason: delivery.ReasonRemoteQualityLimit}) {
		t.Errorf("the server's cap: %+v", s.Cap)
	}
	if s, err := f.start(over.Work, lan); err != nil || s.MaxBitrate != 0 || s.Cap != (delivery.Limit{}) {
		t.Fatalf("on the LAN the remote cap doesn't apply: %+v %v", s, err)
	}
	// A lower quality the client picks caps the play, but isn't the
	// server's cap.
	s, err = f.svc.Start(ctx, f.Caller, f.Viewer, StartRequest{Work: over.Work, Caps: plantest.Browser, ClientIP: remote, Quality: Quality{MaxBitrate: 2_000_000}})
	if err != nil || s.MaxBitrate != 2_000_000 || s.Cap.MaxBitrate != 10_000_000 {
		t.Fatalf("a picked quality under the cap: %+v %v", s, err)
	}
}

func TestBelowTheFloorRemuxIsRefusedDirectPlayWorks(t *testing.T) {
	f := newFixture(t, 1<<20)
	_, err := f.start(f.Movie("Ronin", "mkv", 1).Work, lan)
	var refused *mediaplan.RefusedError
	if !errors.As(err, &refused) || !errors.Is(err, ErrTranscodeBusy) || refused.Reason != delivery.RefuseStorageFull {
		t.Fatalf("remux below the floor: %v", err)
	}
	if _, err := f.start(f.Movie("Heat", "mp4", 1).Work, lan); err != nil {
		t.Fatalf("direct play below the floor: %v", err)
	}
	m := f.Movie("Boost", "mp4", 8000000)
	s, err := f.svc.Start(ctx, f.Caller, f.Viewer, StartRequest{Work: m.Work, Caps: plantest.Browser, ClientIP: lan, DialogueBoost: true})
	if err != nil || s.Decision.Delivery != delivery.File || s.Decision.DialogueBoost != nil {
		t.Fatalf("boost below the floor: %+v %v", s.Decision, err)
	}

}

func TestAReplacedFileIsDecidedAnew(t *testing.T) {
	f := newFixture(t, 0)
	m := f.Movie("Heat", "mp4", 1)
	playing := f.mustStart(m.Work)
	cur, _ := f.Builder.Catalog.File(ctx, m.File)
	f.Builder.Write(func(ctx context.Context, tx *store.Tx) error {
		_, err := f.Builder.Catalog.UpsertFiles(ctx, tx, f.Folder, []catalog.FileObservation{{RelPath: cur.RelPath, Size: cur.Size + 1, MTime: cur.MTime}})
		return err
	})
	f.Probe(m.File, "mkv", 90*time.Minute, 1)
	if _, err := f.svc.File(ctx, playing.ID, 0); err != nil {
		t.Fatalf("the playing play: %v", err)
	}
	next := f.mustStart(m.Work)
	if next.Duration != 90*time.Minute || next.Decision.Delivery != delivery.Stream {
		t.Fatalf("the next play: %+v", next)
	}
}

func TestNetworkFailureDoesNotTranscode(t *testing.T) {
	f := newFixture(t, 0)
	s := f.mustStart(f.Movie("Heat", "mp4", 1).Work)
	_, err := f.svc.Fallback(ctx, f.Caller, f.Viewer, s.ID, FailReport{Code: "networkError"})
	if !errors.Is(err, ErrNoFallback) {
		t.Fatalf("network failure: %v", err)
	}
}

func TestFallbackRetriesAsATranscode(t *testing.T) {
	f := newFixture(t, 0)
	m := f.Movie("Heat", "mp4", 1)
	s := f.mustStart(m.Work)
	s2, err := f.svc.Fallback(ctx, f.Caller, f.Viewer, s.ID, FailReport{Position: 10 * time.Minute, Code: "mediaDecodeError"})
	if err != nil {
		t.Fatal(err)
	}
	if s2.ID == s.ID || s2.Version != s.Version || s2.Decision.Delivery != delivery.Stream || s2.Start != 10*time.Minute {
		t.Fatalf("after a direct-play failure: %+v", s2)
	}
	for _, typ := range []media.TrackKind{media.Video, media.Audio} {
		if tr, _ := s2.Decision.Selected(typ); tr.Method() != delivery.Transcode || tr.Reason != delivery.ReasonFallback {
			t.Fatalf("the fallback's %s: %+v", typ, tr)
		}
	}
	if _, err := f.svc.File(ctx, s.ID, 0); !errors.Is(err, ErrNoPlay) {
		t.Fatalf("the failed play: %v", err)
	}
	if ended := f.Published(events.PlayEnded); len(ended) != 0 {
		t.Fatalf("the failed play's player was told it ended elsewhere: %+v", ended)
	}
	if _, err := f.svc.HLS(ctx, s2.ID, "300.m4s"); err != nil {
		t.Fatalf("the fallback plays: %v", err)
	}
	// A play that transcodes every track on the CPU has nothing else to
	// try.
	if _, err := f.svc.Fallback(ctx, f.Caller, f.Viewer, s2.ID, FailReport{Position: 20 * time.Minute}); !errors.Is(err, ErrNoFallback) {
		t.Fatalf("a fallback's fallback: %v", err)
	}
	if _, err := f.svc.HLS(ctx, s2.ID, "600.m4s"); !errors.Is(err, ErrNoPlay) {
		t.Fatalf("the failed fallback ends: %v", err)
	}
	if n := f.videoTranscodes(); n != 0 {
		t.Fatalf("%d video transcodes held", n)
	}
}

// A play whose fallback failed too is stopped with the failure. The server
// logs it with the player's detail, ends the play as failed without telling
// its player it ended elsewhere, and keeps the failure's position.
func TestStopWithAFailureLogsIt(t *testing.T) {
	var logs bytes.Buffer
	prev := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&logs, nil)))
	t.Cleanup(func() { slog.SetDefault(prev) })
	f := newFixture(t, 0)
	m := f.Movie("Heat", "mp4", 1)
	s := f.mustStart(m.Work)
	fail := &FailReport{Position: 12 * time.Minute, Code: "mediaDecodeError", Detail: "PIPELINE_ERROR_DECODE"}
	// An admin may stop someone else's play, but not report its failure.
	other := auth.Caller{User: id.New(), Session: id.New()}
	if err := f.svc.Stop(ctx, other, f.Viewer, s.ID, StopRequest{Position: ptr(time.Minute), Failure: fail}); !errors.Is(err, ErrNoPlay) {
		t.Fatalf("an admin's failure for someone else's play: %v", err)
	}
	if err := f.svc.Stop(ctx, f.Caller, f.Viewer, s.ID, StopRequest{Position: ptr(12 * time.Minute), Failure: fail}); err != nil {
		t.Fatal(err)
	}
	if _, err := f.svc.File(ctx, s.ID, 0); !errors.Is(err, ErrNoPlay) {
		t.Fatalf("the failed play: %v", err)
	}
	if ended := f.Published(events.PlayEnded); len(ended) != 0 {
		t.Fatalf("the failed play's player was told it ended elsewhere: %+v", ended)
	}
	out := logs.String()
	for _, want := range []string{"level=WARN", "nothing left to try", "code=mediaDecodeError", "detail=PIPELINE_ERROR_DECODE", `reason="playback failed"`} {
		if !strings.Contains(out, want) {
			t.Errorf("log lacks %q:\n%s", want, out)
		}
	}
	if s2 := f.mustStart(m.Work); s2.Start != 12*time.Minute {
		t.Fatalf("resumed at %v", s2.Start)
	}
}

// videoTranscodes returns the server's count of video transcodes held.
func (f *fixture) videoTranscodes() int {
	f.svc.mu.Lock()
	defer f.svc.mu.Unlock()
	return f.svc.videoTranscodesLocked()
}

func TestFallbackKeepsTheTracks(t *testing.T) {
	f := newFixture(t, 0)
	m := f.Builder.Movie(f.Folder, "Heat", 1995)
	f.ProbeWith(m.File, "mkv", 2*time.Hour, 8_000_000,
		media.Track{Index: 0, Kind: media.Video, Codec: "h264", Profile: "High", Width: 1920, Height: 1080, BitDepth: 8},
		media.Track{Index: 1, Kind: media.Audio, Codec: "aac", Channels: 2, Default: true, Language: "eng"},
		media.Track{Index: 2, Kind: media.Audio, Codec: "aac", Channels: 2, Language: "fra"},
		media.Track{Index: 3, Kind: media.Subtitle, Codec: "subrip", Language: "fra"},
	)
	cur, err := f.Builder.Catalog.File(ctx, m.File)
	if err != nil {
		t.Fatal(err)
	}
	french, sub := trackID(cur, "audio", 2), trackID(cur, "subtitle", 3)
	s, err := f.svc.Start(ctx, f.Caller, f.Viewer, StartRequest{Work: m.Work, AudioTrack: &french, SubtitleTrack: &sub, Caps: plantest.Browser, ClientIP: lan})
	if err != nil {
		t.Fatal(err)
	}
	s2, err := f.svc.Fallback(ctx, f.Caller, f.Viewer, s.ID, FailReport{Position: time.Minute})
	if err != nil {
		t.Fatal(err)
	}
	if audioOf(s2) != french || subtitleOf(s2) != sub {
		t.Fatalf("the fallback's tracks: audio %v, subtitle %v", audioOf(s2), subtitleOf(s2))
	}
}

// TestFallbackKeepsSwitchedTracks checks that a fallback starts with the
// tracks a heartbeat switched to, not the ones the play started with, and
// that a heartbeat naming a track the version doesn't offer changes
// nothing.
func TestFallbackKeepsSwitchedTracks(t *testing.T) {
	f := newFixture(t, 0)
	m := f.Builder.Movie(f.Folder, "Heat", 1995)
	f.ProbeWith(m.File, "mkv", 2*time.Hour, 8_000_000,
		media.Track{Index: 0, Kind: media.Video, Codec: "h264", Profile: "High", Width: 1920, Height: 1080, BitDepth: 8},
		media.Track{Index: 1, Kind: media.Audio, Codec: "aac", Channels: 2, Default: true, Language: "eng"},
		media.Track{Index: 2, Kind: media.Audio, Codec: "aac", Channels: 2, Language: "fra"},
		media.Track{Index: 3, Kind: media.Subtitle, Codec: "subrip", Language: "fra"},
	)
	cur, err := f.Builder.Catalog.File(ctx, m.File)
	if err != nil {
		t.Fatal(err)
	}
	english, french, sub := trackID(cur, "audio", 1), trackID(cur, "audio", 2), trackID(cur, "subtitle", 3)
	off := id.ID{}
	s, err := f.svc.Start(ctx, f.Caller, f.Viewer, StartRequest{Work: m.Work, AudioTrack: &english, SubtitleTrack: &off, Caps: plantest.Browser, ClientIP: lan})
	if err != nil {
		t.Fatal(err)
	}
	if err := f.svc.Heartbeat(ctx, f.Caller, s.ID, Heartbeat{Position: time.Minute, Audio: &french, Subtitle: &sub}); err != nil {
		t.Fatal(err)
	}
	bogus := id.New()
	if err := f.svc.Heartbeat(ctx, f.Caller, s.ID, Heartbeat{Position: time.Minute, Audio: &bogus, Subtitle: &bogus}); err != nil {
		t.Fatal(err)
	}
	s2, err := f.svc.Fallback(ctx, f.Caller, f.Viewer, s.ID, FailReport{Position: time.Minute})
	if err != nil {
		t.Fatal(err)
	}
	if audioOf(s2) != french || subtitleOf(s2) != sub {
		t.Fatalf("the fallback's tracks: audio %v, subtitle %v", audioOf(s2), subtitleOf(s2))
	}
}

// TestDialogueBoostEncodesTheAudio checks that a play with a dialogue
// boost streams the video copied and the audio encoded with the boost,
// and that its fallback keeps the boost.
func TestDialogueBoostEncodesTheAudio(t *testing.T) {
	f := newFixture(t, 0)
	m := f.Movie("Heat", "mp4", 8_000_000)
	s, err := f.svc.Start(ctx, f.Caller, f.Viewer, StartRequest{Work: m.Work, Caps: plantest.Browser, ClientIP: lan, DialogueBoost: true})
	if err != nil {
		t.Fatal(err)
	}
	if s.Decision.Delivery != delivery.Stream || s.Decision.Summary() != delivery.DirectStream || s.Decision.DialogueBoost == nil || !s.Decision.DialogueBoost.Enabled {
		t.Fatalf("a boosted play: %+v", s.Decision)
	}
	if _, err := f.svc.HLS(ctx, s.ID, "3.m4s"); err != nil {
		t.Fatal(err)
	}
	r := f.Media.Last()
	if r.Video.Codec != media.Copy || len(r.Audio) != 1 || r.Audio[0].Out.Codec != media.AAC || !r.Audio[0].Out.DialogueBoost {
		t.Fatalf("its transcode: video %+v, audio %+v", r.Video, r.Audio)
	}
	s2, err := f.svc.Fallback(ctx, f.Caller, f.Viewer, s.ID, FailReport{Position: time.Minute})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.svc.HLS(ctx, s2.ID, "33.m4s"); err != nil {
		t.Fatal(err)
	}
	if b := s2.Decision.DialogueBoost; b == nil || !b.Enabled || !f.Media.Last().Audio[0].Out.DialogueBoost {
		t.Fatalf("the fallback's boost: %+v", b)
	}
}

func TestInvisibleWorksAreNotFound(t *testing.T) {
	f := newFixture(t, 0)
	m := f.Movie("Heat", "mp4", 1)
	other, _ := f.Builder.Library(catalog.Movies)
	if err := f.Users.Update(ctx, id.ID{}, f.Caller.User, users.Change{Grants: &users.Grants{Libraries: []id.ID{other}}}); err != nil {
		t.Fatal(err)
	}
	if _, err := f.svc.Start(ctx, f.Caller, f.currentViewer(), StartRequest{Work: m.Work, Caps: plantest.Browser, ClientIP: lan}); !errors.Is(err, mediaplan.ErrNotFound) {
		t.Fatalf("a work in an ungranted library: %v", err)
	}
	if _, err := f.svc.Start(ctx, f.Caller, f.currentViewer(), StartRequest{Work: id.New(), Caps: plantest.Browser, ClientIP: lan}); !errors.Is(err, mediaplan.ErrNotFound) {
		t.Fatalf("no such work: %v", err)
	}
}

// TestAnotherWorksVersionIsNotFound checks that plays and track
// lists only use the work's own versions. Asking by ID for a version of
// another work returns not found.
func TestAnotherWorksVersionIsNotFound(t *testing.T) {
	f := newFixture(t, 0)
	heat := f.Movie("Heat", "mp4", 8_000_000)
	ronin := f.Movie("Ronin", "mp4", 8_000_000)
	v := f.currentViewer()
	if _, err := f.svc.Start(ctx, f.Caller, v, StartRequest{Work: heat.Work, Version: ronin.Version, Caps: plantest.Browser, ClientIP: lan}); !errors.Is(err, mediaplan.ErrNotFound) {
		t.Fatalf("playing another work's version: %v", err)
	}
	p, err := f.svc.deps.Planner.Preferred(ctx, v, f.Detail(v, heat.Work))
	if _, ok := p.Versions[heat.Version]; err != nil || !ok || len(p.Versions) != 1 {
		t.Fatalf("track lists: %v (%v), want only %s", p.Versions, err, heat.Version)
	}
}

func TestVideoTranscodeOnAnAccelerator(t *testing.T) {
	f := newFixture(t, 0)
	f.Accel.Caps = media.Capabilities{Tested: true, Accelerators: []media.Caps{plantest.QSV}, CPU: plantest.CPU}
	m := f.HDRMovie("Dune")
	s := f.mustStart(m.Work)
	v, _ := s.Decision.Selected("video")
	want := media.VideoRendition{Codec: media.H264, Profile: "high", BitDepth: 8, Width: 1920, Height: 1080, Bitrate: 20_000_000, HDR: media.ToneMap}
	if v.Method() != delivery.Transcode || v.Reason != delivery.ReasonVideoCodecUnsupported || *v.Video != want || v.Accelerator != plantest.QSV.Accelerator || v.SoftwareReason != "" {
		t.Fatalf("4K HDR HEVC in a browser: %+v %+v", v, v.Video)
	}
	if r := f.Media.Last(); r.Accelerator != plantest.QSV.Accelerator || r.Source.Codec != "hevc" || r.Video != want || r.SegmentDuration != 2*time.Second {
		t.Fatalf("the job: %+v", r)
	}
	if _, err := f.svc.HLS(ctx, s.ID, "500.m4s"); err != nil {
		t.Fatalf("a far segment: %v", err)
	}

	// A client that plays 8-bit HEVC gets HEVC from the GPU.
	hevc8 := plantest.Browser
	hevc8.Video = append(slices.Clone(plantest.Browser.Video), delivery.VideoEntry{Codec: "hevc", Delivery: []delivery.Mode{delivery.File, delivery.Stream}, Profiles: []string{"Main"}})
	s, err := f.svc.Start(ctx, f.Caller, f.Viewer, StartRequest{Work: m.Work, Caps: hevc8, ClientIP: lan})
	if v, _ := s.Decision.Selected("video"); err != nil || v.Video.Codec != media.HEVC || v.Video.Profile != "main" {
		t.Fatalf("HEVC out: %+v %v", v, err)
	}

	// A remote play capped at 4 Mbps gets 720p within the cap, the audio
	// included.
	s, err = f.svc.Start(ctx, f.Caller, f.Viewer, StartRequest{Work: m.Work, Caps: plantest.Browser, ClientIP: remote,
		Quality: Quality{MaxBitrate: 20_000_000}, RemoteQuality: &Quality{MaxBitrate: 4_000_000}})
	if v, _ := s.Decision.Selected("video"); err != nil || v.Video.Height != 720 || v.Video.Bitrate != 4_000_000-128_000 || v.Reason != delivery.ReasonVideoCodecUnsupported || s.MaxBitrate != 4_000_000 {
		t.Fatalf("remote at 4 Mbps: %+v %v", v.Video, err)
	}
	playlist, err := f.svc.HLS(ctx, s.ID, transcode.PlaylistName)
	if err != nil || s.Bitrate != 4_000_000 || !bytes.Contains(playlist.Data, []byte("BANDWIDTH=4000000,")) {
		t.Fatalf("copied audio missing from bitrate %d or playlist %s: %v", s.Bitrate, playlist.Data, err)
	}
}

func TestNoAcceleratorUsesTheCPU(t *testing.T) {
	f := newFixture(t, 0)
	f.Accel.Caps = media.Capabilities{Tested: true, Accelerators: []media.Caps{plantest.QSV}, CPU: plantest.CPU}
	f.Setting(func(s *config.Settings) { s.Accelerator = config.AcceleratorNone })
	s := f.mustStart(f.HDRMovie("Dune").Work)
	if v, _ := s.Decision.Selected("video"); v.Accelerator != "" || v.SoftwareReason != delivery.ReasonNoAccelerator || f.Media.Last().Accelerator != "" {
		t.Fatalf("no accelerator: %+v", v)
	}

	// With the setting naming an accelerator that isn't there, the play
	// uses the CPU.
	f.Setting(func(s *config.Settings) { s.Accelerator = "nvenc:0" })
	s = f.mustStart(f.HDRMovie("Arrival").Work)
	if v, _ := s.Decision.Selected("video"); v.Accelerator != "" || v.SoftwareReason != delivery.ReasonAcceleratorUnsupported {
		t.Fatalf("set to a missing accelerator: %+v", v)
	}
}

func TestBusyAcceleratorCannotFallBackToUnsupportedCodec(t *testing.T) {
	f := newFixture(t, 0)
	f.Accel.Caps = media.Capabilities{Tested: true, Accelerators: []media.Caps{plantest.QSV}, CPU: plantest.CPU}
	f.Media.Busy[plantest.QSV.Accelerator] = true
	caps := plantest.Alike([]string{"mp4"}, true, []delivery.VideoEntry{{Codec: "hevc", Profiles: []string{"Main"}, MaxBitDepth: 8}}, plantest.Browser.Audio)
	_, err := f.svc.Start(ctx, f.Caller, f.Viewer, StartRequest{Work: f.HDRMovie("Dune").Work, Caps: caps, ClientIP: lan})
	if !errors.Is(err, mediaplan.ErrNotPlayable) || !f.HasProblem("gpuFailed") || len(f.svc.Plays()) != 0 {
		t.Fatalf("HEVC-only client after busy accelerator: %v, plays %+v", err, f.svc.Plays())
	}
}

func TestABusyAcceleratorFallsBackToTheCPU(t *testing.T) {
	f := newFixture(t, 0)
	f.Accel.Caps = media.Capabilities{Tested: true, Accelerators: []media.Caps{plantest.QSV}, CPU: plantest.CPU}
	f.Media.Busy[plantest.QSV.Accelerator] = true
	s := f.mustStart(f.HDRMovie("Dune").Work)
	if v, _ := s.Decision.Selected("video"); v.Accelerator != "" || v.SoftwareReason != delivery.ReasonAcceleratorFailed || v.Video.Codec != media.H264 {
		t.Fatalf("busy GPU: %+v", v)
	}
	if f.Media.Last().Accelerator != "" || !f.HasProblem("gpuFailed") {
		t.Fatalf("job on %q; expected gpuFailed problem", f.Media.Last().Accelerator)
	}
}

// A transcode that ends up H.264, because no accelerator both encodes HEVC
// and does the job, is sized for the client's H.264.
func TestAnH264TranscodeIsSizedForH264(t *testing.T) {
	f := newFixture(t, 0)
	noToneMap := plantest.QSV
	noToneMap.ToneMap = ""
	f.Accel.Caps = media.Capabilities{Tested: true, Accelerators: []media.Caps{noToneMap}, CPU: plantest.CPU}
	caps := plantest.Alike([]string{"mp4"}, true, []delivery.VideoEntry{
		{Codec: "h264", Profiles: []string{"High"}, MaxBitDepth: 8, MaxWidth: 1280, MaxHeight: 720, MaxBitrate: 5_000_000},
		{Codec: "hevc", Profiles: []string{"Main"}, MaxBitDepth: 8, MaxWidth: 3840, MaxHeight: 2160},
	}, plantest.Browser.Audio)
	want := media.VideoRendition{Codec: media.H264, Profile: "high", BitDepth: 8, Width: 1280, Height: 720, Bitrate: 5_000_000, HDR: media.ToneMap}
	m := f.HDRMovie("Dune")
	s, err := f.svc.Start(ctx, f.Caller, f.Viewer, StartRequest{Work: m.Work, Caps: caps, ClientIP: lan})
	if v, _ := s.Decision.Selected("video"); err != nil || *v.Video != want || v.Codec != media.H264 || f.Media.Last().Video != want {
		t.Fatalf("HDR where the accelerator can't tone-map: %+v %v; the job %+v", v.Video, err, f.Media.Last().Video)
	}

	// The same after a busy accelerator sends an HEVC transcode to the CPU.
	f.Accel.Caps = media.Capabilities{Tested: true, Accelerators: []media.Caps{plantest.QSV}, CPU: plantest.CPU}
	f.Media.Busy[plantest.QSV.Accelerator] = true
	s, err = f.svc.Start(ctx, f.Caller, f.Viewer, StartRequest{Work: f.HDRMovie("Arrival").Work, Caps: caps, ClientIP: lan})
	if v, _ := s.Decision.Selected("video"); err != nil || *v.Video != want || v.Codec != media.H264 || v.SoftwareReason != delivery.ReasonAcceleratorFailed || f.Media.Last().Video != want {
		t.Fatalf("busy accelerator: %+v %+v %v; the job %+v", v, v.Video, err, f.Media.Last().Video)
	}

	// The same when the accelerator is gone by the time the job starts.
	f.Media.Busy[plantest.QSV.Accelerator] = false
	f.Accel.Later = &media.Capabilities{Tested: true, CPU: plantest.CPU}
	f.Accel.Calls.Store(0)
	s, err = f.svc.Start(ctx, f.Caller, f.Viewer, StartRequest{Work: f.HDRMovie("Sicario").Work, Caps: caps, ClientIP: lan})
	if v, _ := s.Decision.Selected("video"); err != nil || *v.Video != want || v.Codec != media.H264 || v.Encoder != "CPU" || f.Media.Last().Video != want {
		t.Fatalf("accelerator gone: %+v %+v %v; the job %+v", v, v.Video, err, f.Media.Last().Video)
	}
	if calls := f.Accel.Calls.Load(); calls != 2 {
		t.Fatalf("want one snapshot at planning and one at open, got %d", calls)
	}
}

func TestUnreadableSourceIsRefused(t *testing.T) {
	f := newFixture(t, 0)
	f.Media.Fail = media.ErrSourceUnreadable
	_, err := f.start(f.HDRMovie("Dune").Work, lan)
	var refused *mediaplan.RefusedError
	if !errors.As(err, &refused) || !errors.Is(err, mediaplan.ErrNotPlayable) || refused.Reason != delivery.RefuseTranscodeFailed {
		t.Fatalf("an unreadable source: %v", err)
	}
}

func TestTranscodeLimit(t *testing.T) {
	f := newFixture(t, 0)
	f.Setting(func(s *config.Settings) { s.VideoTranscodeLimit = 1 })
	first := f.mustStart(f.HDRMovie("Dune").Work)
	if err := f.svc.Heartbeat(ctx, f.Caller, first.ID, Heartbeat{State: StatePaused}); err != nil {
		t.Fatal(err)
	}
	_, err := f.start(f.HDRMovie("Arrival").Work, lan)
	var refused *mediaplan.RefusedError
	if !errors.As(err, &refused) || !errors.Is(err, ErrTranscodeBusy) || refused.Reason != delivery.RefuseTranscodeLimit {
		t.Fatalf("over the limit, paused or not: %v", err)
	}
	if _, err := f.start(f.Movie("Heat", "mp4", 1).Work, lan); err != nil {
		t.Fatalf("direct play over the transcode limit: %v", err)
	}
	if _, err := f.start(f.Movie("Ronin", "mkv", 1).Work, lan); err != nil {
		t.Fatalf("a remux over the transcode limit: %v", err)
	}
	if err := f.svc.Stop(ctx, f.Caller, f.Viewer, first.ID, StopRequest{}); err != nil {
		t.Fatal(err)
	}
	if _, err := f.start(f.HDRMovie("Sicario").Work, lan); err != nil {
		t.Fatalf("after the first stopped: %v", err)
	}
}

func TestMidStreamFailureFallsBackToTheCPU(t *testing.T) {
	f := newFixture(t, 0)
	f.Accel.Caps = media.Capabilities{Tested: true, Accelerators: []media.Caps{plantest.QSV}, CPU: plantest.CPU}
	f.Media.FailAfter = 5
	s := f.mustStart(f.HDRMovie("Dune").Work)
	if v, _ := s.Decision.Selected("video"); v.Accelerator == "" {
		t.Fatalf("not on the GPU: %+v", v)
	}
	// The player asks for each segment in turn, so the request after the
	// fifth waits on the job and gets its failure. A request further ahead
	// would be a far seek, which starts a new job at that point.
	playUntilFailed := func(sid id.ID, from int) error {
		for i := from; i < from+5; i++ {
			if _, err := f.svc.HLS(ctx, sid, strconv.Itoa(i)+".m4s"); err != nil {
				t.Fatalf("segment %d: %v", i, err)
			}
		}
		_, err := f.svc.HLS(ctx, sid, strconv.Itoa(from+5)+".m4s")
		return err
	}
	if err := playUntilFailed(s.ID, 0); !errors.Is(err, ErrJobFailed) {
		t.Fatalf("a segment after the GPU failed: %v", err)
	}
	// Some players only see a dropped connection when the encoder fails.
	s2, err := f.svc.Fallback(ctx, f.Caller, f.Viewer, s.ID, FailReport{Position: 40 * time.Second, Code: "networkError"})
	if err != nil {
		t.Fatal(err)
	}
	if v, _ := s2.Decision.Selected("video"); v.Method() != delivery.Transcode || v.Accelerator != "" || v.SoftwareReason != delivery.ReasonAcceleratorFailed || s2.Start != 40*time.Second {
		t.Fatalf("after a GPU failure mid-stream: %+v at %v", v, s2.Start)
	}
	if a, _ := s2.Decision.Selected("audio"); a.Method() != delivery.Transcode || a.Reason != delivery.ReasonFallback {
		t.Fatalf("the fallback's audio: %+v", a)
	}
	if !f.HasProblem("gpuFailed") {
		t.Fatal("no problem reported")
	}
	// The CPU fails too, so nothing else is left to try. Its job starts at
	// 40 s, which is segment 20.
	if err := playUntilFailed(s2.ID, 20); !errors.Is(err, ErrJobFailed) {
		t.Fatalf("on the CPU: %v", err)
	}
	if _, err := f.svc.Fallback(ctx, f.Caller, f.Viewer, s2.ID, FailReport{Position: time.Minute}); !errors.Is(err, ErrNoFallback) {
		t.Fatalf("after the CPU failed: %v", err)
	}
	if n := f.videoTranscodes(); n != 0 {
		t.Fatalf("%d video transcodes held", n)
	}
}

// TestFallbackRacesAnEnd races a fallback against a stop, an admin's stop
// and an expiry, under -race. Whichever ends the play first, no transcode
// is left without a play, and every video transcode is given back.
func TestFallbackRacesAnEnd(t *testing.T) {
	f := newFixture(t, 0)
	work := f.Movie("Ronin", "mkv", 8_000_000).Work // a remux, so the fallback is a video transcode
	for i := range 30 {
		s := f.mustStart(work)
		var wg sync.WaitGroup
		wg.Go(func() {
			if _, err := f.svc.Fallback(ctx, f.Caller, f.Viewer, s.ID, FailReport{Position: time.Minute}); err != nil && !errors.Is(err, ErrNoPlay) && !errors.Is(err, ErrPlayStopped) {
				t.Errorf("fallback: %v", err)
			}
		})
		wg.Go(func() {
			switch i % 3 {
			case 0:
				_ = f.svc.Stop(ctx, f.Caller, f.Viewer, s.ID, StopRequest{})
			case 1:
				_ = f.svc.endAny(ctx, s.ID, "")
			case 2:
				f.svc.mu.Lock()
				if live := f.svc.plays[s.ID]; live != nil {
					live.seen = time.Now().Add(-time.Hour)
				}
				f.svc.mu.Unlock()
				f.svc.endExpired(ctx)
			}
		})
		wg.Wait()
		// At most the fallback play is left, with its transcode.
		f.svc.mu.Lock()
		for _, live := range f.svc.plays {
			if live.tc == nil || !live.TranscodesVideo() {
				t.Errorf("a play left: %+v", live.Decision)
			}
		}
		f.svc.mu.Unlock()
		f.svc.endAll(ctx)
		if n := f.videoTranscodes(); n != 0 {
			t.Fatalf("%d video transcodes held", n)
		}
		if entries, err := os.ReadDir(f.TranscodeDir); err != nil || len(entries) != 0 {
			t.Fatalf("segment folders left: %v %v", entries, err)
		}
	}
}

func TestSubtitles(t *testing.T) {
	f := newFixture(t, 0)
	subDir := f.SubDir
	m := f.Builder.Movie(f.Folder, "Heat", 1995)
	f.ProbeWith(m.File, "mp4", 2*time.Hour, 8_000_000,
		media.Track{Index: 0, Kind: media.Video, Codec: "h264", Profile: "High", Width: 1920, Height: 1080, BitDepth: 8},
		media.Track{Index: 1, Kind: media.Audio, Codec: "aac", Channels: 2, Default: true},
		media.Track{Index: 2, Kind: media.Subtitle, Codec: "subrip", Language: "eng"},
		media.Track{Index: 3, Kind: media.Subtitle, Codec: "hdmv_pgs_subtitle", Language: "eng"},
	)
	if err := os.MkdirAll(filepath.Join(subDir, "x"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(subDir, "x", "heat.fr.srt"), []byte("1\n00:00:01,000 --> 00:00:02,000\nBonjour\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	f.Builder.Write(func(ctx context.Context, tx *store.Tx) error {
		if err := f.Builder.Catalog.SetExternalSubtitles(ctx, tx, m.File, []catalog.SubtitleFile{{RelPath: "Heat (1995)/Heat.en.forced.srt", Format: "srt", Language: "en", Forced: true}}); err != nil {
			return err
		}
		_, err := f.Builder.Catalog.AddDownloadedSubtitle(ctx, tx, m.File, catalog.SubtitleFile{RelPath: "x/heat.fr.srt", Format: "srt", Language: "fr"})
		return err
	})
	srt, pgs := f.Stream(m.File, 2), f.Stream(m.File, 3)
	forced, fr := f.external(m.File, "Heat (1995)/Heat.en.forced.srt"), f.external(m.File, "x/heat.fr.srt")

	// Direct play delivers the files external. The embedded SRT isn't
	// extracted and this browser can't draw PGS, so choosing either starts
	// a new play.
	s := f.mustStart(m.Work)
	if s.Decision.Summary() != delivery.DirectPlay {
		t.Fatalf("decision %+v", s.Decision)
	}
	for track, want := range map[id.ID]delivery.Mode{srt: "", pgs: "", forced: delivery.External, fr: delivery.External, {}: delivery.None} {
		if got := choiceOf(s, track); got.Delivery != want {
			t.Errorf("%v: %+v, want %q", track, got, want)
		}
	}
	if c := choiceOf(s, srt); c.Reason != delivery.ReasonSubtitlePreparing {
		t.Errorf("the SRT's reason: %q", c.Reason)
	}
	if d, ok := externalOf(s, fr); len(s.ExternalSubtitles) != 2 || !ok || d.Name != fr.String()+".vtt" || !d.Ready || d.Format != media.VTT {
		t.Fatalf("external subtitles %+v", s.ExternalSubtitles)
	}
	sf, err := f.svc.Subtitle(ctx, s.ID, fr.String()+".vtt")
	if err != nil || string(sf.Data) != "WEBVTT\n\n00:00:01.000 --> 00:00:02.000\nBonjour\n" {
		t.Fatalf("the downloaded subtitle: %q %v", sf.Data, err)
	}
	if _, err := f.svc.Subtitle(ctx, s.ID, srt.String()+".vtt"); !errors.Is(err, mediaplan.ErrNotReady) {
		t.Fatalf("an embedded track not extracted: %v", err)
	}
	for _, bad := range []string{id.New().String() + ".vtt", fr.String() + ".sup", "2.vtt", "../" + fr.String() + ".vtt", "x.ttf"} {
		if _, err := f.svc.Subtitle(ctx, s.ID, bad); !errors.Is(err, mediaplan.ErrNotFound) {
			t.Errorf("%s: %v", bad, err)
		}
	}

	// PGS selected in a browser is burned in from the source's track.
	s, err = f.svc.Start(ctx, f.Caller, f.Viewer, StartRequest{Work: m.Work, Caps: plantest.Browser, ClientIP: lan, SubtitleTrack: &pgs})
	if err != nil {
		t.Fatal(err)
	}
	if sub, _ := s.Decision.Selected("subtitle"); sub.Delivery != delivery.Burn || f.Media.Last().BurnIn == nil || f.Media.Last().BurnIn.Track != 3 {
		t.Fatalf("PGS burned in: %+v %+v", sub, f.Media.Last().BurnIn)
	}
	// The external SRT, burned in on request, is drawn from its file.
	_, err = f.svc.Start(ctx, f.Caller, f.Viewer, StartRequest{Work: m.Work, Caps: plantest.Browser, ClientIP: lan, SubtitleTrack: &forced, Settings: delivery.Settings{BurnSubtitles: true}})
	if b := f.Media.Last().BurnIn; err != nil || b == nil || b.Path != catalogtest.Abs("/media/movies1/Heat (1995)/Heat.en.forced.srt") {
		t.Fatalf("an external SRT burned in: %+v %v", b, err)
	}
	// On an app that draws no subtitle files, the downloaded subtitle goes
	// in the stream of a remux, read from its file rather than by the job.
	// Every other text track is a rendition too, the embedded one read by
	// the job, so switching needs no new play. The PGS track needs one.
	app := plantest.NoExternal(plantest.Safari)
	s, err = f.svc.Start(ctx, f.Caller, f.Viewer, StartRequest{Work: m.Work, Caps: app, ClientIP: lan, SubtitleTrack: &fr})
	if err != nil {
		t.Fatal(err)
	}
	seg, err := f.svc.HLS(ctx, s.ID, "t2-0.vtt")
	if err != nil {
		t.Fatal(err)
	}
	sub, _ := s.Decision.Selected("subtitle")
	video, _ := s.Decision.Selected("video")
	if sub.Delivery != delivery.Stream || sub.Reason != "" || video.Method() != delivery.DirectStream || video.Reason != delivery.ReasonSubtitleCodecUnsupported ||
		len(f.Media.Last().Text) != 1 || f.Media.Last().Text[0].Track != 2 {
		t.Fatalf("a downloaded subtitle on the app: %+v %+v %+v", sub, video, f.Media.Last())
	}
	if b, err := os.ReadFile(seg.Path); err != nil || !strings.Contains(string(b), "00:00:01.000 --> 00:00:02.000\nBonjour") {
		t.Fatalf("its first text segment: %q %v", b, err)
	}
	for track, want := range map[id.ID]delivery.Mode{srt: delivery.Stream, pgs: "", forced: delivery.Stream, fr: delivery.Stream, {}: delivery.None} {
		if got := choiceOf(s, track); got.Delivery != want {
			t.Errorf("%v on the app: %+v, want %q", track, got, want)
		}
	}
	if len(s.ExternalSubtitles) != 0 {
		t.Fatalf("external subtitles %+v", s.ExternalSubtitles)
	}
	pl, err := f.svc.HLS(ctx, s.ID, "index.m3u8")
	if err != nil || strings.Count(string(pl.Data), "TYPE=SUBTITLES") != 3 || defaultSubtitles(pl.Data) != 1 ||
		!strings.Contains(string(pl.Data), `DEFAULT=YES,AUTOSELECT=YES,FORCED=NO,STABLE-RENDITION-ID="`+fr.String()+`"`) {
		t.Fatalf("the multivariant playlist: %v\n%s", err, pl.Data)
	}

	// Burn-in prepares embedded text on demand before starting the encoder.
	s, err = f.svc.Start(ctx, f.Caller, f.Viewer, StartRequest{Work: m.Work, Caps: plantest.Browser, ClientIP: lan, SubtitleTrack: &srt, Settings: delivery.Settings{BurnSubtitles: true}})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.svc.HLS(ctx, s.ID, "0.m4s"); err != nil {
		t.Fatal(err)
	}
	sub, _ = s.Decision.Selected("subtitle")
	video, _ = s.Decision.Selected("video")
	if sub.Delivery != delivery.Burn || video.Method() != delivery.Transcode || f.Media.Last().BurnIn == nil || len(f.Media.Last().Text) != 0 {
		t.Fatalf("on-demand burn: %+v %+v %+v", sub, video, f.Media.Last())
	}
	for _, track := range []id.ID{pgs, forced, fr, {}} {
		if c := choiceOf(s, track); c.Delivery != "" {
			t.Errorf("switch from burn needs a new play: %+v", c)
		}
	}
}

// makePreviews puts a file's scrub previews where the previews package
// keeps them once made, and returns the folder holding their sheets.
func (f *fixture) makePreviews(file id.ID) string {
	f.T.Helper()
	cf, err := f.Builder.Catalog.File(ctx, file)
	if err != nil {
		f.T.Fatal(err)
	}
	dir := cachedir.Results{Dir: filepath.Join(f.Cache, "previews")}.Path(file, cf.Generation)
	b, err := json.Marshal(media.Previews{Interval: 10 * time.Second, Width: 320, Height: 180, Columns: 10, Rows: 10, Sheets: 3})
	if err != nil {
		f.T.Fatal(err)
	}
	f.Put(dir, "manifest.json", string(b))
	return dir
}

func TestTextTracksStreamInHLS(t *testing.T) {
	f := newFixture(t, 0)
	font := strings.Repeat("ab", 32) + ".ttf"
	m := f.Builder.Movie(f.Folder, "Heat", 1995)
	f.ProbeWith(m.File, "mkv", 2*time.Hour, 8_000_000,
		media.Track{Index: 0, Kind: media.Video, Codec: "h264", Profile: "High", Width: 1920, Height: 1080, BitDepth: 8},
		media.Track{Index: 1, Kind: media.Audio, Codec: "aac", Channels: 2, Default: true},
		media.Track{Index: 2, Kind: media.Subtitle, Codec: "subrip", Language: "eng"},
		media.Track{Index: 3, Kind: media.Subtitle, Codec: "ass", Language: "jpn"},
	)
	start := func(index int) Started {
		t.Helper()
		track := f.Stream(m.File, index)
		s, err := f.svc.Start(ctx, f.Caller, f.Viewer, StartRequest{Work: m.Work, Caps: plantest.Browser, ClientIP: lan, SubtitleTrack: &track})
		if err != nil {
			t.Fatal(err)
		}
		// A remux's job starts in the background. Fetching its first
		// segment waits until it has.
		if _, err := f.svc.HLS(ctx, s.ID, "0.m4s"); err != nil {
			t.Fatal(err)
		}
		return s
	}
	ass := f.Stream(m.File, 3)

	// An embedded SubRip track in a remux that isn't extracted is in the
	// stream from the first segment, read by the job. So is the unprepared
	// ASS track, plain, so switching to it needs no new play.
	srt := f.Stream(m.File, 2)
	s := start(2)
	sub, _ := s.Decision.Selected("subtitle")
	text := f.Media.Last().Text
	if sub.Delivery != delivery.Stream || sub.Reason != "" || len(text) != 2 || text[0].Track != 2 || text[1].Track != 3 {
		t.Fatalf("SubRip in a remux: %+v, job's text %+v", sub, text)
	}
	if c := choiceOf(s, ass); c.Delivery != delivery.Stream || c.Codec != plantest.WebVTT || len(s.ExternalSubtitles) != 0 {
		t.Fatalf("the ASS track %+v, external subtitles %+v", c, s.ExternalSubtitles)
	}
	pl, err := f.svc.HLS(ctx, s.ID, transcode.PlaylistName)
	if err != nil || !strings.Contains(string(pl.Data), `LANGUAGE="en",DEFAULT=YES`) || !strings.Contains(string(pl.Data), `LANGUAGE="ja",DEFAULT=NO`) {
		t.Fatalf("playlist %v:\n%s", err, pl.Data)
	}
	if m, err := f.svc.HLS(ctx, s.ID, "t0-0.vtt"); err != nil || filepath.Ext(m.Path) != ".vtt" || m.Type != "text/vtt; charset=utf-8" {
		t.Fatalf("text segment: %+v %v", m, err)
	}

	// An unprepared ASS track goes plain in the stream for the play, with
	// the reason, and the play asks for nothing. Once the tracks are
	// extracted, the stream reads them from their extractions instead of
	// the job.
	for _, extracted := range []bool{false, true} {
		if extracted {
			f.Extract(m.File, font, false)
		}
		s = start(3)
		text := f.Media.Last().Text
		if sub, _ := s.Decision.Selected("subtitle"); sub.Delivery != delivery.Stream || sub.Reason != delivery.ReasonSubtitlePreparing ||
			len(text) != map[bool]int{false: 2, true: 0}[extracted] {
			t.Fatalf("ASS not prepared (extracted %v): %+v, job's text %+v", extracted, sub, text)
		}
		requested := f.Requested.Take()
		if _, ok := externalOf(s, ass); ok || choiceOf(s, srt).Delivery != delivery.Stream || len(requested) != 0 || f.Extractions.Count() != 0 {
			t.Fatalf("external subtitles %+v, requested %v", s.ExternalSubtitles, requested)
		}
	}

	// Once prepared, it's drawn styled, with its fonts named by their
	// hashes, and only the SubRip track is in the stream.
	f.Extract(m.File, font, true)
	s = start(3)
	if sub, _ := s.Decision.Selected("subtitle"); sub.Delivery != delivery.External || sub.Codec != "ass" || len(f.Media.Last().Text) != 0 || len(f.Requested.Take()) != 0 {
		t.Fatalf("ASS once prepared: %+v, job's text %+v", sub, f.Media.Last().Text)
	}
	if d, ok := externalOf(s, ass); !ok || !d.Ready || d.Name != ass.String()+".ass" || !slices.Equal(d.Fonts, []string{strings.Repeat("ab", 32)}) {
		t.Fatalf("external subtitles %+v", s.ExternalSubtitles)
	}
	if pl, err := f.svc.HLS(ctx, s.ID, transcode.PlaylistName); err != nil || strings.Count(string(pl.Data), "TYPE=SUBTITLES") != 1 ||
		defaultSubtitles(pl.Data) != 0 {
		t.Fatalf("playlist with the styled track drawn: %v\n%s", err, pl.Data)
	}
}

// defaultSubtitles counts the subtitle renditions a multivariant playlist
// shows from the start.
func defaultSubtitles(pl []byte) int {
	n := 0
	for line := range strings.Lines(string(pl)) {
		if strings.Contains(line, "TYPE=SUBTITLES") && strings.Contains(line, "DEFAULT=YES") {
			n++
		}
	}
	return n
}

// A play decides styled subtitles once, as it starts. Prepared ASS is
// drawn by a client that draws ASS. For a client that doesn't, it's burned
// in from the prepared file and its fonts. Unprepared ASS goes plain in
// the stream, and a direct play becomes a remux to carry it.
func TestStyledSubtitles(t *testing.T) {
	f := newFixture(t, 0)
	m := f.Builder.Movie(f.Folder, "Heat", 1995)
	f.ProbeWith(m.File, "mkv", 2*time.Hour, 8_000_000,
		media.Track{Index: 0, Kind: media.Video, Codec: "h264", Profile: "High", Width: 1920, Height: 1080, BitDepth: 8},
		media.Track{Index: 1, Kind: media.Audio, Codec: "aac", Channels: 2, Default: true},
		media.Track{Index: 2, Kind: media.Subtitle, Codec: "subrip", Language: "eng"},
		media.Track{Index: 3, Kind: media.Subtitle, Codec: "ass", Language: "jpn"},
	)
	srt, ass := f.Stream(m.File, 2), f.Stream(m.File, 3)
	tv := plantest.Alike([]string{"mkv"}, true, plantest.Browser.Video, plantest.Browser.Audio, plantest.VTTFile, plantest.ASSFile)
	phone := tv
	phone.Subtitles = []delivery.SubtitleEntry{plantest.VTTStream, plantest.VTTFile}
	start := func(caps delivery.Capabilities, track id.ID) Started {
		t.Helper()
		s, err := f.svc.Start(ctx, f.Caller, f.Viewer, StartRequest{Work: m.Work, Caps: caps, ClientIP: lan, SubtitleTrack: &track})
		if err != nil {
			t.Fatal(err)
		}
		// An HLS play's job starts in the background. Fetching its first
		// segment waits until it has.
		if s.Decision.Delivery == delivery.Stream {
			if _, err := f.svc.HLS(ctx, s.ID, "0.m4s"); err != nil {
				t.Fatal(err)
			}
		}
		return s
	}

	// When the track isn't prepared, a client that would play the file
	// directly gets a remux with the track plain in its stream.
	s := start(tv, ass)
	video, _ := s.Decision.Selected("video")
	sub, _ := s.Decision.Selected("subtitle")
	if s.Decision.Delivery != delivery.Stream || video.Method() != delivery.DirectStream || video.Reason != delivery.ReasonSubtitlePreparing || sub.Delivery != delivery.Stream {
		t.Fatalf("not prepared: %+v", s.Decision)
	}
	// The same happens on a client that doesn't draw ASS. With SubRip
	// chosen, the ASS track is plain in the stream too, so switching to it
	// needs no new play.
	s = start(phone, ass)
	if sub, _ := s.Decision.Selected("subtitle"); sub.Delivery != delivery.Stream || sub.Reason != delivery.ReasonSubtitlePreparing || f.Media.Last().BurnIn != nil {
		t.Fatalf("not prepared, on a phone: %+v", s.Decision)
	}
	s = start(phone, srt)
	if c := choiceOf(s, ass); c.Delivery != delivery.Stream {
		t.Fatalf("the ASS track %+v", c)
	}

	// Once prepared, it's a direct play with the styled file and its fonts.
	dir := f.Extract(m.File, strings.Repeat("cd", 32)+".otf", true)
	s = start(tv, ass)
	if sub, _ := s.Decision.Selected("subtitle"); s.Decision.Summary() != delivery.DirectPlay || sub.Delivery != delivery.External || sub.Codec != "ass" {
		t.Fatalf("prepared: %+v", s.Decision)
	}
	if d, ok := externalOf(s, ass); !ok || !d.Ready || !slices.Equal(d.Fonts, []string{strings.Repeat("cd", 32)}) {
		t.Fatalf("external subtitles %+v", s.ExternalSubtitles)
	}
	// Once prepared, on a client that doesn't draw ASS, it's burned in from
	// the prepared file, with its fonts gathered for the job.
	s = start(phone, ass)
	b := f.Media.Last().BurnIn
	if sub, _ := s.Decision.Selected("subtitle"); sub.Delivery != delivery.Burn || b == nil || b.Path != filepath.Join(dir, "3.ass") || b.Fonts == "" {
		t.Fatalf("prepared, on a phone: %+v, burn-in %+v", sub, b)
	}
	// On that client, with SubRip chosen, the prepared ASS track isn't
	// offered as a file. Choosing it starts a play that burns it in.
	s = start(phone, srt)
	if c := choiceOf(s, ass); c.Delivery != "" || c.Reason != delivery.ReasonSubtitleCodecUnsupported {
		t.Fatalf("the prepared ASS track %+v", c)
	}
}

// TestTextAsListed checks that an external text subtitle comes as WebVTT,
// from any text source.
func TestTextAsListed(t *testing.T) {
	f := newFixture(t, 0)
	m := f.Builder.Movie(f.Folder, "Heat", 1995)
	f.ProbeWith(m.File, "mp4", 2*time.Hour, 8_000_000,
		media.Track{Index: 0, Kind: media.Video, Codec: "h264", Profile: "High", Width: 1920, Height: 1080, BitDepth: 8},
		media.Track{Index: 1, Kind: media.Audio, Codec: "aac", Channels: 2, Default: true},
		media.Track{Index: 2, Kind: media.Subtitle, Codec: "subrip", Language: "eng"},
		media.Track{Index: 3, Kind: media.Subtitle, Codec: "mov_text", Language: "eng"},
		media.Track{Index: 4, Kind: media.Subtitle, Codec: "webvtt", Language: "eng"},
	)
	cue := "\n\n00:00:01.000 --> 00:00:02.000\nHello\n"
	dir := f.Extract(m.File, "", false)
	for _, n := range []string{"2.vtt", "3.vtt", "4.vtt"} {
		f.Put(dir, n, "WEBVTT"+cue)
	}
	files := map[string]string{
		"x/heat.fr.srt": "1\r\n00:00:01,000 --> 00:00:02,000\r\nHello\r\n",
		"x/heat.de.vtt": "WEBVTT" + cue,
		"x/heat.es.ass": "[Events]\nFormat: Layer, Start, End, Style, Name, MarginL, MarginR, MarginV, Effect, Text\n" +
			"Dialogue: 0,0:00:01.00,0:00:02.00,Default,,0,0,0,,{\\b1}Hello\n",
	}
	for rel, data := range files {
		f.Put(filepath.Join(f.SubDir, "x"), filepath.Base(rel), data)
	}
	f.Builder.Write(func(ctx context.Context, tx *store.Tx) error {
		for rel := range files {
			lang, format, _ := strings.Cut(strings.TrimPrefix(filepath.Base(rel), "heat."), ".")
			if _, err := f.Builder.Catalog.AddDownloadedSubtitle(ctx, tx, m.File, catalog.SubtitleFile{RelPath: rel, Format: format, Language: lang}); err != nil {
				return err
			}
		}
		return nil
	})
	tracks := map[string]id.ID{"subrip": f.Stream(m.File, 2), "mov_text": f.Stream(m.File, 3), "webvtt": f.Stream(m.File, 4),
		"SubRip file": f.external(m.File, "x/heat.fr.srt"), "WebVTT file": f.external(m.File, "x/heat.de.vtt"), "ASS file": f.external(m.File, "x/heat.es.ass")}

	for _, c := range []struct {
		codec  media.Codec
		format media.SubtitleFormat
		typ    string
		body   string
	}{
		{plantest.WebVTT, media.VTT, "text/vtt; charset=utf-8", "WEBVTT" + cue},
	} {
		caps := plantest.Browser
		caps.Subtitles = []delivery.SubtitleEntry{plantest.VTTStream, {Codec: c.codec, Delivery: []delivery.Mode{delivery.External}}}
		for name, track := range tracks {
			s, err := f.svc.Start(ctx, f.Caller, f.Viewer, StartRequest{Work: m.Work, Caps: caps, ClientIP: lan, SubtitleTrack: &track})
			if err != nil {
				t.Fatal(err)
			}
			sub, _ := s.Decision.Selected(media.Subtitle)
			x, ok := externalOf(s, track)
			if sub.Delivery != delivery.External || sub.Codec != c.codec || !ok || x.Format != c.format || x.Name != track.String()+"."+c.format.Ext() || !x.Ready {
				t.Errorf("%s as %s: %+v, %+v", name, c.codec, sub, x)
				continue
			}
			got, err := f.svc.Subtitle(ctx, s.ID, x.Name)
			if got.Path != "" {
				got.Data, _ = os.ReadFile(got.Path) // an extraction served as it is
			}
			if err != nil || got.Type != c.typ || string(got.Data) != c.body {
				t.Errorf("%s as %s: %q %q %v", name, c.codec, got.Type, got.Data, err)
			}
		}
	}
}

func TestSubtitlesOnDemand(t *testing.T) {
	f := newFixture(t, 0)
	m := f.Builder.Movie(f.Folder, "Heat", 1995)
	f.ProbeWith(m.File, "mp4", 2*time.Hour, 8_000_000,
		media.Track{Index: 0, Kind: media.Video, Codec: "h264", Profile: "High", Width: 1920, Height: 1080, BitDepth: 8},
		media.Track{Index: 1, Kind: media.Audio, Codec: "aac", Channels: 2, Default: true},
		media.Track{Index: 2, Kind: media.Subtitle, Codec: "subrip", Language: "eng"},
		media.Track{Index: 3, Kind: media.Subtitle, Codec: "hdmv_pgs_subtitle", Language: "eng"},
	)

	// A text track that isn't extracted yet goes in the stream. The file
	// that would play directly is remuxed for this play, and the play asks
	// for nothing. Choosing the PGS track, which isn't extracted either,
	// starts a new play. No previews are made yet.
	srt := f.Stream(m.File, 2)
	caps := plantest.Browser
	caps.Subtitles = []delivery.SubtitleEntry{plantest.VTTStream, plantest.VTTFile, plantest.PGSFile}
	s, err := f.svc.Start(ctx, f.Caller, f.Viewer, StartRequest{Work: m.Work, Caps: caps, ClientIP: lan, SubtitleTrack: &srt})
	if err != nil {
		t.Fatal(err)
	}
	sub, _ := s.Decision.Selected("subtitle")
	video, _ := s.Decision.Selected("video")
	if s.Decision.Summary() != delivery.DirectStream || sub.Delivery != delivery.Stream || video.Reason != delivery.ReasonSubtitlePreparing {
		t.Fatalf("decision %+v", s.Decision)
	}
	if c := choiceOf(s, f.Stream(m.File, 3)); c.Delivery != "" || c.Reason != delivery.ReasonSubtitlePreparing || len(s.ExternalSubtitles) != 0 || s.Previews {
		t.Fatalf("the PGS track %+v, external subtitles %+v, previews %v", c, s.ExternalSubtitles, s.Previews)
	}
	if _, err := f.svc.Subtitle(ctx, s.ID, srt.String()+".vtt"); !errors.Is(err, mediaplan.ErrNotReady) {
		t.Fatalf("before extraction: %v", err)
	}
	if _, err := f.svc.Preview(ctx, s.ID, PreviewManifest); !errors.Is(err, mediaplan.ErrNotFound) {
		t.Errorf("previews before they're made: %v", err)
	}

	// A PGS track that isn't extracted yet is burned in, and the play asks
	// for nothing.
	pgs := f.Stream(m.File, 3)
	s, err = f.svc.Start(ctx, f.Caller, f.Viewer, StartRequest{Work: m.Work, Caps: caps, ClientIP: lan, SubtitleTrack: &pgs})
	if err != nil {
		t.Fatal(err)
	}
	if sub, _ := s.Decision.Selected("subtitle"); sub.Delivery != delivery.Burn || sub.Reason != delivery.ReasonSubtitlePreparing {
		t.Fatalf("PGS not extracted: %+v", s.Decision)
	}
	if requested := f.Requested.Take(); len(requested) != 0 || f.Extractions.Count() != 0 {
		t.Fatalf("plays asked for %v, extracted %d times", requested, f.Extractions.Count())
	}

	// Once extracted, the next play plays the file and draws the track
	// from its extraction.
	dir := f.Extract(m.File, "", false)
	s, err = f.svc.Start(ctx, f.Caller, f.Viewer, StartRequest{Work: m.Work, Caps: caps, ClientIP: lan, SubtitleTrack: &srt})
	if err != nil {
		t.Fatal(err)
	}
	if s.Decision.Summary() != delivery.DirectPlay {
		t.Errorf("extracted: %+v", s.Decision)
	}
	if sf, err := f.svc.Subtitle(ctx, s.ID, srt.String()+".vtt"); err != nil || sf.Path != filepath.Join(dir, "2.vtt") {
		t.Errorf("the SubRip track: %+v %v", sf, err)
	}

	// Previews, once made, are in a new play's response.
	previewDir := f.makePreviews(m.File)
	s = f.mustStart(m.Work)
	manifest, err := f.svc.Preview(ctx, s.ID, PreviewManifest)
	if !s.Previews || err != nil || !strings.Contains(string(manifest.Data), `"sheets":["sheet-0.webp","sheet-1.webp","sheet-2.webp"]`) {
		t.Errorf("previews %v: %s %v", s.Previews, manifest.Data, err)
	}
	if sheet, err := f.svc.Preview(ctx, s.ID, "sheet-2.webp"); err != nil || sheet.Path != filepath.Join(previewDir, "sheet-2.webp") {
		t.Errorf("a sheet: %+v %v", sheet, err)
	}
	if _, err := f.svc.Preview(ctx, s.ID, "sheet-3.webp"); !errors.Is(err, mediaplan.ErrNotFound) {
		t.Errorf("no such sheet: %v", err)
	}
}

// external returns the ID of a file's subtitle file at a path.
func (f *fixture) external(file id.ID, rel string) id.ID {
	f.T.Helper()
	cf, err := f.Builder.Catalog.File(ctx, file)
	if err != nil {
		f.T.Fatal(err)
	}
	for _, x := range cf.SubtitleFiles {
		if x.RelPath == rel {
			return x.ID
		}
	}
	f.T.Fatalf("no subtitle file %s in %+v", rel, cf.SubtitleFiles)
	return id.ID{}
}

func TestDefaultTracks(t *testing.T) {
	f := newFixture(t, 0)
	m := f.Builder.Movie(f.Folder, "Akira", 1988)
	f.Anime(m.File)

	// With no preferences, the play gets the default audio and the forced
	// subtitles in its language. The default flag on the full track isn't
	// trusted.
	s := f.mustStart(m.Work)
	if audioOf(s) != f.Stream(m.File, 1) || subtitleOf(s) != f.Stream(m.File, 4) {
		t.Fatalf("defaults: audio %v, subtitles %v", audioOf(s), subtitleOf(s))
	}

	for _, c := range []struct {
		name                   string
		audio, subtitles, mode string
		metadataLanguage       string // the server's metadata language; en when empty
		wantAudio, wantSub     int    // stream indexes; -1 means off
	}{
		{name: "Japanese audio, foreign audio only", audio: "ja", subtitles: "en", mode: users.SubtitlesSmart, wantAudio: 2, wantSub: 3},
		{name: "original audio, foreign audio only", subtitles: "en", mode: users.SubtitlesSmart, wantAudio: 1, wantSub: 4},
		{name: "foreign audio only in the server's language", audio: "ja", mode: users.SubtitlesSmart, wantAudio: 2, wantSub: 3},
		{name: "foreign audio only, no track in the language", audio: "ja", subtitles: "fr", mode: users.SubtitlesSmart, wantAudio: 2, wantSub: -1},
		{name: "foreign audio only, the server's language has none", audio: "ja", mode: users.SubtitlesSmart, metadataLanguage: "fr", wantAudio: 2, wantSub: -1},
		{name: "always", subtitles: "en", mode: users.SubtitlesAlways, wantAudio: 1, wantSub: 3},
		{name: "always, no track in the language", subtitles: "de", mode: users.SubtitlesAlways, wantAudio: 1, wantSub: 4},
		{name: "only forced, Japanese audio", audio: "ja", subtitles: "en", mode: users.SubtitlesForced, wantAudio: 2, wantSub: -1},
		{name: "off", subtitles: "en", mode: users.SubtitlesNone, wantAudio: 1, wantSub: -1},
		{name: "a language the file doesn't have", audio: "fr", mode: users.SubtitlesForced, wantAudio: 1, wantSub: 4},
	} {
		lang := cmp.Or(c.metadataLanguage, "en")
		f.Setting(func(s *config.Settings) { s.MetadataLanguage = lang })
		change := users.PlaybackChange{AudioLanguage: &c.audio, SubtitleLanguage: &c.subtitles, SubtitleMode: &c.mode}
		if err := f.Users.EditPreferences(ctx, f.Viewer, users.PreferencesChange{Playback: &change}); err != nil {
			t.Fatal(err)
		}
		if s := f.mustStart(m.Work); audioOf(s) != f.Stream(m.File, c.wantAudio) || subtitleOf(s) != f.Stream(m.File, c.wantSub) {
			t.Errorf("%s: audio %v, subtitles %v; want streams %d, %d", c.name, audioOf(s), subtitleOf(s), c.wantAudio, c.wantSub)
		}
	}
}

func TestASeriesRemembersItsTracks(t *testing.T) {
	f := newFixture(t, 0)
	series, shows := f.Builder.Series("Cowboy Bebop"), f.FolderOf(catalog.Shows)
	e1, e2 := f.Builder.Episode(shows, series, 1, 1), f.Builder.Episode(shows, series, 1, 2)
	f.Anime(e1.File)
	f.Anime(e2.File)
	// is reports whether a play plays a file's tracks at these stream
	// indexes (-1 for off).
	is := func(s Started, file id.ID, audio, sub int) bool {
		return audioOf(s) == f.Stream(file, audio) && subtitleOf(s) == f.Stream(file, sub)
	}
	audio, sdh := f.Stream(e1.File, 2), f.Stream(e1.File, 5)
	if _, err := f.svc.Start(ctx, f.Caller, f.Viewer, StartRequest{Work: e1.Work, Caps: plantest.Browser, ClientIP: lan, AudioTrack: &audio, SubtitleTrack: &sdh, SaveForSeries: []string{"audio", "subtitle"}}); err != nil {
		t.Fatal(err)
	}
	s := f.mustStart(e2.Work)
	if !is(s, e2.File, 2, 5) {
		t.Fatalf("the next episode: audio %v, subtitles %v", audioOf(s), subtitleOf(s))
	}
	var off id.ID
	if _, err := f.svc.Start(ctx, f.Caller, f.Viewer, StartRequest{SaveForSeries: []string{"subtitle"}, Work: e2.Work, Caps: plantest.Browser, ClientIP: lan, SubtitleTrack: &off}); err != nil {
		t.Fatal(err)
	}
	if s = f.mustStart(e1.Work); !is(s, e1.File, 2, -1) {
		t.Fatalf("subtitles turned off: audio %v, subtitles %v", audioOf(s), subtitleOf(s))
	}

	// When the user doesn't remember choices, each episode starts from the
	// user's defaults, and choices aren't saved.
	if err := f.Users.EditPreferences(ctx, f.Viewer, users.PreferencesChange{Playback: &users.PlaybackChange{RememberTracks: new(false)}}); err != nil {
		t.Fatal(err)
	}
	if s = f.mustStart(e2.Work); !is(s, e2.File, 1, 4) {
		t.Fatalf("not remembering: audio %v, subtitles %v", audioOf(s), subtitleOf(s))
	}
	full := f.Stream(e2.File, 3)
	if _, err := f.svc.Start(ctx, f.Caller, f.Viewer, StartRequest{SaveForSeries: []string{"subtitle"}, Work: e2.Work, Caps: plantest.Browser, ClientIP: lan, SubtitleTrack: &full}); err != nil {
		t.Fatal(err)
	}
	if err := f.Users.EditPreferences(ctx, f.Viewer, users.PreferencesChange{Playback: &users.PlaybackChange{RememberTracks: new(true)}}); err != nil {
		t.Fatal(err)
	}
	if s = f.mustStart(e1.Work); !is(s, e1.File, 2, -1) {
		t.Fatalf("remembering again: audio %v, subtitles %v", audioOf(s), subtitleOf(s))
	}
}

func TestSubtitleSwitchPreservesNewerSeriesAudio(t *testing.T) {
	f := newFixture(t, 0)
	series, shows := f.Builder.Series("Cowboy Bebop"), f.FolderOf(catalog.Shows)
	first, next := f.Builder.Episode(shows, series, 1, 1), f.Builder.Episode(shows, series, 1, 2)
	f.Anime(first.File)
	f.Anime(next.File)
	play := f.mustStart(first.Work)

	// The episode page changes audio while the first episode is still playing.
	japanese := f.Stream(next.File, 2)
	if err := f.svc.deps.Planner.ChooseTracks(ctx, f.Viewer, next.Work, mediaplan.TrackPick{Audio: &japanese}); err != nil {
		t.Fatal(err)
	}
	full := f.Stream(first.File, 3)
	// A periodic report can arrive before the user's explicit change.
	if err := f.svc.Heartbeat(ctx, f.Caller, play.ID, Heartbeat{Position: time.Minute, Subtitle: &full}); err != nil {
		t.Fatal(err)
	}
	if started := f.mustStart(next.Work); subtitleOf(started) == f.Stream(next.File, 3) {
		t.Fatal("a passive heartbeat saved a subtitle choice")
	}
	if err := f.svc.Heartbeat(ctx, f.Caller, play.ID, Heartbeat{SaveForSeries: []string{"subtitle"}, Position: time.Minute, Subtitle: &full}); err != nil {
		t.Fatal(err)
	}
	started := f.mustStart(next.Work)
	if audioOf(started) != japanese || subtitleOf(started) != f.Stream(next.File, 3) {
		t.Fatalf("next episode got audio %v and subtitles %v", audioOf(started), subtitleOf(started))
	}
}

func TestPreferredIsWhatAPlayStartsWith(t *testing.T) {
	f := newFixture(t, 0)
	series, shows := f.Builder.Series("Cowboy Bebop"), f.FolderOf(catalog.Shows)
	e1, e2 := f.Builder.Episode(shows, series, 1, 1), f.Builder.Episode(shows, series, 1, 2)
	f.Anime(e1.File)
	f.Anime(e2.File)
	// matches reports whether an episode's preferred tracks are those its
	// play starts with.
	matches := func(e catalogtest.Item) bool {
		t.Helper()
		p, err := f.svc.deps.Planner.Preferred(ctx, f.Viewer, f.Detail(f.Viewer, e.Work))
		if err != nil {
			t.Fatal(err)
		}
		s := f.mustStart(e.Work)
		got := p.Versions[e.Version]
		return p.RememberSeriesTracks && got.Audio == audioOf(s) && got.Subtitle == subtitleOf(s)
	}
	if !matches(e1) {
		t.Fatal("defaults: preferred tracks differ from the play's")
	}

	// A subtitle switched without a new play becomes the series' choice.
	s := f.mustStart(e1.Work)
	full := f.Stream(e1.File, 3)
	if err := f.svc.Heartbeat(ctx, f.Caller, s.ID, Heartbeat{SaveForSeries: []string{"subtitle"}, Position: time.Minute, Subtitle: &full}); err != nil {
		t.Fatal(err)
	}
	if !matches(e2) || subtitleOf(f.mustStart(e2.Work)) != f.Stream(e2.File, 3) {
		t.Fatal("after a switch: the next episode doesn't start with full subtitles")
	}
	var off id.ID
	if err := f.svc.Heartbeat(ctx, f.Caller, s.ID, Heartbeat{SaveForSeries: []string{"subtitle"}, Position: time.Minute, Subtitle: &off}); err != nil {
		t.Fatal(err)
	}
	if !matches(e2) || !subtitleOf(f.mustStart(e2.Work)).IsZero() {
		t.Fatal("after switching off: the next episode starts with subtitles")
	}

	// A movie's choices aren't remembered.
	m := f.Builder.Movie(f.Folder, "Akira", 1988)
	f.Anime(m.File)
	if p, err := f.svc.deps.Planner.Preferred(ctx, f.Viewer, f.Detail(f.Viewer, m.Work)); err != nil || p.RememberSeriesTracks {
		t.Fatalf("a movie: %+v, %v", p, err)
	}
}

func TestChoosingOnlyAudioLeavesSubtitlesToTheMode(t *testing.T) {
	f := newFixture(t, 0)
	series, shows := f.Builder.Series("Cowboy Bebop"), f.FolderOf(catalog.Shows)
	e1, e2 := f.Builder.Episode(shows, series, 1, 1), f.Builder.Episode(shows, series, 1, 2)
	f.Anime(e1.File)
	f.Anime(e2.File)
	en, smart := "en", users.SubtitlesSmart
	if err := f.Users.EditPreferences(ctx, f.Viewer, users.PreferencesChange{Playback: &users.PlaybackChange{SubtitleLanguage: &en, SubtitleMode: &smart}}); err != nil {
		t.Fatal(err)
	}
	japanese := f.Stream(e1.File, 2)
	if _, err := f.svc.Start(ctx, f.Caller, f.Viewer, StartRequest{SaveForSeries: []string{"audio"}, Work: e1.Work, Caps: plantest.Browser, ClientIP: lan, AudioTrack: &japanese}); err != nil {
		t.Fatal(err)
	}
	// Japanese audio in smart mode shows full English subtitles.
	if s := f.mustStart(e2.Work); audioOf(s) != f.Stream(e2.File, 2) || subtitleOf(s) != f.Stream(e2.File, 3) {
		t.Fatalf("the next episode: audio %v, subtitles %v", audioOf(s), subtitleOf(s))
	}
}

func TestAChosenTrackNamesItsVersion(t *testing.T) {
	f := newFixture(t, 0)
	m, smallVersion, audio, sub := f.TwoVersions()
	if s := f.mustStart(m.Work); s.Version != m.Version {
		t.Fatalf("no choice: version %v, want the first, %v", s.Version, m.Version)
	}

	// Choosing the smaller version's tracks without naming a version plays
	// that version.
	s, err := f.svc.Start(ctx, f.Caller, f.Viewer, StartRequest{Work: m.Work, Caps: plantest.Browser, ClientIP: lan, AudioTrack: &audio, SubtitleTrack: &sub})
	if err != nil {
		t.Fatal(err)
	}
	if s.Version != smallVersion || audioOf(s) != audio || subtitleOf(s) != sub {
		t.Fatalf("tracks without a version: version %v, audio %v, subtitles %v", s.Version, audioOf(s), subtitleOf(s))
	}
	var off id.ID
	if s, err = f.svc.Start(ctx, f.Caller, f.Viewer, StartRequest{Work: m.Work, Caps: plantest.Browser, ClientIP: lan, AudioTrack: &audio, SubtitleTrack: &off}); err != nil || s.Version != smallVersion {
		t.Fatalf("audio without a version, subtitles off: version %v, err %v", s.Version, err)
	}

	// A track from a version other than the chosen one isn't found.
	if _, err := f.svc.Start(ctx, f.Caller, f.Viewer, StartRequest{Work: m.Work, Version: m.Version, Caps: plantest.Browser, ClientIP: lan, AudioTrack: &audio}); !errors.Is(err, mediaplan.ErrNotFound) {
		t.Fatalf("another version's track: %v", err)
	}
}

func TestAPlayWithNoChoicePlaysTheDefaultVersion(t *testing.T) {
	f := newFixture(t, 0)
	stop := func(s Started) {
		t.Helper()
		if err := f.svc.Stop(ctx, f.Caller, f.Viewer, s.ID, StopRequest{Position: ptr(10 * time.Minute)}); err != nil {
			t.Fatal(err)
		}
	}
	m := f.Movie("Heat", "mp4", 8_000_000)
	small := f.Builder.File(f.Folder, "Heat (2000)/Heat 576p.mkv")
	smallVersion := f.Builder.Version([]id.ID{small}, m.Work)
	f.ProbeWith(small, "mkv", 2*time.Hour, 1_500_000,
		media.Track{Index: 0, Kind: media.Video, Codec: "h264", Profile: "High", Width: 720, Height: 576, BitDepth: 8},
		media.Track{Index: 1, Kind: media.Audio, Codec: "aac", Channels: 2, Default: true},
	)
	s := f.mustStart(m.Work)
	if s.Version != m.Version {
		t.Fatalf("none played: version %v, want the first, %v", s.Version, m.Version)
	}
	stop(s)
	s, err := f.svc.Start(ctx, f.Caller, f.Viewer, StartRequest{Work: m.Work, Version: smallVersion, Caps: plantest.Browser, ClientIP: lan})
	if err != nil {
		t.Fatal(err)
	}
	stop(s)
	if s = f.mustStart(m.Work); s.Version != smallVersion {
		t.Fatalf("after playing the 576p version: version %v, want it again", s.Version)
	}
	stop(s)
	var off id.ID
	if s, err = f.svc.Start(ctx, f.Caller, f.Viewer, StartRequest{Work: m.Work, Caps: plantest.Browser, ClientIP: lan, SubtitleTrack: &off}); err != nil || s.Version != smallVersion {
		t.Fatalf("subtitles off and no version: version %v, %v; want the last played", s.Version, err)
	}
	stop(s)

	// A version whose file is gone is passed over until the file returns.
	f.Builder.Write(func(ctx context.Context, tx *store.Tx) error { return f.Builder.MarkGone(ctx, tx, small) })
	if s = f.mustStart(m.Work); s.Version != m.Version {
		t.Fatalf("the last played version gone: version %v, want the first, %v", s.Version, m.Version)
	}
	stop(s)
	if _, err := f.svc.Start(ctx, f.Caller, f.Viewer, StartRequest{Work: m.Work, Version: smallVersion, Caps: plantest.Browser, ClientIP: lan}); !errors.Is(err, mediaplan.ErrNotFound) {
		t.Fatalf("the gone version named: %v, want not found", err)
	}
	f.Builder.File(f.Folder, "Heat (2000)/Heat 576p.mkv")
	if s, err = f.svc.Start(ctx, f.Caller, f.Viewer, StartRequest{Work: m.Work, Version: smallVersion, Caps: plantest.Browser, ClientIP: lan}); err != nil || s.Version != smallVersion {
		t.Fatalf("the gone version's file back: version %v, %v; want it", s.Version, err)
	}
}

// trackID returns the ID of a file's embedded track of the given kind at
// the given stream index, or the zero ID.
func trackID(f catalog.File, kind media.TrackKind, index int) id.ID {
	if i := slices.IndexFunc(f.Tracks, func(t catalog.Track) bool { return t.Type == string(kind) && t.Index == index }); i >= 0 {
		return f.Tracks[i].ID
	}
	return id.ID{}
}

// countingKeys records how many times the transcoder asked for keyframes
// and returns the configured index.
type countingKeys struct {
	mu       sync.Mutex
	calls    int
	keys     []media.Keyframe
	complete bool
	err      error
}

func (k *countingKeys) Keyframes(context.Context, string) ([]media.Keyframe, bool, error) {
	k.mu.Lock()
	defer k.mu.Unlock()
	k.calls++
	return k.keys, k.complete, k.err
}

func (k *countingKeys) reset(keys []media.Keyframe, complete bool) {
	k.mu.Lock()
	defer k.mu.Unlock()
	k.calls, k.keys, k.complete = 0, keys, complete
}

func (k *countingKeys) count() int {
	k.mu.Lock()
	defer k.mu.Unlock()
	return k.calls
}

// TestKeyframesReadOnlyForVideoCopy verifies that container keyframes are
// only read when the stream decision actually copies video, and that a
// missing index falls back to encoding with ReasonKeyframeIndexMissing.
func TestKeyframesReadOnlyForVideoCopy(t *testing.T) {
	f := newFixture(t, 0)
	keys := &countingKeys{}
	f.useTranscoder(transcode.Options{Keys: keys})

	mp4 := f.Movie("Direct", "mp4", 8_000_000)
	mkv := f.Movie("Remux", "mkv", 8_000_000)

	var good []media.Keyframe
	for at := time.Duration(0); at < 3*time.Hour; at += 7 * time.Second {
		good = append(good, media.Keyframe{Time: at})
	}

	// 1. Direct play: 0 keyframe reads.
	keys.reset(good, true)
	st, err := f.svc.Start(ctx, f.Caller, f.Viewer, StartRequest{Work: mp4.Work, Caps: plantest.Browser, ClientIP: lan})
	if err != nil {
		t.Fatal(err)
	}
	if st.Decision.Delivery != delivery.File {
		t.Fatalf("direct play delivery = %s, want file", st.Decision.Delivery)
	}
	if n := keys.count(); n != 0 {
		t.Errorf("direct play read keyframes %d times, want 0", n)
	}

	// 2. Encoded video (bitrate cap): 0 keyframe reads.
	keys.reset(good, true)
	st, err = f.svc.Start(ctx, f.Caller, f.Viewer, StartRequest{
		Work: mkv.Work, Caps: plantest.Browser, ClientIP: lan,
		Quality: Quality{Mode: QualityLimit, MaxBitrate: 4_000_000},
	})
	if err != nil {
		t.Fatal(err)
	}
	if v, ok := st.Decision.Selected(media.Video); !ok || !v.Transcoded() {
		t.Fatalf("capped play video = %+v, want transcoded", v)
	}
	if n := keys.count(); n != 0 {
		t.Errorf("encoded video read keyframes %d times, want 0", n)
	}

	// 3. Copy with a good index: 1 read, and the playlist follows the index.
	keys.reset(good, true)
	st, err = f.svc.Start(ctx, f.Caller, f.Viewer, StartRequest{Work: mkv.Work, Caps: plantest.Browser, ClientIP: lan})
	if err != nil {
		t.Fatal(err)
	}
	if v, ok := st.Decision.Selected(media.Video); !ok || st.Decision.Delivery != delivery.Stream || v.Video == nil || v.Video.Codec != media.Copy {
		t.Fatalf("remux decision = %s %+v, want stream copy", st.Decision.Delivery, v)
	}
	if n := keys.count(); n != 1 {
		t.Errorf("copy with good index read keyframes %d times, want 1", n)
	}
	playlist, err := f.svc.HLS(ctx, st.ID, "main.m3u8")
	if err != nil || !strings.Contains(string(playlist.Data), "#EXTINF:7.000000,") {
		t.Errorf("remux playlist didn't use 7s keyframe spans: err=%v\n%s", err, playlist.Data)
	}

	// 4. Copy with no index: 1 read, re-decided as an encode with ReasonKeyframeIndexMissing.
	keys.reset(nil, false)
	st, err = f.svc.Start(ctx, f.Caller, f.Viewer, StartRequest{Work: mkv.Work, Caps: plantest.Browser, ClientIP: lan})
	if err != nil {
		t.Fatal(err)
	}
	if n := keys.count(); n != 1 {
		t.Errorf("copy with no index read keyframes %d times, want 1", n)
	}
	v, ok := st.Decision.Selected(media.Video)
	if !ok || st.Decision.Delivery != delivery.Stream || !v.Transcoded() || v.Reason != delivery.ReasonKeyframeIndexMissing {
		t.Fatalf("copy with no index video = %+v, want transcoded with %s", v, delivery.ReasonKeyframeIndexMissing)
	}

	// With no index, boost must still allow direct play of the compatible track.
	alt := f.Movie("Alternate", "mkv", 8_000_000)
	f.ProbeWith(alt.File, "mkv", 2*time.Hour, 8_000_000,
		media.Track{Index: 0, Kind: media.Video, Codec: "h264", Width: 1920, Height: 1080, BitDepth: 8},
		media.Track{Index: 1, Kind: media.Audio, Codec: "truehd", Channels: 8, Default: true, Language: "eng"},
		media.Track{Index: 2, Kind: media.Audio, Codec: "ac3", Channels: 6, Language: "eng"})
	st, err = f.svc.Start(ctx, f.Caller, f.Viewer, StartRequest{Work: alt.Work, Caps: dolbyTV, ClientIP: lan, DialogueBoost: true})
	if err != nil || st.Decision.Delivery != delivery.File || audioOf(st) != f.Stream(alt.File, 2) {
		t.Fatalf("boost with no index should play AC-3 directly: %+v %v", st.Decision, err)
	}
}

func TestQualityRestartPreservesSmartSubtitles(t *testing.T) {
	f := newFixture(t, 0)
	series, shows := f.Builder.Series("Bebop"), f.FolderOf(catalog.Shows)
	e1, e2 := f.Builder.Episode(shows, series, 1, 1), f.Builder.Episode(shows, series, 1, 2)
	f.Anime(e1.File)
	f.Anime(e2.File)
	en, smart := "en", users.SubtitlesSmart
	if err := f.Users.EditPreferences(ctx, f.Viewer, users.PreferencesChange{Playback: &users.PlaybackChange{SubtitleLanguage: &en, SubtitleMode: &smart}}); err != nil {
		t.Fatal(err)
	}
	first := f.mustStart(e1.Work)
	sid := subtitleOf(first)
	if sid.IsZero() {
		t.Fatal("no auto sub")
	}
	_, err := f.svc.Start(ctx, f.Caller, f.Viewer, StartRequest{Work: e1.Work, Caps: plantest.Browser, ClientIP: lan, SubtitleTrack: &sid, SaveForSeries: []string{}, Quality: Quality{Mode: QualityLimit, MaxBitrate: 4000000}})
	if err != nil {
		t.Fatal(err)
	}
	ja := f.Stream(e2.File, 2)
	next, err := f.svc.Start(ctx, f.Caller, f.Viewer, StartRequest{SaveForSeries: []string{"audio"}, Work: e2.Work, Caps: plantest.Browser, ClientIP: lan, AudioTrack: &ja})
	if err != nil {
		t.Fatal(err)
	}
	if subtitleOf(next) != f.Stream(e2.File, 3) {
		t.Fatal("quality restart overwrote smart subtitles")
	}
}

func TestAutomaticVersionTriesCompatibleCopy(t *testing.T) {
	f := newFixture(t, 0)
	m, small, _, _ := f.TwoVersions()
	caps := plantest.Browser
	caps.Video = []delivery.VideoEntry{{Codec: "h264", Delivery: []delivery.Mode{delivery.File}, MaxHeight: 720}}
	caps.File = &delivery.FileCaps{Containers: []string{"mkv"}, TrackSelection: true}
	caps.Audio = []delivery.AudioEntry{{Codec: "aac", Delivery: []delivery.Mode{delivery.File}, MaxChannels: 2}}
	off := id.ID{}
	r := StartRequest{Work: m.Work, Caps: caps, ClientIP: lan, SubtitleTrack: &off}
	auto, a := f.svc.Start(ctx, f.Caller, f.Viewer, r)
	r.Version = small
	_, b := f.svc.Start(ctx, f.Caller, f.Viewer, r)
	if a != nil || b != nil || auto.Version != small {
		t.Fatalf("automatic %v, explicit %v, want smaller version", a, b)
	}
	r.Version = m.Version
	if _, err := f.svc.Start(ctx, f.Caller, f.Viewer, r); err == nil {
		t.Fatal("explicit incompatible version silently replaced")
	}
}

func TestBoostDoesNotRequireVideoSlot(t *testing.T) {
	f := newFixture(t, 0)
	f.Setting(func(s *config.Settings) { s.VideoTranscodeLimit = 1 })
	f.mustStart(f.HDRMovie("Dune").Work)
	m := f.Movie("Heat", "mp4", 8000000)
	caps := plantest.Browser
	caps.Video = []delivery.VideoEntry{{Codec: "h264", Delivery: []delivery.Mode{delivery.File}}, {Codec: "h264", Delivery: []delivery.Mode{delivery.Stream}, MaxHeight: 720}}
	r := StartRequest{Work: m.Work, Caps: caps, ClientIP: lan, DialogueBoost: true}
	boosted, a := f.svc.Start(ctx, f.Caller, f.Viewer, r)
	r.DialogueBoost = false
	s, b := f.svc.Start(ctx, f.Caller, f.Viewer, r)
	if a != nil || b != nil || boosted.Decision.Delivery != delivery.File || boosted.Decision.DialogueBoost != nil || s.Decision.Delivery != delivery.File {
		t.Fatalf("boost %v, plain %v, got %+v", a, b, boosted.Decision)
	}
}

func TestUnknownProcessFailureRetriesWithoutBlamingAccelerator(t *testing.T) {
	f := newFixture(t, 0)
	f.Accel.Caps = media.Capabilities{Tested: true, Accelerators: []media.Caps{plantest.QSV}, CPU: plantest.CPU}
	f.Media.Fail = media.ErrProcessFailed
	_, err := f.start(f.HDRMovie("Dune").Work, lan)
	if !errors.Is(err, mediaplan.ErrNotPlayable) || f.Media.Last().Accelerator != "" || f.HasProblem("gpuFailed") {
		t.Fatalf("unclassified process failure: %v", err)
	}
}

func TestSourceFailureDoesNotBlameAccelerator(t *testing.T) {
	f := newFixture(t, 0)
	f.Accel.Caps = media.Capabilities{Tested: true, Accelerators: []media.Caps{plantest.QSV}, CPU: plantest.CPU}
	f.Media.FailAfter, f.Media.FailKind = 1, media.ErrSourceCorrupt
	s := f.mustStart(f.HDRMovie("Dune").Work)
	if _, err := f.svc.HLS(ctx, s.ID, "1.m4s"); !errors.Is(err, media.ErrSourceCorrupt) {
		t.Fatalf("expected corrupt source, got %v", err)
	}
	retry, err := f.svc.Fallback(ctx, f.Caller, f.Viewer, s.ID, FailReport{})
	v, _ := retry.Decision.Selected(media.Video)
	if err != nil || v.SoftwareReason != delivery.ReasonFallback || f.HasProblem("gpuFailed") {
		t.Fatalf("unexpected accelerator failure: %+v, %v", v, err)
	}
}

func TestStreamDoesNotServeOriginal(t *testing.T) {
	f := newFixture(t, 0)
	m := f.Movie("Heat", "mp4", 8_000_000)
	s, err := f.svc.Start(ctx, f.Caller, f.Viewer, StartRequest{Work: m.Work, Caps: plantest.Browser, ClientIP: remote, Quality: Quality{MaxBitrate: 2_000_000}})
	if err != nil || s.Decision.Delivery != delivery.Stream {
		t.Fatalf("expected stream: %v", err)
	}
	if _, err := f.svc.File(ctx, s.ID, 0); !errors.Is(err, mediaplan.ErrNotFound) {
		t.Fatalf("original available for a capped stream: %v", err)
	}
}

func TestBoostStartFailurePlaysOriginal(t *testing.T) {
	f := newFixture(t, 0)
	f.Media.Fail = media.ErrEncoderFailed
	m := f.Movie("Heat", "mp4", 8_000_000)
	s, err := f.svc.Start(ctx, f.Caller, f.Viewer, StartRequest{Work: m.Work, Caps: plantest.Browser, ClientIP: lan, DialogueBoost: true})
	if err != nil || s.Decision.Delivery != delivery.File || s.Decision.DialogueBoost != nil {
		t.Fatalf("failed boost: %v %v", s.Decision.Delivery, err)
	}
}

func TestCancelledRemuxIsNotPublished(t *testing.T) {
	f := newFixture(t, 0)
	start, cancel := context.WithCancel(ctx)
	defer cancel()
	f.useTranscoder(transcode.Options{
		Keys: plantest.Every2s{}, Free: func(string) (uint64, error) { cancel(); return 1 << 40, nil },
	})
	m := f.Movie("Remux", "mkv", 8_000_000)
	_, err := f.svc.Start(start, f.Caller, f.Viewer, StartRequest{Work: m.Work, Caps: plantest.Browser, ClientIP: lan})
	if !errors.Is(err, context.Canceled) || len(f.svc.Plays()) != 0 {
		t.Fatalf("cancelled start: %v, plays %d", err, len(f.svc.Plays()))
	}
	if dirs, err := os.ReadDir(f.TranscodeDir); err != nil || len(dirs) != 0 {
		t.Fatalf("orphaned stream: %v %v", dirs, err)
	}
}

func TestUnreadableRemuxOnlyRefusesThatVersion(t *testing.T) {
	f := newFixture(t, 0)
	f.useTranscoder(transcode.Options{Keys: &countingKeys{err: media.ErrSourceUnreadable}})
	m := f.Movie("Heat", "mkv", 8_000_000)
	other := f.Builder.File(f.Folder, "Heat 720p.mp4")
	version := f.Builder.Version([]id.ID{other}, m.Work)
	f.ProbeWith(other, "mp4", 2*time.Hour, 2_000_000,
		media.Track{Index: 0, Kind: media.Video, Codec: "h264", Width: 1280, Height: 720, BitDepth: 8},
		media.Track{Index: 1, Kind: media.Audio, Codec: "aac", Channels: 2, Default: true})
	r := StartRequest{Work: m.Work, Caps: plantest.Browser, ClientIP: lan}
	s, err := f.svc.Start(ctx, f.Caller, f.Viewer, r)
	if err != nil || s.Version != version {
		t.Fatalf("automatic: %v %v", s.Version, err)
	}
	r.Version = m.Version
	if _, err := f.svc.Start(ctx, f.Caller, f.Viewer, r); !errors.Is(err, mediaplan.ErrNotPlayable) {
		t.Fatalf("explicit: %v", err)
	}
}

func TestSeriesPickRequiresExplicitIntent(t *testing.T) {
	audio, sub := id.New(), id.New()
	for _, tc := range []struct {
		save               []string
		wantAudio, wantSub bool
	}{
		{nil, false, false},
		{[]string{}, false, false},
		{[]string{"audio"}, true, false},
		{[]string{"subtitle"}, false, true},
		{[]string{"audio", "subtitle"}, true, true},
	} {
		got := seriesPick(tc.save, &audio, &sub)
		if (got.Audio == &audio) != tc.wantAudio || (got.Subtitle == &sub) != tc.wantSub {
			t.Errorf("save %v: got %+v", tc.save, got)
		}
	}
}

func TestPausedStreamCannotReplaceProgressFromAnotherPlayer(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f := newFixture(t, 0)
		m := f.Movie("Heat", "mp4", 1)
		beat := func(play id.ID, pos time.Duration, paused bool) {
			t.Helper()
			time.Sleep(time.Second)
			h := Heartbeat{Position: pos, State: StatePlaying}
			if paused {
				h.State = StatePaused
			}
			if err := f.svc.Heartbeat(ctx, f.Caller, play, h); err != nil && !isProgressConflict(err) {
				t.Fatal(err)
			}
		}
		want := func(pos time.Duration) {
			t.Helper()
			if got, _, err := f.State.Resume(ctx, f.Caller.User, m.Work, m.Version); err != nil || got != pos {
				t.Fatalf("resume %v, %v; want %v", got, err, pos)
			}
		}
		tablet := f.mustStart(m.Work)
		beat(tablet.ID, 10*time.Minute, true)
		f.svc.mu.Lock()
		f.svc.plays[tablet.ID].seen = time.Now().Add(-playTimeout - time.Second)
		f.svc.mu.Unlock()
		f.svc.endExpired(ctx)
		phone := f.mustStart(m.Work)
		beat(phone.ID, 45*time.Minute, false)
		beat(phone.ID, 44*time.Minute, true)
		want(44 * time.Minute)
		beat(tablet.ID, 11*time.Minute, false)
		want(44 * time.Minute)
		beat(tablet.ID, 12*time.Minute, false)
		pos := 13 * time.Minute
		if err := f.svc.Stop(ctx, f.Caller, f.Viewer, tablet.ID, StopRequest{Position: &pos}); err != nil {
			t.Fatal(err)
		}
		want(44 * time.Minute)
	})
}

func TestStreamOpenedBeforeOfflineFinishSyncs(t *testing.T) {
	f := newFixture(t, 0)
	m := f.Movie("Heat", "mp4", 1)
	finishedAt := time.Now().Add(-time.Hour)
	stream := f.mustStart(m.Work)
	_, err := f.State.ReportOffline(ctx, f.Viewer, m.Work, userstate.Offline{Version: m.Version, Position: 120 * time.Minute, At: finishedAt})
	if err != nil {
		t.Fatal(err)
	}
	if err := f.svc.Heartbeat(ctx, f.Caller, stream.ID, Heartbeat{Position: 30 * time.Minute}); err != nil && !isProgressConflict(err) {
		t.Fatal(err)
	}
	if pos, _, err := f.State.Resume(ctx, f.Caller.User, m.Work, m.Version); err != nil || pos != 0 {
		t.Fatalf("stale stream reopened finished movie at %v, %v", pos, err)
	}
}

func TestFallbackDoesNotRollBackNewerProgress(t *testing.T) {
	f := newFixture(t, 0)
	m := f.Movie("Heat", "mp4", 1)
	beat := func(s Started, minutes int) {
		time.Sleep(5 * time.Millisecond)
		if err := f.svc.Heartbeat(ctx, f.Caller, s.ID, Heartbeat{Position: time.Duration(minutes) * time.Minute, State: StatePlaying}); err != nil && !isProgressConflict(err) {
			t.Fatal(err)
		}
	}
	tablet := f.mustStart(m.Work)
	beat(tablet, 10)
	phone := f.mustStart(m.Work)
	beat(phone, 44)
	beat(tablet, 11)
	if pos, _, err := f.State.Resume(ctx, f.Caller.User, m.Work, m.Version); err != nil || pos != 44*time.Minute {
		t.Fatalf("before fallback: %v %v", pos, err)
	}
	next, err := f.svc.Fallback(ctx, f.Caller, f.Viewer, tablet.ID, FailReport{Position: 11 * time.Minute, Code: "mediaDecodeError"})
	if err != nil {
		t.Fatal(err)
	}
	beat(next, 12)
	if pos, _, err := f.State.Resume(ctx, f.Caller.User, m.Work, m.Version); err != nil || pos != 44*time.Minute {
		t.Fatalf("after fallback: %v %v, want 44m", pos, err)
	}
}

func TestUnchangedPauseDoesNotUndoRewind(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f := newFixture(t, 0)
		m := f.Movie("Heat", "mp4", 1)
		pause := func(s Started, minutes int) {
			time.Sleep(time.Second)
			if err := f.svc.Heartbeat(ctx, f.Caller, s.ID, Heartbeat{Position: time.Duration(minutes) * time.Minute, State: StatePaused}); err != nil && !isProgressConflict(err) {
				t.Fatal(err)
			}
		}
		tablet := f.mustStart(m.Work)
		pause(tablet, 44)
		phone := f.mustStart(m.Work)
		pause(phone, 10)
		if pos, _, err := f.State.Resume(ctx, f.Caller.User, m.Work, m.Version); err != nil || pos != 10*time.Minute {
			t.Fatalf("before: %v %v", pos, err)
		}
		pause(tablet, 44)
		if pos, _, err := f.State.Resume(ctx, f.Caller.User, m.Work, m.Version); err != nil || pos != 10*time.Minute {
			t.Fatalf("after unchanged pause: %v %v, want 10m", pos, err)
		}
	})
}

func isProgressConflict(err error) bool {
	_, ok := errors.AsType[*userstate.Conflict](err)
	return ok
}

func TestProgressChoiceIsCheckedAgain(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f := newFixture(t, 0)
		m := f.Movie("Heat", "mp4", 1)
		a, b := f.mustStart(m.Work), f.mustStart(m.Work)
		beat := func(play Started, pos int, rev *int64) error {
			time.Sleep(time.Second)
			return f.svc.Heartbeat(ctx, f.Caller, play.ID, Heartbeat{Position: time.Duration(pos) * time.Minute, ResolveRevision: rev})
		}
		if err := beat(a, 44, nil); err != nil {
			t.Fatal(err)
		}
		conflict, ok := errors.AsType[*userstate.Conflict](beat(b, 10, nil))
		if !ok || conflict.PositionMs != (44*time.Minute).Milliseconds() {
			t.Fatal(conflict)
		}
		if err := beat(a, 45, nil); err != nil {
			t.Fatal(err)
		}
		newer, ok := errors.AsType[*userstate.Conflict](beat(b, 10, &conflict.Revision))
		if !ok || newer.Revision == conflict.Revision {
			t.Fatal(newer)
		}
		if err := beat(b, 10, &newer.Revision); err != nil {
			t.Fatal(err)
		}
		if err := beat(b, 11, nil); err != nil {
			t.Fatal(err)
		}
		if pos, _, err := f.State.Resume(ctx, f.Caller.User, m.Work, m.Version); err != nil || pos != 11*time.Minute {
			t.Fatalf("got %v %v", pos, err)
		}
	})
}
