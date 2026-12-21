package query

import (
	"context"
	"database/sql"
	"log/slog"
	"slices"
	"time"

	"github.com/mmcdole/kivo/internal/id"
	"github.com/mmcdole/kivo/internal/users"
	"github.com/mmcdole/kivo/internal/userstate"
)

// rowLimit is how many summaries a Home row holds.
const rowLimit = 20

// seriesStaleAfter is how long a series' next episode stays in Continue
// Watching after the user's last play in the series, unless the series
// gained an episode since that play.
const seriesStaleAfter = 365 * 24 * time.Hour

// RowKind is what a Home row shows.
type RowKind = userstate.RowKind

// The Home rows.
const (
	RowContinueWatching  = userstate.RowContinueWatching
	RowList              = userstate.RowList
	RowRecentlyAdded     = userstate.RowRecentlyAdded
	RowContinueListening = userstate.RowContinueListening
)

// HomeRow is one Home row. Library is set only on a Recently Added row,
// with the library's name and kind, and List only on a list's row.
type HomeRow struct {
	ID      string
	Kind    RowKind
	Library Library
	List    ListRef
	Items   []WorkSummary
}

// ListRef is a list as a row names it.
type ListRef struct {
	ID    id.ID
	Name  string
	Smart bool
}

// HomeRowInfo is a row of a user's Home layout, as the editor lists it.
type HomeRowInfo struct {
	ID      string
	Kind    RowKind
	Library Library
	List    ListRef
	Shown   bool
	list    List // the list of a list's row, for its read
}

// homeRowStates reads what the user stored about their Home rows.
var homeRowStates = stmt("HomeRowStates", `
-- viewer-filter: user
SELECT row_id, position, shown FROM user_home_row WHERE user_id = @user`)

// Home rows. Provisional works appear in Recently Added but never in
// Continue Watching or collections.

// continueWatching lists what to keep watching, most recently played first.
// It holds the movies and other videos played past the Continue Watching
// floor (userstate keeps resumable), and each series' episode up next,
// ordered by when the user last played an episode of the series. A work
// whose files can't be reached right now stays in the row, marked
// unavailable.
//
// A work the user removed is left out until it's played again, and a
// series until any of its episodes is. A series also goes once it's
// stale: last played before @stale_before, with no episode added since.
var continueWatching = stmt("ContinueWatching", `
WITH followed (series, at, last) AS (
  SELECT fw.root_id, max(fu.last_played_at) FILTER (WHERE fu.played OR fu.resumable), max(fu.last_played_at)
  FROM user_state fu JOIN work fw ON fw.id = fu.work_id
  WHERE fu.user_id = @user AND fu.last_played_at IS NOT NULL AND fw.kind = 'episode'
  GROUP BY fw.root_id
),
picks (work, at) AS (
  SELECT pu.work_id, pu.last_played_at
  FROM user_state pu JOIN work pw ON pw.id = pu.work_id
  WHERE pu.user_id = @user AND pu.resumable AND pw.kind NOT IN ('episode', 'book')
    AND `+notRemoved("pu")+`
  UNION ALL
  SELECT `+upNext("f.series")+`, f.at FROM followed f
  WHERE f.at IS NOT NULL
    AND NOT EXISTS (SELECT 1 FROM user_state ru WHERE ru.user_id = @user AND ru.work_id = f.series AND ru.continue_removed_at >= f.last)
    AND (f.last >= @stale_before OR EXISTS (
      SELECT 1 FROM work ne JOIN work_library nl ON nl.work_id = ne.id
      WHERE ne.root_id = f.series AND ne.kind = 'episode' AND nl.added_at > f.last))
)
SELECT `+summaryColumns+`
FROM picks p
JOIN work w ON w.id = p.work
LEFT JOIN user_state us ON us.user_id = @user AND us.work_id = w.id
WHERE NOT w.provisional
  AND NOT (SELECT r.provisional FROM work r WHERE r.id = w.root_id)
  AND `+visible+`
ORDER BY p.at DESC, w.id
LIMIT @limit`)

// A book can resume immediately. Wait two minutes before showing it on Home.
const listeningFloor = 2 * time.Minute

var continueListening = stmt("ContinueListening", `
SELECT `+summaryColumns+`
FROM user_state us
JOIN work w ON w.id = us.work_id
WHERE us.user_id = @user AND us.resumable AND NOT w.provisional
  AND w.kind = 'book' AND us.position_ms >= @listening_floor
  AND `+notRemoved("us")+`
  AND `+notHidden+`
  AND `+visible+`
ORDER BY us.last_played_at DESC, us.work_id
LIMIT @limit`)

