package playback

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/netip"
	"slices"
	"sync"
	"time"

	"github.com/mmcdole/kivo/internal/activity"
	"github.com/mmcdole/kivo/internal/auth"
	"github.com/mmcdole/kivo/internal/catalog"
	"github.com/mmcdole/kivo/internal/delivery"
	"github.com/mmcdole/kivo/internal/id"
	"github.com/mmcdole/kivo/internal/markers"
	"github.com/mmcdole/kivo/internal/media"
	"github.com/mmcdole/kivo/internal/mediaplan"
	"github.com/mmcdole/kivo/internal/store"
	"github.com/mmcdole/kivo/internal/transcode"
	"github.com/mmcdole/kivo/internal/users"
)

// StartRequest is a request to play a work.
type StartRequest struct {
	Work           id.ID
	Version        id.ID          // zero means the chosen track's version, else the work's default version
	Position       *time.Duration // nil means the resume position
	AudioTrack     *id.ID         // nil means choose by preference
	SubtitleTrack  *id.ID         // nil means choose by preference; the zero ID means off
	RememberTracks []string       // nil remembers all supplied choices, empty preserves preferences
	Caps           delivery.Capabilities
	Settings       delivery.Settings
	Quality        Quality     // the client's quality setting
	RemoteQuality  *Quality    // the client's separate setting for remote viewing, if it has one
	DialogueBoost  bool        // whether the client requested dialogue boost
	Device         auth.Device // the app and device that asked, as its request identified them
	ClientIP       netip.Addr
}

// Quality is the quality a client asks for.
type Quality struct {
	Mode       QualityMode
	MaxBitrate int // in bits per second, for QualityLimit; zero for the other modes
	// Bandwidth is the client's measured download rate, for QualityAuto.
	// The play stays below about 80% of it. Zero means unknown, and it's
	// always zero for the other modes.
	Bandwidth int
}

// QualityMode is how a client picks its quality.
type QualityMode string

// The quality modes. The zero QualityMode means QualityAuto.
const (
	QualityAuto     QualityMode = "auto"     // capped by the limits and the measured bandwidth
	QualityOriginal QualityMode = "original" // no cap from the client itself
	QualityLimit    QualityMode = "limit"    // capped at MaxBitrate
)

// qualityFor is the quality a play applies. It's the client's remote
// quality when the play is remote and the client has one, and otherwise
// the client's quality.
func (r StartRequest) qualityFor(local bool) Quality {
	if !local && r.RemoteQuality != nil {
		return *r.RemoteQuality
	}
	return r.Quality
}

// Started describes a started play for the client.
type Started struct {
	ID, Work, Version id.ID
	Start, Duration   time.Duration
	Local             bool
	Quality           Quality        // the client's quality the play applies (StartRequest.Quality or RemoteQuality)
	MaxBitrate        int            // the lowest cap that applies, including the client's own; zero means none
	Cap               delivery.Limit // the cap the server sets regardless of the quality the client picks
	Bitrate           int            // the stream's bitrate, as "Now playing" shows it
	Decision          delivery.Decision
	Parts             []time.Duration // the durations of the version's parts, in order
	Chapters          []catalog.Chapter
	Markers           []markers.Marker
	ExternalSubtitles []mediaplan.ExternalSubtitle // the subtitle tracks the decision delivers as files
	Previews          bool                         // whether the version's scrub previews are made
}

// Start begins a play for the viewer, after checking that the viewer can
// see the work and that the user's limits allow it.
func (s *Service) Start(ctx context.Context, p auth.Caller, v users.Viewer, r StartRequest) (Started, error) {
	return s.start(ctx, p, v, r, nil)
}

