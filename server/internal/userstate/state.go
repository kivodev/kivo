package userstate

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/mmcdole/kivo/internal/catalog"
	"github.com/mmcdole/kivo/internal/id"
	"github.com/mmcdole/kivo/internal/store"
	"github.com/mmcdole/kivo/internal/users"
	"github.com/mmcdole/kivo/internal/userstate/dbq"
)

// Offline is a position a user reached in a download while the server
// couldn't be reached. ReportOffline writes it to each of the version's works
// whose state is older than At unless another device is further ahead.
// It is written the same way as a play's progress. It finishes a
// work at the played threshold, which for a book means 5 minutes or less
// left. It is also recorded as a play in the watch history.
type Offline struct {
	BasePosition *time.Duration // resume point before playback, absent on earlier clients
	Version      id.ID          // the version played, which must belong to the work
	Position     time.Duration  // on the version's timeline
	At           time.Time      // when the client reached the position
}

// SetPlayed marks a work or all episodes under a series or season by hand.
// Both marks clear the resume position.
func (s *Service) SetPlayed(ctx context.Context, v users.Viewer, work id.ID, played bool) error {
	if err := s.deps.Catalog.Visible(ctx, v, work); err != nil {
		return err
	}
	user := v.User()
	return s.db.Write(ctx, func(ctx context.Context, tx *store.Tx) error {
		q := dbq.New(tx)
		works, err := q.Episodes(ctx, work)
		if err != nil {
			return err
		}
		at := time.Now().UnixMilli()
		for _, w := range works {
			if err := q.SetPlayed(ctx, dbq.SetPlayedParams{UserID: user, WorkID: w, Played: played, At: at}); err != nil {
				return err
			}
		}
		s.changed(tx, user, distinct(append([]id.ID{work}, works...))...)
		return nil
	})
}

// ReportOffline accepts a download's position only for works covered by its version.
func (s *Service) ReportOffline(ctx context.Context, v users.Viewer, work id.ID, o Offline) error {
	if err := s.deps.Catalog.Visible(ctx, v, work); err != nil {
		return err
	}
	user := v.User()
	return s.db.Write(ctx, func(ctx context.Context, tx *store.Tx) error {
		works, err := s.saveOffline(ctx, tx, user, work, o)
		if err != nil {
			return err
		}
		s.changed(tx, user, works...)
		return nil
	})
}

// RemoveFromContinue takes a work the Viewer can see out of the Viewer's
// user's Continue Watching or Continue Listening, keeping its position and
// played state. An episode or season takes its whole series out. The work
// comes back with the next play of it, or of any episode of the series.
func (s *Service) RemoveFromContinue(ctx context.Context, v users.Viewer, work id.ID) error {
	if err := s.deps.Catalog.Visible(ctx, v, work); err != nil {
		return err
	}
	w, err := s.deps.Catalog.Work(ctx, work)
	if err != nil {
		return err
	}
	target := work
	if w.Kind == catalog.KindEpisode || w.Kind == catalog.KindSeason {
		target = w.Root
	}
	user := v.User()
	return s.db.Write(ctx, func(ctx context.Context, tx *store.Tx) error {
		err := dbq.New(tx).RemoveFromContinue(ctx, dbq.RemoveFromContinueParams{UserID: user, WorkID: target, At: time.Now().UnixMilli()})
		if err != nil {
			return err
		}
		s.changed(tx, user, distinct([]id.ID{work, target})...)
		return nil
	})
}

// distinct returns ids without repeats, keeping the first of each.
func distinct(ids []id.ID) []id.ID {
	seen := make(map[id.ID]bool, len(ids))
	return slices.DeleteFunc(ids, func(x id.ID) bool {
		if seen[x] {
			return true
		}
		seen[x] = true
		return false
	})
}

// saveOffline applies a downloaded version's position only to works
// without a newer server position.
func (s *Service) saveOffline(ctx context.Context, tx *store.Tx, user, work id.ID, o Offline) ([]id.ID, error) {
	p, err := s.position(ctx, tx, Progress{Play: id.New(), User: user, Version: o.Version, Position: o.Position, At: o.At})
	if err != nil {
		return nil, err
	}
	if !slices.Contains(p.works, work) {
		return nil, fmt.Errorf("%w: the version isn't the work's", catalog.ErrNotFound)
	}
	q := dbq.New(tx)
	for _, w := range p.works {
		st, err := getState(ctx, q, user, w)
		if err != nil {
			return nil, err
		}
		if st.UpdatedAt >= o.At.UnixMilli() {
			continue
		}
		// A stale copy can advance the resume point. Only a listener who
		// started from that point or later can move it back.
		if o.BasePosition != nil && st.Resumable && st.PositionMs > max(o.BasePosition.Milliseconds(), p.Position.Milliseconds()) {
			continue
		}
		if err := p.write(ctx, q, w, false); err != nil {
			return nil, err
		}
	}
	return p.works, nil
}

