package userstate

import (
	"context"
	"database/sql"
	"errors"
	"slices"
	"time"

	"github.com/mmcdole/kivo/internal/activity"
	"github.com/mmcdole/kivo/internal/catalog"
	"github.com/mmcdole/kivo/internal/config"
	"github.com/mmcdole/kivo/internal/events"
	"github.com/mmcdole/kivo/internal/fault"
	"github.com/mmcdole/kivo/internal/id"
	"github.com/mmcdole/kivo/internal/store"
	"github.com/mmcdole/kivo/internal/userstate/dbq"
)

const (
	floorMin      = 2 * time.Minute // "Continue Watching" hides positions before this…
	floorFraction = 0.05            // …or before this share of the version
	// A book is finished with this much or less left, whatever the played
	// threshold, because end credits run a minute or two. A book shorter
	// than ten times this is finished in its last tenth instead.
	bookTail = 5 * time.Minute
)

// Progress is a playback position report. Position is on the version's
// timeline, which is its parts joined in order.
type Progress struct {
	Play, User, Version id.ID
	Position            time.Duration
	// Work is the title requested, including for a combined episode.
	Work            id.ID
	BaseRevision    *int64
	ResolveRevision *int64
	Offline         bool
	// At is when the play made the report. A report older than one already
	// written for the same play is dropped. A report with the same time is
	// also dropped unless it stops the play, so a heartbeat that races the
	// stop never undoes it. A report older than another play's report
	// leaves that other play's position in place.
	At time.Time
	// Stopped marks the play's last report, which repeats its last
	// position. A play finished at this point is recorded as activity, and
	// the user's clients are told about the works it wrote.
	Stopped bool
	// Client and Local describe the play, for its activity.
	Client string
	Local  bool
}

// Service owns each user's watch state and play history. Each playback
// report is written as it arrives.
type Service struct {
	db   *store.DB
	q    *dbq.Queries
	deps Deps
}

// Deps are the service's collaborators.
type Deps struct {
	Catalog *catalog.Catalog
	// Settings hold the played threshold, which is read at each report.
	Settings *config.Store
	// Activity records finished plays.
	Activity *activity.Service
	// Events is told, once the write commits, about works whose state a
	// user changed or a play's last position wrote.
	Events *events.Bus
}

// New returns the service.
func New(db *store.DB, d Deps) *Service {
	return &Service{db: db, q: dbq.New(db.Reader()), deps: d}
}

// Report writes a play's position to each of its version's works, along
// with the play's event in the watch history. A play finishes a work only
// once, the first time it reaches the played threshold. A version that was
// regrouped away has nothing to attach to, so its report is dropped.
func (s *Service) Report(ctx context.Context, r Progress) error {
	_, err := s.report(ctx, r)
	// Closing a displaced player must release its resources without saving.
	if _, conflict := errors.AsType[*Conflict](err); conflict && r.Stopped {
		return nil
	}
	return err
}

func (s *Service) report(ctx context.Context, r Progress) (Snapshot, error) {
	var saved Snapshot
	err := s.db.Write(ctx, func(ctx context.Context, tx *store.Tx) error {
		p, err := s.position(ctx, tx, r)
		if !r.Offline && errors.Is(err, catalog.ErrNotFound) {
			return nil
		}
		if err != nil {
			return err
		}
		if !r.Work.IsZero() && !slices.Contains(p.works, r.Work) {
			return catalog.ErrNotFound
		}
		q := dbq.New(tx)
		if err := s.record(ctx, tx, q, p); err != nil {
			return err
		}
		if p.Offline {
			// A later reader might already see the next device's revision.
			st, err := getState(ctx, q, p.User, p.Work)
			if err != nil {
				return err
			}
			saved = snapshot(st)
		}
		if p.Stopped || p.Offline {
			s.changed(tx, p.User, p.works...)
		}
		return nil
	})
	return saved, err
}

func (s *Service) record(ctx context.Context, tx *store.Tx, q *dbq.Queries, p *position) error {
	for _, w := range p.works {
		if err := p.save(ctx, q, w); err != nil {
			return err
		}
		if p.Stopped && p.finished {
			if err := s.deps.Activity.Played(ctx, tx, activity.PlayFinished, activity.PlayActivity{User: p.User, Work: w, Client: p.Client, Local: p.Local}); err != nil {
				return err
			}
		}
	}

	return nil
}

// Snapshot carries the exact saved position, even below the Continue floor.
type Snapshot struct {
	Revision   int64
	PositionMs int64
	Played     bool
	Version    id.ID
	LastPlayed time.Time
}

func snapshot(st dbq.UserState) Snapshot {
	var last time.Time
	if st.LastPlayedAt.Valid {
		last = time.UnixMilli(st.LastPlayedAt.Int64)
	}
	return Snapshot{Revision: st.ProgressRevision, PositionMs: st.PositionMs, Played: st.Played, Version: st.VersionID, LastPlayed: last}
}