// start begins a play. For a fallback, failed is the play whose playback
// failed and which the new play replaces. For a plain start, failed is
// nil.
func (s *Service) start(ctx context.Context, p auth.Caller, v users.Viewer, r StartRequest, failed *play) (Started, error) {
	if ok, err := s.deps.Planner.Visible(ctx, v, r.Work); err != nil {
		return Started{}, err
	} else if !ok {
		return Started{}, fmt.Errorf("%w: work %s", mediaplan.ErrNotFound, r.Work)
	}
	user, err := s.deps.Users.User(ctx, p.User)
	if err != nil {
		return Started{}, err
	}
	if err := s.reserveStream(p.User, user.Limits.StreamLimit); err != nil {
		return Started{}, err
	}
	held := reservation{user: p.User}
	published := false
	defer func() {
		if !published {
			s.mu.Lock()
			s.releaseLocked(held)
			s.mu.Unlock()
		}
	}()

	local := s.deps.Settings.Get().IsLocal(r.ClientIP)
	pl := &play{
		id: id.New(), user: p.User, username: user.Username, caller: p, request: r,
		client: p.Name, local: local, cap: capFor(user, s.deps.Settings.Get().RemoteQualityCap, local), started: time.Now(),
		state: StatePlaying,
	}
	prefs := s.deps.Planner.Preferences(ctx, user, r.Work)
	c, err := s.deps.Planner.Plan(ctx, mediaplan.Request{
		User: p.User, Prefs: prefs, CPU: failed != nil && failed.fallbackOnCPU(),
		Selection: mediaplan.Selection{Work: r.Work, Version: r.Version, AudioTrack: r.AudioTrack, SubtitleTrack: r.SubtitleTrack},
		Input: delivery.Input{Caps: r.Caps, Settings: r.Settings, Limit: limitFor(r, pl.cap, local),
			Fallback: failed != nil, DialogueBoost: r.DialogueBoost},
	})
	if err != nil {
		if refused, ok := errors.AsType[*mediaplan.RefusedError](err); ok {
			slog.InfoContext(ctx, "playback: refused", "work", r.Work, "client", p.Name, "local", local, "reason", refused.Reason)
		}
		return Started{}, err
	}
	pl.Plan, pl.subtitle, pl.audio = c, c.SelectedSubtitle(), c.SelectedAudio()
	if r.Position != nil {
		pl.start = *r.Position
	} else if pl.start, err = s.deps.Userstate.Resume(ctx, p.User, r.Work, c.Version.ID); err != nil {
		return Started{}, err
	}
	pl.position = pl.start
	if pl.transcodesVideo() {
		if err := s.reserveTranscode(); err != nil {
			pl.logStart("playback: refused", "reason", delivery.RefuseTranscodeLimit)
			return Started{}, err
		}
		held.transcode = true
	}
	if err := s.open(ctx, pl); err != nil {
		if refused, ok := errors.AsType[*mediaplan.RefusedError](err); ok {
			pl.logStart("playback: refused", "reason", refused.Reason)
		}
		return Started{}, err
	}
	s.mu.Lock()
	pl.seen = time.Now()
	s.plays[pl.id] = pl
	s.releaseLocked(held) // the published play now counts itself
	s.mu.Unlock()
	published = true
	s.notify()
	if failed != nil {
		pl.logStart("playback: play started", "reason", delivery.ReasonFallback)
	} else {
		pl.logStart("playback: play started", "reason", "start")
		// A fallback reuses the failed play's tracks, so only a new play can change preferences.
		var pick mediaplan.TrackPick
		if r.RememberTracks == nil || slices.Contains(r.RememberTracks, "audio") {
			pick.Audio = r.AudioTrack
		}
		if r.RememberTracks == nil || slices.Contains(r.RememberTracks, "subtitle") {
			pick.Subtitle = r.SubtitleTrack
		}
		s.deps.Planner.RememberTracks(ctx, pl.Plan, prefs, pick)
		s.recordStart(ctx, pl)
	}
	// TODO: no webhook is sent for a play's start.
	return s.started(ctx, pl), nil
}

// recordStart records a play's start in activity. If recording fails, the
// play still goes on.
func (s *Service) recordStart(ctx context.Context, pl *play) {
	err := s.db.Write(ctx, func(ctx context.Context, tx *store.Tx) error {
		return s.deps.Activity.Played(ctx, tx, activity.PlayStarted, activity.PlayActivity{User: pl.user, Work: pl.Work, Client: pl.client, Local: pl.local})
	})
	if err != nil {
		slog.WarnContext(ctx, "playback: record a play's start", "work", pl.Work, "err", err)
	}
}

// play is an active play. It's complete before it's published to the
// service's map and doesn't change afterwards, except for the fields that
// heartbeats and media requests update. Those are read and written under
// s.mu.
type play struct {
	*mediaplan.Plan
	id, user id.ID
	caller   auth.Caller  // who started the play; its session or API key must stay alive
	request  StartRequest // the request that started the play, so a fallback can start it again
	client   string       // the name of the session or API key that started the play
	username string       // the user's name when the play started
	local    bool
	cap      delivery.Limit // the cap the server sets regardless of the quality the client picks
	start    time.Duration
	tc       *transcode.Stream
	started  time.Time
	parking  sync.WaitGroup // a dormant save must finish before close writes the final position

	// These fields are guarded by the service's mu.
	seen      time.Time
	dormant   bool      // direct-file play retained for resume without holding a stream slot
	state     PlayState // as the last heartbeat reported it
	seeks     []time.Duration
	position  time.Duration // as the last heartbeat or the stop reported it
	pendingAt time.Time     // last report still to flush as stopped, zero if none
	bandwidth int           // the client's measured download rate, as the last heartbeat reported it
	subtitle  id.ID         // the subtitle track showing, from the start or the last heartbeat; zero means off
	audio     id.ID         // the audio track playing, from the start or the last heartbeat; zero means none
}