// recentlyAdded lists a library's newest 1,000 additions, newest first, for
// Home to bundle into summaries. Each row is a playable work with its season
// and series, and whether the user played it. Reading only the newest
// additions keeps the read small. A scan that adds more than that at once
// still shows the newest of them first.
var recentlyAdded = stmt("RecentlyAdded", `
SELECT w.id, w.kind, w.parent_id, w.root_id, ra.added_at, w.sort_title,
  coalesce(s.sort_title, ''), r.sort_title, r.provisional, coalesce(us.played, 0)
FROM (SELECT x.work_id, x.added_at FROM work_library x WHERE x.library_id = @library
      ORDER BY x.added_at DESC LIMIT 1000) ra
JOIN work w ON w.id = ra.work_id
JOIN work r ON r.id = w.root_id
LEFT JOIN work s ON s.id = w.parent_id
LEFT JOIN user_state us ON us.user_id = @user AND us.work_id = w.id
WHERE w.kind IN ('movie', 'episode', 'video', 'book')
  AND `+visible+`
ORDER BY ra.added_at DESC, w.id`)

// notRemoved keeps the user's state u for a work unless the user removed the
// work from Continue Watching or Continue Listening and hasn't played it
// since.
func notRemoved(u string) string {
	return "(" + u + ".continue_removed_at IS NULL OR " + u + ".continue_removed_at < " + u + ".last_played_at)"
}

// Broken says whether the row is a smart list whose rules no longer run,
// so it never shows on Home.
func (r HomeRowInfo) Broken() bool { return r.list.Smart != nil && len(r.list.Smart.Errors) > 0 }

// layout returns every row of the user's Home in order, shown or not.
func layout(ctx context.Context, tx *sql.Tx, vw viewer) ([]HomeRowInfo, error) {
	libs, err := rowsOf(ctx, tx, homeLibraries, vw.args(), func(r scanner, l *Library) error {
		return r.Scan(&l.ID, &l.Name, &l.Kind)
	})
	if err != nil {
		return nil, err
	}
	lists, err := rowsOf(ctx, tx, listsOfUser, vw.args(), scanList)
	if err != nil {
		return nil, err
	}
	type stored struct {
		id string
		userstate.HomeRowState
	}
	rows, err := rowsOf(ctx, tx, homeRowStates, vw.args(), func(r scanner, s *stored) error {
		return r.Scan(&s.id, &s.Position, &s.Shown)
	})
	if err != nil {
		return nil, err
	}
	states := make(map[string]userstate.HomeRowState, len(rows))
	for _, r := range rows {
		states[r.id] = r.HomeRowState
	}
	homeLibs := make([]userstate.HomeLibrary, len(libs))
	libByID := make(map[id.ID]Library, len(libs))
	for i, l := range libs {
		homeLibs[i] = userstate.HomeLibrary{ID: l.ID, Kind: l.Kind}
		libByID[l.ID] = l
	}
	homeLists := make([]userstate.HomeList, len(lists))
	listByID := make(map[id.ID]List, len(lists))
	for i, l := range lists {
		homeLists[i] = userstate.HomeList{ID: l.ID, BuiltIn: l.BuiltIn}
		listByID[l.ID] = l
	}
	slots := userstate.ArrangeHomeRows(homeLibs, homeLists, states)
	out := make([]HomeRowInfo, len(slots))
	for i, sl := range slots {
		info := HomeRowInfo{ID: sl.ID, Kind: sl.Kind, Shown: sl.Shown}
		switch sl.Kind {
		case RowRecentlyAdded:
			info.Library = libByID[sl.Target]
		case RowList:
			l := listByID[sl.Target]
			info.List = ListRef{ID: l.ID, Name: l.Name, Smart: l.Smart != nil}
			info.list = l
		}
		out[i] = info
	}
	return out, nil
}

