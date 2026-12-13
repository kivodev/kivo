package userstate

import (
	"context"
	"database/sql"
	"errors"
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
			if ev.EndedAt > at || ev.EndedAt == at && !r.Stopped {
				continue // a later report of this play is already written
			}
			if err := p.write(ctx, q, w, ev.Completed); err != nil {
				return err
			}
			if r.Stopped && p.finished {
				err := s.deps.Activity.Played(ctx, tx, activity.PlayFinished, activity.PlayActivity{User: p.User, Work: w, Client: r.Client, Local: r.Local})
				if err != nil {
					return err
				}
			}
		}
		if r.Stopped {
			s.changed(tx, p.User, p.works...)
		}
		return nil
	})
}

// write saves a play's position to one of its works, on the
// version played, along with the play's event. A finishing position counts a play, unless the play
// already finished the work. The play's first report starts its event, so a
// crash leaves an open event rather than none.
func (p *position) write(ctx context.Context, q *dbq.Queries, work id.ID, counted bool) error {
	at, pos := p.At.UnixMilli(), p.Position.Milliseconds()
	var err error
	switch {
	case p.finished && !counted:
		err = q.SaveFinished(ctx, dbq.SaveFinishedParams{UserID: p.User, WorkID: work, VersionID: p.Version, At: at})
	case !p.finished:
		err = q.SaveProgress(ctx, dbq.SaveProgressParams{UserID: p.User, WorkID: work, PositionMs: pos, Resumable: p.resumable, VersionID: p.Version, At: at})
	}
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