// directFile reports whether the play serves a file directly without a
// transcode, so it can stay dormant past playTimeout.
func (pl *play) directFile() bool {
	return pl.Decision.Delivery == delivery.File && pl.tc == nil
}

// transcodesVideo reports whether the play counts against the server's
// video transcode limit.
func (pl *play) transcodesVideo() bool {
	v, ok := pl.Decision.Selected(media.Video)
	return ok && v.Transcoded()
}

// fallbackOnCPU reports whether a fallback from the play encodes its video
// on the CPU. It does when the play encoded its video on an accelerator,
// or had already moved it off one.
func (pl *play) fallbackOnCPU() bool {
	return pl.CPU || pl.Accelerator() != ""
}

// transcodesAll reports whether the play already encodes all its video
// and audio on the CPU, so a fallback has nothing else to try.
func (pl *play) transcodesAll() bool {
	for _, t := range pl.Decision.Tracks {
		if t.Selected && (t.Type == media.Video || t.Type == media.Audio) && (!t.Transcoded() || t.Accelerator != "") {
			return false
		}
	}
	return true
}

// open starts the play's transcode, if its decision needs one, before
// the play is published.
func (s *Service) open(ctx context.Context, pl *play) error {
	if pl.Decision.Delivery == delivery.File {
		return nil
	}
	tc, err := s.deps.Planner.OpenStream(ctx, pl.Plan, pl.start)
	// A stream opened only for boost may fail, for example on a full
	// transcode volume. The original file needs no streaming resources.
	if err != nil && ctx.Err() == nil && pl.Decision.DialogueBoost != nil && pl.Decision.DialogueBoost.Enabled {
		plain := pl.Input
		plain.DialogueBoost = false
		if d := delivery.Decide(plain); d.Delivery == delivery.File {
			d.DialogueBoost = nil
			pl.Input, pl.Decision = plain, d
			return nil
		}
	}
	switch {
	case errors.Is(err, transcode.ErrStorageFull):
		return &mediaplan.RefusedError{Err: ErrTranscodeBusy, Reason: delivery.RefuseStorageFull}
	case errors.Is(err, transcode.ErrUnsupported):
		return &mediaplan.RefusedError{Err: mediaplan.ErrNotPlayable, Reason: delivery.RefuseKeyframeIndex}
	case errors.Is(err, transcode.ErrJobFailed), errors.Is(err, media.ErrSourceUnreadable), errors.Is(err, media.ErrSourceCorrupt):
		return &mediaplan.RefusedError{Err: mediaplan.ErrNotPlayable, Reason: delivery.RefuseTranscodeFailed}
	case err != nil:
		return err
	}
	pl.tc = tc
	return nil
}

// started describes a play that started, for its client.
func (s *Service) started(ctx context.Context, pl *play) Started {
	out := Started{
		ID: pl.id, Work: pl.Work, Version: pl.Version.ID, Start: pl.start, Local: pl.local,
		Quality: pl.request.qualityFor(pl.local), MaxBitrate: pl.Input.Limit.MaxBitrate, Cap: pl.cap,
		Bitrate: pl.bitrate(), Decision: pl.Decision, ExternalSubtitles: s.deps.Planner.ExternalSubtitles(ctx, pl.Plan),
	}
	if len(pl.Files) == 1 {
		_, _, out.Previews = s.deps.Previews.Previews(ctx, pl.Files[0].ID)
	}
	out.Duration = mediaplan.Duration(pl.Files)
	for _, f := range pl.Files {
		out.Parts = append(out.Parts, f.Probe.Duration)
	}
	out.Chapters, out.Markers = s.deps.Markers.Markers(ctx, pl.Work, pl.Files)
	return out
}