type Conflict struct{ Snapshot }

func (*Conflict) Error() string { return "playback progress changed" }
func (*Conflict) Unwrap() error { return errProgressConflict }

var errProgressConflict = fault.Coded(fault.Conflict, "progressConflict", "playback progress changed")

func (p *position) save(ctx context.Context, q *dbq.Queries, w id.ID) error {
	ev, err := q.PlayEvent(ctx, dbq.PlayEventParams{PlayID: p.Play, WorkID: w})
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return err
	}
	if err == nil && (ev.UserID != p.User || ev.VersionID != p.Version) {
		return catalog.ErrNotFound
	}
	st, err := getState(ctx, q, p.User, w)
	if err != nil {
		return err
	}
	at, pos := p.At.UnixMilli(), p.Position.Milliseconds()
	// Order messages within one play. The device clock never decides
	// between players that report revisions.
	if ev.EndedAt > at || (ev.EndedAt == at && !p.Stopped && !p.Offline) {
		return nil
	}
	if err := p.checkRevision(w, ev.ProgressRevision, st); err != nil {
		return err
	}
	if p.BaseRevision != nil && ev.ProgressRevision == st.ProgressRevision && ev.EndedAt != 0 && ev.PositionMs == pos {
		return nil
	}
	if p.BaseRevision == nil && p.Offline && st.UpdatedAt >= at {
		return nil
	}
	return p.write(ctx, q, w, ev.Completed, st)
}

// A combined episode has one timeline but independent counters. The
// requested work guards the entire transaction, including its siblings.
func (p *position) checkRevision(w id.ID, previous int64, st dbq.UserState) error {
	if p.BaseRevision == nil || w != p.Work {
		return nil
	}
	expected := max(*p.BaseRevision, previous)
	if p.ResolveRevision != nil {
		expected = *p.ResolveRevision
	}
	if st.ProgressRevision != expected {
		return &Conflict{snapshot(st)}
	}
	return nil
}

// Save the resume point and the actual position in history. A finish
// counts once per play even after rewinding the credits.
func (p *position) write(ctx context.Context, q *dbq.Queries, w id.ID, counted bool, st dbq.UserState) error {
	at, pos := p.At.UnixMilli(), p.Position.Milliseconds()
	next := dbq.SaveProgressParams{UserID: p.User, WorkID: w, VersionID: p.Version, At: at,
		CountPlay: p.finished && !counted, PositionMs: pos, Resumable: p.resumable, ProgressRevision: st.ProgressRevision + 1}
	if p.finished {
		next.PositionMs = 0
	}
	if p.BaseRevision == nil && at < st.LastPlayedAt.Int64 {
		// Historical reports count without replacing more recent progress.
		next.PositionMs, next.Resumable, next.VersionID = st.PositionMs, st.Resumable, st.VersionID
	}
	if err := q.SaveProgress(ctx, next); err != nil {
		return err
	}
	return q.InsertEvent(ctx, dbq.InsertEventParams{ID: id.New(), UserID: p.User, WorkID: w, VersionID: p.Version, PlayID: p.Play,
		StartedAt: at, EndedAt: at, PositionMs: pos, Completed: p.finished, ProgressRevision: next.ProgressRevision})
}

// position is a report classified against the version's timeline.
type position struct {
	Progress
	works               []id.ID
	finished, resumable bool
}

func (s *Service) position(ctx context.Context, tx *store.Tx, r Progress) (*position, error) {
	l, err := s.deps.Catalog.VersionLength(ctx, tx, r.Version)
	if err != nil {
		return nil, err
	}
	r.Position = min(max(r.Position, 0), l.Duration)
	p := &position{Progress: r, works: l.Works}
	p.finished, p.resumable = classify(r.Position, l.Duration, l.Book, s.deps.Settings.Get().PlayedThreshold)
	return p, nil
}

// changed tells the user's clients that the user's state for works
// changed. It waits until tx commits.
func (s *Service) changed(tx *store.Tx, user id.ID, works ...id.ID) {
	tx.AfterCommit(func() {
		s.deps.Events.Publish(events.Event{Kind: events.UserStateChanged, Scope: events.Scope{User: user}, Data: works})
	})
}

// classify decides whether a position finishes a work, and otherwise
// whether it's past the "Continue Watching" floor. A video is finished at
// the played threshold, and resumable after both 2 minutes and 5%. A book
// is finished with bookTail or less left, and resumable after 2 minutes.
func classify(pos, dur time.Duration, book bool, threshold float64) (finished, resumable bool) {
	if dur <= 0 || pos <= 0 {
		return false, false
	}
	if book {
		finished = dur-pos <= min(bookTail, dur/10)
		return finished, !finished && pos >= floorMin
	}
	finished = float64(pos) >= threshold*float64(dur)
	return finished, !finished && pos >= floorMin && float64(pos) >= floorFraction*float64(dur)
}
