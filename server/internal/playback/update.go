package playback

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/mmcdole/kivo/internal/auth"
	"github.com/mmcdole/kivo/internal/events"
	"github.com/mmcdole/kivo/internal/id"
	"github.com/mmcdole/kivo/internal/mediaplan"
	"github.com/mmcdole/kivo/internal/users"
	"github.com/mmcdole/kivo/internal/userstate"
)

const (
	playTimeout    = 2 * time.Minute  // an active play with no heartbeat or request for this long expires or goes dormant
	dormantTimeout = 12 * time.Hour   // a dormant direct-file play with no request for this long ends for good
	stoppedKept    = 10 * time.Minute // how long an admin-stopped play returns ErrPlayStopped rather than ErrNoPlay; longer than playTimeout
	keptSeeks      = 20               // how many seek timings a play keeps for diagnostics
)

// PlayState is what a client's player is doing, as a heartbeat reports it.
type PlayState string

// The play states clients report. Clients may send others, which leave a
// play's state as it was. "Now playing" shows a play's state.
const (
	StatePlaying   PlayState = "playing"
	StatePaused    PlayState = "paused"
	StateBuffering PlayState = "buffering"
	StateEnded     PlayState = "ended"
)

// Heartbeat is a client's progress report.
type Heartbeat struct {
	ResolveRevision *int64
	Position        time.Duration
	State           PlayState
	// SeekToFirstFrame is how long the first frame took to show after a
	// seek. It feeds the diagnostics and the seek-time metrics.
	SeekToFirstFrame time.Duration
	Bandwidth        int // the client's measured download rate; zero when unknown
	// Subtitle is a subtitle track the client switched to without starting
	// a new play. A zero ID means subtitles off. It's nil when the client
	// shows the play's own subtitle.
	Subtitle *id.ID
	// Audio is an audio track the client switched to inside the file. It's
	// nil when the client plays the play's own.
	Audio         *id.ID
	SaveForSeries []string
}

// Heartbeat writes the play's position and keeps the play and its job
// alive. If the position fails to write, the heartbeat fails but the play
// keeps playing, and the next heartbeat writes it. Only explicit picks persist.
func (s *Service) Heartbeat(ctx context.Context, p auth.Caller, sid id.ID, h Heartbeat) error {
	pl, dormant, err := s.owned(p, sid)
	if err != nil {
		return err
	}
	if dormant {
		if err := s.wake(ctx, pl, true); err != nil {
			return err
		}
	}
	return s.heartbeat(ctx, pl, h)
}

// heartbeat updates a play the caller owns. It returns ErrNoPlay when the
// play ended after it was found.
func (s *Service) heartbeat(ctx context.Context, pl *play, h Heartbeat) error {
	s.mu.Lock()
	report, ok := s.reportLocked(pl, h.Position)
	if !ok {
		s.mu.Unlock()
		return ErrNoPlay // the play ended after owned returned it
	}
	// A periodic report can arrive before the explicit pick for the same track.
	var audio, subtitle *id.ID
	if h.Subtitle != nil && pl.OffersSubtitle(*h.Subtitle) {
		pl.subtitle, subtitle = *h.Subtitle, h.Subtitle
	}
	if h.Audio != nil && pl.OffersAudio(*h.Audio) {
		pl.audio, audio = *h.Audio, h.Audio
	}
	switch h.State {
	case StatePlaying, StatePaused, StateBuffering, StateEnded:
		pl.state = h.State
	}
	if h.Bandwidth > 0 {
		pl.bandwidth = h.Bandwidth
	}
	if h.SeekToFirstFrame > 0 {
		pl.seeks = append(pl.seeks, h.SeekToFirstFrame)
		if len(pl.seeks) > keptSeeks {
			pl.seeks = pl.seeks[1:]
		}
	}
	s.mu.Unlock()
	if h.SeekToFirstFrame > 0 {
		slog.DebugContext(ctx, "playback: seek", "work", pl.Work, "client", pl.client, "summary", pl.Decision.Summary(),
			"first_frame", h.SeekToFirstFrame.Round(time.Millisecond))
	}
	pick := seriesPick(h.SaveForSeries, audio, subtitle)
	if pick.Audio != nil || pick.Subtitle != nil {
		s.deps.Planner.RememberSwitch(ctx, pl.Plan, pl.user, pick)
	}
	s.notify()
	report.ResolveRevision = h.ResolveRevision
	return s.deps.Userstate.Report(ctx, report)
}

