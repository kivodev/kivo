package query

import (
	"context"
	"database/sql"
	"time"

	"github.com/mmcdole/kivo/internal/id"
	"github.com/mmcdole/kivo/internal/users"
)

// historyLimit is how many plays a page of watch history holds when the
// request doesn't say.
const historyLimit = 50

// PlayEvent is one recorded play of a work, for the watch history pages.
type PlayEvent struct {
	ID        id.ID
	Work      WorkSummary
	User      id.ID
	Username  string // who played it
	Started   time.Time
	Position  time.Duration // where it stopped
	Completed bool          // whether the play reached the played threshold
}

// History lists the Viewer's own plays, newest first. Plays of works the
// Viewer can't see are left out.
func (s *Service) History(ctx context.Context, v users.Viewer, after Cursor, limit int) (Page[PlayEvent], error) {
	vw := viewerOf(v)
	return s.history(ctx, vw, vw.user, after, limit)
}

// ServerHistory lists every user's plays, newest first: the server-wide
// history an admin sees. Plays of works the Viewer can't see are left out.
func (s *Service) ServerHistory(ctx context.Context, v users.Viewer, after Cursor, limit int) (Page[PlayEvent], error) {
	return s.history(ctx, viewerOf(v), id.ID{}, after, limit)
}

// UserHistory lists one user's plays, newest first, as the Viewer sees
// them. The Viewer is an admin. Plays of works the Viewer can't see are
// left out.
func (s *Service) UserHistory(ctx context.Context, v users.Viewer, user id.ID, after Cursor, limit int) (Page[PlayEvent], error) {
	return s.history(ctx, viewerOf(v), user, after, limit)
}

// Watch history reads play_event, one row per play, newest first. It pages
// by keyset on (started_at DESC, id). A play of a work the Viewer can't see
// now isn't listed.

// plays lists one user's plays: those of @player.
var plays = stmt("History", `
SELECT e.id, e.work_id, e.user_id, u.username, e.started_at, e.position_ms, e.completed
FROM play_event e
JOIN work w ON w.id = e.work_id
JOIN user u ON u.id = e.user_id
WHERE e.user_id = @player
  AND e.started_at <= @after_n
  AND (e.started_at < @after_n OR e.id > @after_id)
  AND `+visible+`
ORDER BY e.started_at DESC, e.id
LIMIT @limit`)

// serverPlays lists every user's plays, for the server-wide history.
var serverPlays = stmt("ServerHistory", `
SELECT e.id, e.work_id, e.user_id, u.username, e.started_at, e.position_ms, e.completed
FROM play_event e
JOIN work w ON w.id = e.work_id
JOIN user u ON u.id = e.user_id
WHERE e.started_at <= @after_n
  AND (e.started_at < @after_n OR e.id > @after_id)
  AND `+visible+`
ORDER BY e.started_at DESC, e.id
LIMIT @limit`)

// history lists user's plays, or every user's plays when user is zero. It
// serves History, ServerHistory and UserHistory. A limit of 0 is
// historyLimit.
func (s *Service) history(ctx context.Context, vw viewer, user id.ID, after Cursor, limit int) (Page[PlayEvent], error) {
	const list = "history"
	if limit == 0 {
		limit = historyLimit
	}
	limit, err := pageLimit(limit)
	if err != nil {
		return Page[PlayEvent]{}, err
	}
	pos, more, err := after.decode(list, 1)
	if err != nil {
		return Page[PlayEvent]{}, err
	}
	if !more {
		pos = position{N: []int64{startDesc}}
	}
	st := plays
	if user.IsZero() {
		st = serverPlays
	}
	var items []PlayEvent
	err = s.db.Read(ctx, func(tx *sql.Tx) error {
		type play struct {
			PlayEvent
			work       id.ID
			startedAt  int64
			positionMs int64
		}
		rows, err := rowsOf(ctx, tx, st, vw.args(sql.Named("player", user),
			sql.Named("after_n", pos.N[0]), sql.Named("after_id", pos.ID[:]), sql.Named("limit", limit+1)),
			func(r scanner, p *play) error {
				return r.Scan(&p.ID, &p.work, &p.User, &p.Username, &p.startedAt, &p.positionMs, &p.Completed)
			})
		if err != nil {
			return err
		}
		if len(rows) == 0 {
			return nil
		}
		seen := make(map[id.ID]bool, len(rows))
		ids := make([]id.ID, 0, len(rows))
		for _, r := range rows {
			if !seen[r.work] {
				seen[r.work] = true
				ids = append(ids, r.work)
			}
		}
		byWork, err := summariesByID(ctx, tx, vw, ids)
		if err != nil {
			return err
		}
		works := make([]WorkSummary, 0, len(byWork))
		for _, wid := range ids {
			if c, ok := byWork[wid]; ok {
				works = append(works, c)
			}
		}
		if err := decorate(ctx, tx, vw, works); err != nil {
			return err
		}
		for _, c := range works {
			byWork[c.ID] = c
		}
		items = make([]PlayEvent, 0, len(rows))
		for _, r := range rows {
			p := r.PlayEvent
			p.Work, p.Started = byWork[r.work], time.UnixMilli(r.startedAt).UTC()
			p.Position = time.Duration(r.positionMs) * time.Millisecond
			items = append(items, p)
		}
		return nil
	})
	if err != nil {
		return Page[PlayEvent]{}, err
	}
	return page(items, limit, 0, func(p PlayEvent) position {
		return position{List: list, N: []int64{p.Started.UnixMilli()}, ID: p.ID}
	}), nil
}