// Resume returns where a user left off in a work, for a play of version,
// on the version's timeline. It returns zero to start from the beginning.
// That includes a position before the "Continue Watching" floor, which
// pages show as "Play" rather than "Resume". The position belongs to the
// work and applies to its versions of the same edition as the version it
// was saved on. A version of another edition starts from the beginning.
func (s *Service) Resume(ctx context.Context, user, work, version id.ID) (time.Duration, error) {
	st, err := s.q.GetState(ctx, dbq.GetStateParams{UserID: user, WorkID: work})
	if errors.Is(err, sql.ErrNoRows) {
		return 0, nil
	}
	if err != nil {
		return 0, err
	}
	if !st.Resumable {
		return 0, nil
	}
	same, err := s.sameEdition(ctx, st.VersionID, version)
	if err != nil || !same {
		return 0, err
	}
	return time.Duration(st.PositionMs) * time.Millisecond, nil
}

// sameEdition reports whether version is of the edition that saved, the
// version a position was saved on, is. A position saved on no known
// version, or on one that is gone, applies to every version.
func (s *Service) sameEdition(ctx context.Context, saved, version id.ID) (bool, error) {
	if saved.IsZero() || saved == version {
		return true, nil
	}
	a, err := s.deps.Catalog.Version(ctx, saved)
	if errors.Is(err, catalog.ErrNotFound) {
		return true, nil
	}
	if err != nil {
		return false, err
	}
	b, err := s.deps.Catalog.Version(ctx, version)
	if err != nil {
		return false, err
	}
	return a.Edition == b.Edition, nil
}

// LastVersion returns the version a user last played of a work, or zero if
// none, and whether it has a resume position. The version may be gone.
func (s *Service) LastVersion(ctx context.Context, user, work id.ID) (id.ID, bool, error) {
	st, err := s.q.GetState(ctx, dbq.GetStateParams{UserID: user, WorkID: work})
	if errors.Is(err, sql.ErrNoRows) {
		return id.ID{}, false, nil
	}
	return st.VersionID, st.Resumable, err
}

// TrackChoice is the audio and subtitle tracks a user last chose for a
// series, by language and kind. An empty AudioLanguage or SubtitleKind is
// no choice of that part, which leaves it to the user's preferences.
type TrackChoice struct {
	AudioLanguage, SubtitleLanguage string
	SubtitleKind                    string // off, forced, full or sdh
}

// SeriesChoice returns the series whose choice applies to a user's play of
// a work, and the user's last choice for it, if any. The series is zero
// unless the user remembers track choices and the work is an episode of a
// series, and on any error.
func (s *Service) SeriesChoice(ctx context.Context, u users.User, work id.ID) (series id.ID, c TrackChoice, ok bool, err error) {
	if !u.Playback.RememberTracks {
		return id.ID{}, TrackChoice{}, false, nil
	}
	w, err := s.deps.Catalog.Work(ctx, work)
	if err != nil || w.Kind != catalog.KindEpisode || w.Root.IsZero() {
		return id.ID{}, TrackChoice{}, false, err
	}
	c, ok, err = trackChoice(ctx, s.q, u.ID, w.Root)
	if err != nil {
		return id.ID{}, TrackChoice{}, false, err
	}
	return w.Root, c, ok, nil
}

func trackChoice(ctx context.Context, q *dbq.Queries, user, series id.ID) (TrackChoice, bool, error) {
	row, err := q.GetTrackChoice(ctx, dbq.GetTrackChoiceParams{UserID: user, SeriesID: series})
	if errors.Is(err, sql.ErrNoRows) {
		return TrackChoice{}, false, nil
	}
	if err != nil {
		return TrackChoice{}, false, err
	}
	return TrackChoice{AudioLanguage: row.AudioLanguage.String, SubtitleLanguage: row.SubtitleLanguage.String, SubtitleKind: row.SubtitleKind.String}, true, nil
}

// TrackChoiceChange leaves nil fields alone. An empty language or kind
// restores Automatic. SubtitleLanguage travels with SubtitleKind.
type TrackChoiceChange struct {
	AudioLanguage, SubtitleKind *string
	SubtitleLanguage            string
}