// reportLocked records a play's position and returns the report to write.
// It does nothing once the play has ended, because a report written after
// the end would overwrite the progress the end wrote. s.mu is held.
func (s *Service) reportLocked(pl *play, pos time.Duration) (userstate.Progress, bool) {
	if s.plays[pl.id] != pl || pl.dormant {
		return userstate.Progress{}, false
	}
	pl.position, pl.pendingAt = pos, time.Now()
	return pl.progress(false), true
}

// progress is the play's last report. Hold s.mu while the play is attached.
func (pl *play) progress(stopped bool) userstate.Progress {
	return userstate.Progress{
		Play: pl.id, User: pl.user, Version: pl.Version.ID, Position: pl.position, At: pl.pendingAt, Stopped: stopped,
		Client: pl.client, Local: pl.local, Work: pl.Work, BaseRevision: &pl.baseRevision,
	}
}

// owned returns a play the caller's user owns: active (dormant=false, with
// last-seen refreshed) or dormant / past playTimeout for a direct-file
// play (dormant=true). A play that an admin stopped a short while ago
// returns a *StoppedError.
func (s *Service) owned(p auth.Caller, sid id.ID) (pl *play, dormant bool, err error) {
	now := time.Now()
	s.mu.Lock()
	defer s.mu.Unlock()
	if pl, wake := s.lookupLocked(sid, now); pl != nil {
		if pl.user != p.User {
			return nil, false, fmt.Errorf("%w: %s", ErrNoPlay, sid)
		}
		if !wake {
			pl.seen = now
		}
		return pl, wake, nil
	}
	if st, ok := s.stopped[sid]; ok && st.user == p.User {
		return nil, false, &StoppedError{Message: st.message}
	}
	return nil, false, fmt.Errorf("%w: %s", ErrNoPlay, sid)
}

// lookupLocked reports whether a play needs a stream-limit check.
// A direct-file play may already be idle before the next expiry sweep.
func (s *Service) lookupLocked(sid id.ID, now time.Time) (pl *play, wake bool) {
	pl = s.plays[sid]
	if pl == nil || pl.expiredLocked(now) {
		return nil, false
	}
	return pl, pl.dormant || now.Sub(pl.seen) > playTimeout
}

// wake reactivates a dormant or idle direct-file play after
// checking the user's stream limit. When reportStopped is true, an admin
// stop that raced the lookup surfaces as *StoppedError; otherwise it
// returns ErrNoPlay.
func (s *Service) wake(ctx context.Context, pl *play, reportStopped bool) error {
	user, err := s.deps.Users.User(ctx, pl.user)
	if err != nil {
		if reportStopped {
			return err
		}
		return ErrNoPlay
	}
	activated, err := s.activate(pl, user.Limits.StreamLimit, reportStopped, time.Now())
	if err != nil {
		return err
	}
	if activated {
		s.notify()
	}
	return nil
}

func (s *Service) activate(pl *play, limit int, reportStopped bool, now time.Time) (activated bool, err error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	current, wake := s.lookupLocked(pl.id, now)
	if current != pl {
		if st, ok := s.stopped[pl.id]; reportStopped && ok && st.user == pl.user {
			return false, &StoppedError{Message: st.message}
		}
		return false, ErrNoPlay
	}
	if wake {
		if err := s.checkStreamLimitLocked(pl.user, limit, pl); err != nil {
			return false, err
		}
	}
	pl.seen = now
	activated = pl.dormant
	pl.dormant = false
	return activated, nil
}

// StopRequest is how a play is stopped.
type StopRequest struct {
	// Position is where the owner stopped the play. Nil keeps the position
	// from the last heartbeat.
	Position *time.Duration
	// Message is an admin's message to the viewer of someone else's play.
	Message string
	// Failure, from the play's owner, says playback failed with nothing
	// left to try, as when its fallback failed too. The failure is logged
	// as a fallback's is, and the play ends as failed, so its player isn't
	// sent playEnded. Position is the failure's position.
	Failure *FailReport
}