// Play is an active play, for "Now playing", the player's diagnostics and
// the stream limit.
type Play struct {
	ID, Work, User, Version id.ID
	Username                string     // the user's name when the play started
	Client                  string     // the name of the session or API key that started the play
	Address                 netip.Addr // the client's address, resolved through trusted proxies
	Local                   bool
	Device                  auth.Device // the app and device that started it
	Started                 time.Time
	State                   PlayState // what the player is doing, as its last heartbeat said
	Decision                delivery.Decision
	// Tracks and Subtitles are the selected source tracks. Tracks are the
	// first part's embedded tracks, and Subtitles holds a subtitle file.
	Tracks    []catalog.Track
	Subtitles []catalog.SubtitleFile
	Transcode transcode.JobInfo // the transcode job, for HLS plays
	Seeks     []time.Duration   // the client's time to the first frame after each recent seek
	Position  time.Duration     // as the last heartbeat reported it
	Duration  time.Duration     // the length of the whole version, all parts included
	Bitrate   int               // the stream's bitrate: a video transcode's target, or else the source's
	Bandwidth int               // the client's measured download rate; zero when the client reports none
}

// Plays lists the active plays, for "Now playing".
func (s *Service) Plays() []Play {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]Play, 0)
	for _, pl := range s.plays {
		if !pl.dormant {
			out = append(out, pl.infoLocked())
		}
	}
	slices.SortFunc(out, func(a, b Play) int { return a.Started.Compare(b.Started) })
	return out
}

// infoLocked describes the play.
func (pl *play) infoLocked() Play {
	out := Play{
		ID: pl.id, Work: pl.Work, User: pl.user, Username: pl.username, Version: pl.Version.ID, Client: pl.client,
		Address: pl.request.ClientIP, Local: pl.local, Device: pl.request.Device, Started: pl.started, State: pl.state, Decision: pl.Decision,
		Seeks: slices.Clone(pl.seeks), Position: pl.position, Duration: mediaplan.Duration(pl.Files), Bitrate: pl.bitrate(), Bandwidth: pl.bandwidth,
	}
	if len(pl.Files) > 0 {
		for _, d := range pl.Decision.Tracks {
			if !d.Selected || d.Track.IsZero() {
				continue
			}
			if i := slices.IndexFunc(pl.Files[0].Tracks, func(t catalog.Track) bool { return t.ID == d.Track }); i >= 0 {
				out.Tracks = append(out.Tracks, pl.Files[0].Tracks[i])
			} else if i := slices.IndexFunc(pl.Files[0].SubtitleFiles, func(t catalog.SubtitleFile) bool { return t.ID == d.Track }); i >= 0 {
				out.Subtitles = append(out.Subtitles, pl.Files[0].SubtitleFiles[i])
			}
		}
	}
	if pl.tc != nil {
		out.Transcode = pl.tc.Job()
	}
	return out
}

// bitrate is the play's stream bitrate. For a video transcode it's the
// target plus delivered audio. Otherwise it's the source's bitrate.
func (pl *play) bitrate() int {
	v, ok := pl.Decision.Selected(media.Video)
	if !ok || !v.Transcoded() {
		return pl.Input.Source.Bitrate
	}
	return v.Video.Bitrate + pl.Decision.AudioBitrate

}

// logStart logs a play's decision. The play ID is a credential, so it's
// never logged. The work and client identify the play instead.
func (pl *play) logStart(msg string, extra ...any) {
	dev := pl.request.Device
	attrs := []any{"work", pl.Work, "version", pl.Version.ID, "client", pl.client, "local", pl.local,
		"app", dev.App, "app_version", dev.AppVersion, "platform", dev.Platform, "os_version", dev.OSVersion,
		"device_model", dev.Model,
		"delivery", pl.Decision.Delivery, "summary", pl.Decision.Summary(), "start", pl.start.Round(time.Second),
		"caps", pl.Input.Caps.Summary()}
	for _, t := range pl.Decision.Tracks {
		if !t.Selected || t.Track.IsZero() {
			continue
		}
		attrs = append(attrs, string(t.Type), string(t.Delivery)+transcodeSuffix(t)+reasonSuffix(t.Reason))
		if t.Type == media.Video && t.Transcoded() {
			attrs = append(attrs, "encoder", t.Encoder+reasonSuffix(t.SoftwareReason))
		}
	}
	if pl.Input.Limit.MaxBitrate > 0 {
		attrs = append(attrs, "max_bitrate", pl.Input.Limit.MaxBitrate)
	}
	slog.Info(msg, append(attrs, extra...)...)
}

// transcodeSuffix marks an encoded track in the log.
func transcodeSuffix(t delivery.TrackDecision) string {
	if t.Transcoded() {
		return " transcode"
	}
	return ""
}

func reasonSuffix(r delivery.Reason) string {
	if r == "" {
		return ""
	}
	return " (" + string(r) + ")"
}
