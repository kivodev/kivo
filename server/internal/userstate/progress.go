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
	return s.db.Write(ctx, func(ctx context.Context, tx *store.Tx) error {
		// Keep the version's works stable until their progress is saved.
		p, err := s.position(ctx, tx, r)
		if errors.Is(err, catalog.ErrNotFound) {
			return nil
		}
		if err != nil {
			return err
		}
		q := dbq.New(tx)
		at := p.At.UnixMilli()
		for _, w := range p.works {
			ev, err := q.PlayEvent(ctx, dbq.PlayEventParams{PlayID: p.Play, WorkID: w})
			if err != nil && !errors.Is(err, sql.ErrNoRows) {
				return err
			}
			if ev.EndedAt > at || ev.EndedAt == at && !p.Stopped {
				continue // a later report of this play is already written
			}
			if err := p.write(ctx, q, w, ev.Completed); err != nil {
				return err
			}
			if p.Stopped && p.finished {
				err := s.deps.Activity.Played(ctx, tx, activity.PlayFinished, activity.PlayActivity{User: p.User, Work: w, Client: p.Client, Local: p.Local})
				if err != nil {
					return err
				}
			}
		}
		if p.Stopped {
			s.changed(tx, p.User, p.works...)
		}
		return nil
	})
}

// write saves the resume point and records the actual position in history.
// Only the first finish counts, even if the viewer rewinds and finishes again.
func (p *position) write(ctx context.Context, q *dbq.Queries, work id.ID, counted bool) error {
	at, pos := p.At.UnixMilli(), p.Position.Milliseconds()
	resume := pos
	if p.finished {
		resume = 0
	}
	err := q.SaveProgress(ctx, dbq.SaveProgressParams{
		UserID: p.User, WorkID: work, VersionID: p.Version, At: at,
		CountPlay: p.finished && !counted, PositionMs: resume, Resumable: p.resumable,
	})
	if err != nil {
		return err
	}
	return q.InsertEvent(ctx, dbq.InsertEventParams{
		ID: id.New(), UserID: p.User, WorkID: work, VersionID: p.Version, PlayID: p.Play,
		StartedAt: at, EndedAt: at, PositionMs: pos, Completed: p.finished,
	})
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

// FollowBook keeps listeners in the same file when the book's parts change.
// Play events describe what was played and stay on the original timeline.
func (s *Service) FollowBook(ctx context.Context, tx *store.Tx, work id.ID, old, next catalog.Version) error {
	q := dbq.New(tx)
	positions, err := q.BookPositions(ctx, dbq.BookPositionsParams{WorkID: work, VersionID: old.ID})
	if err != nil || len(positions) == 0 {
		return err
	}
	rows, err := q.PartDurations(ctx, id.Set(slices.Concat(old.Parts, next.Parts)...))
	if err != nil {
		return err
	}
	lengths := make(map[id.ID]int64, len(rows))
	for _, r := range rows {
		if r.DurationMs.Int64 <= 0 {
			return nil // No reliable timeline until probing succeeds.
		}
		lengths[r.ID] = r.DurationMs.Int64
	}
	starts := make(map[id.ID]int64, len(next.Parts))
	var total int64
	for _, part := range next.Parts {
		starts[part] = total
		total += lengths[part]
	}
	for _, p := range positions {
		pos := bookPosition(p.PositionMs, old.Parts, lengths, starts, total)
		_, resume := classify(time.Duration(pos)*time.Millisecond, time.Duration(total)*time.Millisecond, true, 0)
		if err := q.SetBookPosition(ctx, dbq.SetBookPositionParams{UserID: p.UserID, WorkID: work, VersionID: next.ID, PositionMs: pos, Resumable: resume}); err != nil {
			return err
		}
		s.changed(tx, p.UserID, work)
	}
	return nil
}

// If the listener's file disappeared, resume at the next surviving part,
// or the end if there is none.
func bookPosition(pos int64, parts []id.ID, lengths, starts map[id.ID]int64, total int64) int64 {
	for _, part := range parts {
		if pos < lengths[part] {
			if start, ok := starts[part]; ok {
				return start + pos
			}
		}
		pos = max(0, pos-lengths[part])
	}
	return total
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