// Stop ends one of the caller's plays. An admin, identified by the viewer,
// may also stop someone else's play. That play ends at the position its
// owner left it, and its player shows the request's message. A stop with
// a failure ends the play as failed. Only the owner reports a failure, so
// an admin's stop of someone else's play with one is ErrNoPlay.
func (s *Service) Stop(ctx context.Context, p auth.Caller, v users.Viewer, sid id.ID, r StopRequest) error {
	pl, _, err := s.owned(p, sid)
	if errors.Is(err, ErrNoPlay) && v.Admin() && r.Failure == nil {
		return s.endAny(ctx, sid, r.Message)
	}
	if err != nil {
		return err
	}
	if !s.take(pl, r.Position) {
		return nil // another stop, fallback or expiry won
	}
	if r.Failure != nil {
		s.reportFailure(ctx, pl, *r.Failure, false)
		return s.close(ctx, pl, endFailed, "")
	}
	return s.close(ctx, pl, endStopped, "")
}

// endAny removes the play and records the admin's message in one step,
// so the next heartbeat sees why the play ended.
func (s *Service) endAny(ctx context.Context, sid id.ID, message string) error {
	s.mu.Lock()
	now := time.Now()
	pl := s.plays[sid]
	if pl == nil || (pl.dormant && pl.expiredLocked(now)) {
		s.mu.Unlock()
		return fmt.Errorf("%w: %s", ErrNoPlay, sid)
	}
	delete(s.plays, sid)
	s.stopped[sid] = stoppedPlay{user: pl.user, message: message, at: now}
	s.mu.Unlock()
	return s.close(ctx, pl, endStoppedByAdmin, message)
}

// endReason is why a play ended.
type endReason string

// The end reasons. A play's own player already knows about a shutdown or
// a failure, so no Ended event is sent for those.
const (
	endStopped        endReason = "stopped"
	endStoppedByAdmin endReason = "stopped by an admin"
	endExpired        endReason = "expired"
	endShutdown       endReason = "shutdown"
	endFailed         endReason = "playback failed" // a fallback play replaces the failed one
)

// take claims a play for stop or fallback. A heartbeat cannot replace a
// final position between the update and removal.
func (s *Service) take(pl *play, position *time.Duration) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.plays[pl.id] != pl {
		return false
	}
	if position != nil {
		pl.position, pl.pendingAt = *position, time.Now()
	}
	delete(s.plays, pl.id)
	return true
}

// close finishes a play already removed from the registry. It closes the
// transcode and writes the last position, if the play reported one.
func (s *Service) close(ctx context.Context, pl *play, reason endReason, message string) error {
	slog.InfoContext(ctx, "playback: play ended", "work", pl.Work, "client", pl.client, "reason", reason,
		"open", time.Since(pl.started).Round(time.Second))
	if pl.tc != nil {
		pl.tc.Close()
	}
	// TODO: no webhook is sent for a play's end.
	// The play is detached. Only a park already saving it can still
	// update pendingAt. Retry its position if that save fails.
	pl.parking.Wait()
	var err error
	if !pl.pendingAt.IsZero() {
		err = s.deps.Userstate.Report(ctx, pl.progress(true))
	}
	if reason != endShutdown && reason != endFailed {
		s.deps.Events.Publish(events.Event{Kind: events.PlayEnded, Scope: events.Scope{User: pl.user}, Data: Ended{Play: pl.id, Message: message}})
	}
	s.notify()
	return err
}

// park finishes moving an idle direct-file play into dormant: it flushes
// any unreported progress and updates "Now playing", without publishing
// playEnded so paused players stay open.
func (s *Service) park(ctx context.Context, pl *play) error {
	slog.InfoContext(ctx, "playback: play dormant", "work", pl.Work, "client", pl.client,
		"open", time.Since(pl.started).Round(time.Second))
	defer s.notify()
	s.mu.Lock()
	// The play may have woken or stopped since the expiry sweep.
	if s.plays[pl.id] != pl || !pl.dormant || pl.pendingAt.IsZero() {
		s.mu.Unlock()
		return nil
	}
	report := pl.progress(true)
	pl.parking.Add(1) // under mu so close cannot detach the play first
	s.mu.Unlock()

	err := s.deps.Userstate.Report(ctx, report)
	s.mu.Lock()
	if err == nil && pl.pendingAt.Equal(report.At) && pl.position == report.Position {
		pl.pendingAt = time.Time{}
	}
	s.mu.Unlock()
	pl.parking.Done()
	return err
}

// FailReport is what a client says failed.
type FailReport struct {
	Position time.Duration
	Code     string // mediaDecodeError, mediaSourceError, networkError or unsupported
	Detail   string // the player's own error text
}