// SetTrackChoice merges the pick with the latest choice inside the write
// transaction. Playback and the episode page can update different tracks.
func (s *Service) SetTrackChoice(ctx context.Context, user, series id.ID, change TrackChoiceChange) error {
	return s.db.Write(ctx, func(ctx context.Context, tx *store.Tx) error {
		q := dbq.New(tx)
		c, _, err := trackChoice(ctx, q, user, series)
		if err != nil {
			return err
		}
		if change.AudioLanguage != nil {
			c.AudioLanguage = *change.AudioLanguage
		}
		if change.SubtitleKind != nil {
			c.SubtitleKind, c.SubtitleLanguage = *change.SubtitleKind, change.SubtitleLanguage
		}
		if c.AudioLanguage == "" && c.SubtitleKind == "" {
			return q.DeleteTrackChoice(ctx, dbq.DeleteTrackChoiceParams{UserID: user, SeriesID: series})
		}
		return q.SetTrackChoice(ctx, dbq.SetTrackChoiceParams{
			UserID: user, SeriesID: series, AudioLanguage: nullString(c.AudioLanguage),
			SubtitleLanguage: nullString(c.SubtitleLanguage), SubtitleKind: nullString(c.SubtitleKind), UpdatedAt: time.Now().UnixMilli(),
		})
	})
}

// MergeEpisode moves an episode's watch state to the episode of its series
// that replaced it. It runs in the same transaction, before catalog's
// Batch.MergeEpisode deletes the old episode. The two states are unioned:
//   - The result is played if either was.
//   - The latest position, with the version it is on, and the latest
//     rating win.
//   - The play count comes from the events. It is never summed, so nothing
//     counts twice.
func (s *Service) MergeEpisode(ctx context.Context, tx *store.Tx, from, into id.ID) error {
	q := dbq.New(tx)
	if err := q.MergeEvents(ctx, dbq.MergeEventsParams{Into: into, From: from}); err != nil {
		return err
	}
	if err := q.DeleteCollidingEvents(ctx, dbq.DeleteCollidingEventsParams{From: from, Into: into}); err != nil {
		return err
	}
	if err := q.MoveEvents(ctx, dbq.MoveEventsParams{Into: into, From: from}); err != nil {
		return err
	}
	if err := q.MoveListWorks(ctx, dbq.MoveListWorksParams{Into: into, From: from}); err != nil {
		return err
	}
	if err := q.DeleteWorkFromLists(ctx, from); err != nil {
		return err
	}
	states, err := q.StatesOfWork(ctx, from)
	if err != nil {
		return err
	}
	for _, a := range states {
		b, err := q.GetState(ctx, dbq.GetStateParams{UserID: a.UserID, WorkID: into})
		if errors.Is(err, sql.ErrNoRows) {
			b = dbq.UserState{UserID: a.UserID, WorkID: into}
		} else if err != nil {
			return err
		}
		events, err := q.CompletedPlays(ctx, dbq.CompletedPlaysParams{UserID: a.UserID, WorkID: into})
		if err != nil {
			return err
		}
		if err := q.PutState(ctx, union(a, b, events)); err != nil {
			return err
		}
	}
	return q.DeleteStates(ctx, from)
}

// union merges a, the work going away, into b. The play count comes from
// the completed events, or from a count set by hand where that is higher,
// because marking played by hand records no event.
func union(a, b dbq.UserState, completedEvents int64) dbq.PutStateParams {
	latest := b
	if a.LastPlayedAt.Int64 > b.LastPlayedAt.Int64 {
		latest = a
	}
	rating := b.Rating
	if a.Rating.Valid && (!b.Rating.Valid || a.UpdatedAt > b.UpdatedAt) {
		rating = a.Rating
	}
	return dbq.PutStateParams{
		UserID: b.UserID, WorkID: b.WorkID,
		Played:       a.Played || b.Played,
		PlayCount:    max(completedEvents, a.PlayCount, b.PlayCount),
		PositionMs:   latest.PositionMs,
		Resumable:    latest.Resumable,
		VersionID:    latest.VersionID,
		Rating:       rating,
		LastPlayedAt: latest.LastPlayedAt,
		UpdatedAt:    max(a.UpdatedAt, b.UpdatedAt),
	}
}

type playDelta struct{ lost, gained int64 }

// FollowVersion moves watch state after catalog.ReassignVersion moved a
// version between episodes of one series. It runs in the same transaction.
// The version's plays, the played mark they make, and the resume position
// move to the episode the version now covers. So what you did with the file
// stays with the file, whatever order the version's moves come in. The
// episode keeps its rating and any played mark set by hand.
// An episode left with no version (Move.Emptied) that was never an episode
// of the series' match is then merged into its replacement by MergeEpisode.
func (s *Service) FollowVersion(ctx context.Context, tx *store.Tx, r catalog.Reassignment) error {
	q := dbq.New(tx)
	for _, m := range r.Moves {
		if err := followMove(ctx, q, r.Version, m.From, m.To); err != nil {
			return err
		}
	}
	return nil
}