// HomeRows returns every row of the user's Home in order, shown or not,
// including rows with no works.
func (s *Service) HomeRows(ctx context.Context, v users.Viewer) ([]HomeRowInfo, error) {
	var out []HomeRowInfo
	err := s.db.Read(ctx, func(tx *sql.Tx) error {
		var err error
		out, err = layout(ctx, tx, viewerOf(v))
		return err
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

// rowItems reads the summaries of a Home row.
func rowItems(ctx context.Context, tx *sql.Tx, vw viewer, r HomeRowInfo) ([]WorkSummary, error) {
	limit := sql.Named("limit", rowLimit)
	switch r.Kind {
	case RowContinueWatching:
		stale := sql.Named("stale_before", time.Now().Add(-seriesStaleAfter).UnixMilli())
		return summaries(ctx, tx, continueWatching, vw.args(limit, stale))
	case RowContinueListening:
		return summaries(ctx, tx, continueListening, vw.args(limit, sql.Named("listening_floor", listeningFloor.Milliseconds())))
	case RowList:
		return listRow(ctx, tx, vw, r.list)
	case RowRecentlyAdded:
		added, err := rowsOf(ctx, tx, recentlyAdded, vw.args(sql.Named("library", r.Library.ID)), func(rs scanner, a *addition) error {
			return rs.Scan(&a.ID, &a.Kind, &a.ParentID, &a.RootID, &a.AddedAt, &a.SortTitle,
				&a.SeasonSortTitle, &a.SeriesSortTitle, &a.SeriesProvisional, &a.Played)
		})
		if err != nil {
			return nil, err
		}
		return bundleSummaries(ctx, tx, vw, bundles(added))
	}
	return nil, nil
}

// Home returns the Home rows that have summaries, in the user's layout,
// read from one snapshot. It returns the shown rows, or with kinds the
// rows of those kinds, shown or not. allHidden says the user hid every row
// of the layout; kinds never sets it.
func (s *Service) Home(ctx context.Context, v users.Viewer, kinds ...RowKind) (rows []HomeRow, allHidden bool, err error) {
	vw := viewerOf(v)
	err = s.db.Read(ctx, func(tx *sql.Tx) error {
		all, err := layout(ctx, tx, vw)
		if err != nil {
			return err
		}
		allHidden = len(kinds) == 0 && !slices.ContainsFunc(all, func(r HomeRowInfo) bool { return r.Shown })
		for _, r := range all {
			if len(kinds) > 0 && !slices.Contains(kinds, r.Kind) || len(kinds) == 0 && !r.Shown {
				continue
			}
			items, err := rowItems(ctx, tx, vw, r)
			if err != nil {
				if ctx.Err() != nil {
					return err
				}
				slog.WarnContext(ctx, "home: skipped a row that failed", "row", r.ID, "err", err)
				continue
			}
			if len(items) > 0 {
				rows = append(rows, HomeRow{ID: r.ID, Kind: r.Kind, Library: r.Library, List: r.List, Items: items})
			}
		}
		lists := make([][]WorkSummary, len(rows))
		for i, r := range rows {
			lists[i] = r.Items
		}
		return decorate(ctx, tx, vw, lists...)
	})
	if err != nil {
		return nil, false, err
	}
	return rows, allHidden, nil
}

// listRow reads a list's first rowLimit works, in its order.
func listRow(ctx context.Context, tx *sql.Tx, vw viewer, l List) ([]WorkSummary, error) {
	q, rd, ok := l.reads()
	if !ok {
		return nil, nil
	}
	now := time.Now()
	c := compile(q, vw, now, listSeed(l.ID, now), nil, rd)
	return summaries(ctx, tx, statement{sql: c.page}, append(slices.Clone(c.args), sql.Named("limit", rowLimit), sql.Named("offset", 0)))
}

// bundleSummaries reads the summaries of a library's "Recently Added"
// bundles, in their order, up to rowLimit. A bundle the Viewer may not see
// is skipped, and the next bundles are read in its place.
func bundleSummaries(ctx context.Context, q querier, vw viewer, bs []bundle) ([]WorkSummary, error) {
	items := []WorkSummary{}
	for len(bs) > 0 && len(items) < rowLimit {
		batch := bs[:min(rowLimit-len(items), len(bs))]
		bs = bs[len(batch):]
		ids := make([]id.ID, len(batch))
		for i, b := range batch {
			ids[i] = b.work
		}
		byWork, err := summariesByID(ctx, q, vw, ids)
		if err != nil {
			return nil, err
		}
		for _, b := range batch {
			c, ok := byWork[b.work]
			if !ok {
				continue
			}
			c.Bundled = b.episodes
			if b.unmatched {
				c.MatchState = Unmatched
			}
			items = append(items, c)
		}
	}
	return items, nil
}