// Fallback replaces one of the caller's plays whose playback failed,
// either in the client or in the server's transcode. The failed play ends.
// A new play starts at the client's position with the same version and
// tracks, and transcodes every track (delivery.Input.Fallback). A video transcode
// that ran on an accelerator runs on the CPU in the new play. A play that
// already transcoded every track on the CPU has nothing else to try, so it
// ends and Fallback returns ErrNoFallback.
func (s *Service) Fallback(ctx context.Context, p auth.Caller, v users.Viewer, sid id.ID, f FailReport) (Started, error) {
	pl, _, err := s.owned(p, sid)
	if err != nil {
		return Started{}, err
	}
	if !s.take(pl, nil) {
		return Started{}, fmt.Errorf("%w: %s", ErrNoPlay, sid)
	}
	retry := s.reportFailure(ctx, pl, f, true)
	if err := s.close(ctx, pl, endFailed, ""); err != nil {
		return Started{}, err
	}
	if retry == nil {
		return Started{}, ErrNoFallback
	}
	return s.start(ctx, p, v, pl.fallbackRequest(f.Position), retry)
}

func (s *Service) reportFailure(ctx context.Context, pl *play, f FailReport, wantsRetry bool) *mediaplan.Retry {
	var failure error
	if pl.tc != nil {
		failure = pl.tc.Job().Err
	}
	// A lost connection says nothing about codec support. A failed job
	// still needs recovery even if the player only saw a broken connection.
	var retry *mediaplan.Retry
	if f.Code != "networkError" || failure != nil {
		retry = s.deps.Planner.RecordFailure(pl.Plan, failure)
	}
	msg := "playback: playback failed"
	if !wantsRetry || retry == nil {
		msg = "playback: playback failed, nothing left to try"
	}
	slog.WarnContext(ctx, msg, "work", pl.Work, "client", pl.client, "summary", pl.Decision.Summary(),
		"position", f.Position.Round(time.Second), "code", f.Code, "detail", f.Detail, "job_err", failure)
	return retry
}

// fallbackRequest is the request that starts the play again at pos, with the same
// version and the tracks showing now. The play has been detached and closed.
func (pl *play) fallbackRequest(pos time.Duration) StartRequest {
	r := pl.request
	r.ContinuationOf = pl.id
	r.Version, r.Position = pl.Version.ID, &pos
	if !pl.audio.IsZero() {
		audio := pl.audio
		r.AudioTrack = &audio
	}
	sub := pl.subtitle // zero means subtitles off
	r.SubtitleTrack = &sub
	return r
}

// endExpired retires expired plays and parks idle direct-file plays once.
func (s *Service) endExpired(ctx context.Context) {
	now := time.Now()
	var parked, expired []*play
	s.mu.Lock()
	for sid, pl := range s.plays {
		switch {
		case pl.expiredLocked(now):
			delete(s.plays, sid)
			expired = append(expired, pl)
		case !pl.dormant && now.Sub(pl.seen) > playTimeout:
			pl.dormant = true
			parked = append(parked, pl)
		}
	}
	for sid, st := range s.stopped {
		if now.Sub(st.at) > stoppedKept {
			delete(s.stopped, sid)
		}
	}
	s.mu.Unlock()
	for _, pl := range parked {
		if err := s.park(ctx, pl); err != nil {
			slog.ErrorContext(ctx, "playback: park play", "err", err)
		}
	}
	s.closeAll(ctx, expired, endExpired)
}

// stoppedPlay is a play an admin stopped.
type stoppedPlay struct {
	user    id.ID
	message string
	at      time.Time
}

// endAll ends every active and dormant play, as the server shuts down.
func (s *Service) endAll(ctx context.Context) {
	s.mu.Lock()
	done := make([]*play, 0, len(s.plays))
	for _, pl := range s.plays {
		done = append(done, pl)
	}
	clear(s.plays)
	s.mu.Unlock()
	s.closeAll(ctx, done, endShutdown)
}

func (s *Service) closeAll(ctx context.Context, plays []*play, reason endReason) {
	for _, pl := range plays {
		if err := s.close(ctx, pl, reason, ""); err != nil {
			slog.ErrorContext(ctx, "playback: end play", "err", err)
		}
	}
}

// Direct-file URLs remain usable while dormant. HLS jobs expire as soon
// as they go idle.
func (pl *play) expiredLocked(now time.Time) bool {
	timeout := playTimeout
	if pl.directFile() {
		timeout = dormantTimeout
	}
	return now.Sub(pl.seen) > timeout
}