// followMove moves version's plays on a to b, with each user's resume
// position on a from version and the play counts that follow them.
func followMove(ctx context.Context, q *dbq.Queries, version, a, b id.ID) error {
	deltas, err := mergeVersionCollisions(ctx, q, version, a, b)
	if err != nil {
		return err
	}
	moved, err := q.MoveVersionEvents(ctx, dbq.MoveVersionEventsParams{Into: b, From: a, VersionID: version})
	if err != nil {
		return err
	}
	for _, ev := range moved {
		d := deltas[ev.UserID]
		if ev.Completed {
			d.lost++
			d.gained++
		}
		deltas[ev.UserID] = d
	}
	states, err := q.StatesOfWork(ctx, a)
	if err != nil {
		return err
	}
	for _, sa := range states {
		if _, ok := deltas[sa.UserID]; !ok && sa.Resumable && sa.VersionID == version {
			deltas[sa.UserID] = playDelta{}
		}
	}
	for user, d := range deltas {
		if err := moveResume(ctx, q, user, a, b, version, d); err != nil {
			return err
		}
	}
	return nil
}

// mergeVersionCollisions merges into b the events of version's plays that
// are on both a and b, and returns each user's play deltas: a completed
// play leaves a, and counts on b unless b's event was completed already.
func mergeVersionCollisions(ctx context.Context, q *dbq.Queries, version, a, b id.ID) (map[id.ID]playDelta, error) {
	deltas := map[id.ID]playDelta{}
	colliding, err := q.CollidingVersionEvents(ctx, dbq.CollidingVersionEventsParams{Into: b, From: a, VersionID: version})
	if err != nil || len(colliding) == 0 {
		return deltas, err
	}
	for _, ev := range colliding {
		d := deltas[ev.UserID]
		if ev.FromCompleted {
			d.lost++
			if !ev.IntoCompleted {
				d.gained++
			}
		}
		deltas[ev.UserID] = d
	}
	if err := q.MergeVersionEvents(ctx, dbq.MergeVersionEventsParams{Into: b, From: a, VersionID: version}); err != nil {
		return nil, err
	}
	if err := q.DeleteCollidingVersionEvents(ctx, dbq.DeleteCollidingVersionEventsParams{From: a, VersionID: version, Into: b}); err != nil {
		return nil, err
	}
	return deltas, nil
}

// moveResume moves version's resume position and play deltas from a to b.
// Once its last play has moved, a is no longer played. Rows that didn't
// change are not rewritten.
func moveResume(ctx context.Context, q *dbq.Queries, user, a, b, version id.ID, d playDelta) error {
	sa, err := getState(ctx, q, user, a)
	if err != nil {
		return err
	}
	sb, err := getState(ctx, q, user, b)
	if err != nil {
		return err
	}
	var movedResume bool
	if sa.Resumable && sa.VersionID == version && sa.LastPlayedAt.Int64 >= sb.LastPlayedAt.Int64 {
		sb.PositionMs, sb.Resumable, sb.LastPlayedAt, sb.VersionID = sa.PositionMs, sa.Resumable, sa.LastPlayedAt, sa.VersionID
		sa.PositionMs, sa.Resumable = 0, false
		movedResume = true
	}
	if !movedResume && d.lost == 0 && d.gained == 0 {
		return nil
	}
	sb.PlayCount += d.gained
	sa.PlayCount = max(0, sa.PlayCount-d.lost)
	sa.Played = sa.Played && (d.lost == 0 || sa.PlayCount > 0)
	sb.Played = sb.Played || d.gained > 0
	now := time.Now().UnixMilli()
	var write []dbq.UserState
	if movedResume || d.lost > 0 {
		write = append(write, sa)
	}
	if movedResume || d.gained > 0 {
		write = append(write, sb)
	}
	for _, st := range write {
		err := q.PutState(ctx, dbq.PutStateParams{
			UserID: st.UserID, WorkID: st.WorkID, Played: st.Played, PlayCount: st.PlayCount, PositionMs: st.PositionMs,
			Resumable: st.Resumable, VersionID: st.VersionID, Rating: st.Rating, LastPlayedAt: st.LastPlayedAt, UpdatedAt: now,
		})
		if err != nil {
			return err
		}
	}
	return nil
}

func getState(ctx context.Context, q *dbq.Queries, user, work id.ID) (dbq.UserState, error) {
	st, err := q.GetState(ctx, dbq.GetStateParams{UserID: user, WorkID: work})
	if errors.Is(err, sql.ErrNoRows) {
		return dbq.UserState{UserID: user, WorkID: work}, nil
	}
	return st, err
}

func nullString(s string) sql.NullString { return sql.NullString{String: s, Valid: s != ""} }
