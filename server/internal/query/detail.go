package query

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"slices"

	"github.com/mmcdole/kivo/internal/catalog"
	"github.com/mmcdole/kivo/internal/id"
	"github.com/mmcdole/kivo/internal/users"
)

// WorkDetail is a work's detail page.
type WorkDetail struct {
	Summary WorkSummary
	// ListIDs are the user's lists holding the work.
	ListIDs       []id.ID
	OriginalTitle string
	Overview      string
	// ContentRating is the work's content rating. A season or episode
	// without one takes its series' rating. It is empty when unrated.
	ContentRating string
	// OriginalLanguage is the language the work was made in, as the
	// metadata provider gives it. A season or episode without one takes its
	// series' language. It is empty when unknown.
	OriginalLanguage string
	Trailers         []Trailer // a movie's or series' trailers on a video site, in the order shown
	Genres           []string
	Companies        []string
	Credits          []Credit             // cast in billing order, then crew
	ExternalIDs      []catalog.ExternalID // by provider, then kind
	// LockedFields are the fields an admin edited, as catalog names them.
	// Only admins get them.
	LockedFields []string
	// Versions is each version the Viewer may play, in the order
	// catalog.CompareVersions gives: untagged versions first, then by
	// edition label, and the best picture first within an edition. A
	// version with a part in a library the Viewer isn't granted is left out.
	Versions    []Version
	Extras      []WorkSummary
	Collections []Collection
	// Similar is the titles like a movie, series or book, best first, for
	// its More like this row. It is empty for other kinds and when nothing
	// is alike enough.
	Similar []WorkSummary
	// Children is how many seasons a series has, or how many episodes a
	// season has, counted as Children lists them. It is zero for other kinds.
	Children int
	// NextUp is the episode a series' primary button plays. That is the
	// episode Continue Watching shows for the series, or else its first
	// episode. It is nil for other kinds.
	NextUp *WorkSummary
	// PreviousEpisode and NextEpisode are an episode's neighbours in its
	// series' list order. The order runs across seasons, with specials last.
	// Each is zero at its end of the list.
	PreviousEpisode, NextEpisode id.ID
	// Book holds a book's own fields, and is nil for other kinds. A book's
	// authors, narrators and series are on its Summary.
	Book *Book
}

// Credit is a person's part in a work.
type Credit struct {
	Person    id.ID
	Name      string
	Role      string // actor, director, and so on
	Character string
	Photo     *Image // nil without one
}

// A work's detail page takes its summary from WorkSummary and the rest from
// the statements below. Each statement filters on the work itself, so
// nothing about a hidden work leaks.

// above is the work whose content rating and language w takes when it has
// none: a season's or episode's series.
const above = `CASE WHEN w.parent_id IS NOT NULL THEN w.root_id END`

var detail = stmt("WorkDetail", `
SELECT coalesce(w.original_title, ''), coalesce(w.overview, ''),
  coalesce(w.content_rating, (SELECT r.content_rating FROM work r WHERE r.id = `+above+`), ''),
  coalesce(w.original_language, (SELECT r.original_language FROM work r WHERE r.id = `+above+`), ''),
  coalesce(w.locked_fields, '')
FROM work w
WHERE w.id = @work
  AND `+visible)

// Trailer is a movie's or series' trailer on a video site. URL is its page there, for
// a client to open. Image is its thumbnail, or nil while it has none.
type Trailer struct {
	ID    id.ID
	Title string
	URL   string
	Image *Image
}

// trailers is a movie's or series' trailers in order, each with its thumbnail.
var trailers = stmt("Trailers", `
SELECT t.id, t.title, t.key, `+photoColumns+`
FROM work w
JOIN trailer t ON t.work_id = w.id
LEFT JOIN image i ON i.trailer_id = t.id AND i.kind = 'thumb'
WHERE w.id = @work
  AND `+visible+`
ORDER BY t.ord`)

var genres = stmt("Genres", `
SELECT g.name
FROM work w
JOIN work_genre wg ON wg.work_id = w.id
JOIN genre g ON g.id = wg.genre_id
WHERE w.id = @work
  AND `+visible+`
ORDER BY g.name`)

var companies = stmt("Companies", `
SELECT c.name
FROM work w
JOIN work_company wc ON wc.work_id = w.id
JOIN company c ON c.id = wc.company_id
WHERE w.id = @work
  AND `+visible+`
ORDER BY c.name`)

// credits is cast first in billing order, then crew by role, each with
// their photo.
var credits = stmt("Credits", `
SELECT p.id, p.name, c.role, coalesce(c.character, ''), `+photoColumns+`
FROM work w
JOIN credit c ON c.work_id = w.id
JOIN person p ON p.id = c.person_id
LEFT JOIN image i ON i.person_id = p.id AND i.kind = 'photo'
WHERE w.id = @work
  AND `+visible+`
ORDER BY c.role <> 'actor', c.role, c.ord`)

var externalIDs = stmt("ExternalIDs", `
SELECT x.provider, x.kind, x.ext_id
FROM work w
JOIN work_external_id x ON x.work_id = w.id
WHERE w.id = @work
  AND `+visible+`
ORDER BY x.provider, x.kind, x.ext_id`)

// childCount is how many seasons or episodes the work has, counted as
// Children lists them.
var childCount = stmt("ChildCount", `
SELECT count(*)
FROM work w
WHERE w.parent_id = @work AND w.kind IN ('season', 'episode')
  AND `+notHidden+`
  AND `+visible)

var extras = stmt("Extras", `
SELECT `+summaryColumns+`
FROM work w
LEFT JOIN user_state us ON us.user_id = @user AND us.work_id = w.id
WHERE w.parent_id = @work AND w.kind = 'extra'
  AND `+visible+`
ORDER BY w.extra_type, w.sort_title, w.id`)

// workCollections is the collections a matched work is in, with how many
// of their works the Viewer sees. The count's inner alias w shadows the
// outer one on purpose, so the same Viewer predicate applies to each member.
var workCollections = stmt("WorkCollections", `
SELECT `+collectionColumns+`, (
    SELECT count(*) FROM collection_work mw JOIN work w ON w.id = mw.work_id
    WHERE mw.collection_id = c.id AND NOT w.provisional
      AND `+visible+`) AS items
FROM work w
JOIN collection_work cw ON cw.work_id = w.id
JOIN collection c ON c.id = cw.collection_id
WHERE w.id = @work AND NOT w.provisional
  AND `+visible+`
ORDER BY c.sort_name, c.id`)

// upNext returns SQL for the ID of the episode @user watches next in a
// series, given as a column or a parameter.
//
// It starts from the episode the user played last, among those finished or
// played past the resume floor, so an older episode left in progress
// doesn't count. If that episode is still in progress and in a library, it
// is up next. Otherwise the next is the first unwatched episode after it in
// season order, skipping specials, among those in a library. The result is
// NULL when the user has played no episode or no episode comes after.
//
// CROSS JOIN makes SQLite read the series' episodes before the user's
// states. Episodes played together, as a multi-episode version's are, go by
// the first of them.
func upNext(series string) string {
	return `(SELECT CASE WHEN lu.resumable AND EXISTS (SELECT 1 FROM work_library ll WHERE ll.work_id = l.id) THEN l.id ELSE (
      SELECT e.id FROM work e
      WHERE e.root_id = l.root_id AND e.kind = 'episode' AND e.parent_number > 0
        AND (e.parent_number, e.number) > (l.parent_number, l.number)
        AND NOT EXISTS (SELECT 1 FROM user_state nu WHERE nu.user_id = @user AND nu.work_id = e.id AND nu.played)
        AND EXISTS (SELECT 1 FROM work_library el WHERE el.work_id = e.id)
      ORDER BY e.parent_number, e.number LIMIT 1) END
    FROM work l CROSS JOIN user_state lu ON lu.user_id = @user AND lu.work_id = l.id
    WHERE l.root_id = ` + series + ` AND l.kind = 'episode' AND (lu.played OR lu.resumable) AND lu.last_played_at IS NOT NULL
    ORDER BY lu.last_played_at DESC, l.parent_number, l.number, l.id LIMIT 1)`
}

// seriesNextUp is the episode a series' primary button plays: the episode
// up next, or else the first episode.
var seriesNextUp = stmt("SeriesNextUp", `
SELECT `+summaryColumns+`
FROM work w
LEFT JOIN user_state us ON us.user_id = @user AND us.work_id = w.id
WHERE w.id = coalesce(
    `+upNext("@series")+`,
    (SELECT e.id FROM work e
     WHERE e.root_id = @series AND e.kind = 'episode'
       AND EXISTS (SELECT 1 FROM work_library el WHERE el.work_id = e.id)
     ORDER BY e.parent_number = 0, e.parent_number, e.number LIMIT 1))
  AND `+visible)

// listed keeps the episodes w of c's series that the series' list shows.
// Those are the episodes the Viewer sees, except the later episodes of a
// multi-episode version. Children skips those, because the version shows
// in its first episode's row.
var listed = notHidden + `
      AND ` + visible

// adjacentEpisodes is an episode's previous and next episodes in its
// series' list order. The order crosses season boundaries and puts specials
// after the last season.
// Ties in numbering go by rid, the index's own order.
var adjacentEpisodes = stmt("AdjacentEpisodes", `
SELECT p.id, n.id
FROM work c
LEFT JOIN work p ON p.id = coalesce(
    (SELECT w.id FROM work w
    WHERE w.root_id = c.root_id AND w.kind = 'episode'
      AND (w.parent_number, w.number, w.rid) < (c.parent_number, c.number, c.rid) AND (c.parent_number = 0 OR w.parent_number > 0)
      AND `+listed+`
    ORDER BY w.parent_number DESC, w.number DESC, w.rid DESC LIMIT 1),
    -- the first special's previous is the last season's last episode
    (SELECT w.id FROM work w
    WHERE w.root_id = c.root_id AND w.kind = 'episode'
      AND c.parent_number = 0 AND w.parent_number > 0
      AND `+listed+`
    ORDER BY w.parent_number DESC, w.number DESC, w.rid DESC LIMIT 1))
LEFT JOIN work n ON n.id = coalesce(
    (SELECT w.id FROM work w
    WHERE w.root_id = c.root_id AND w.kind = 'episode'
      AND (w.parent_number, w.number, w.rid) > (c.parent_number, c.number, c.rid) AND (c.parent_number > 0 OR w.parent_number = 0)
      AND `+listed+`
    ORDER BY w.parent_number, w.number, w.rid LIMIT 1),
    -- the last season's last episode's next is the first special
    (SELECT w.id FROM work w
    WHERE w.root_id = c.root_id AND w.kind = 'episode'
      AND c.parent_number > 0 AND w.parent_number = 0
      AND `+listed+`
    ORDER BY w.number, w.rid LIMIT 1))
WHERE c.id = @work AND c.kind = 'episode'`)

// scanString reads a row of one text column.
func scanString(r scanner, s *string) error { return r.Scan(s) }

// Detail returns a work's detail page, read from one snapshot.
func (s *Service) Detail(ctx context.Context, v users.Viewer, work id.ID) (WorkDetail, error) {
	vw := viewerOf(v)
	args := vw.args(sql.Named("work", work))
	var d WorkDetail
	err := s.db.Read(ctx, func(tx *sql.Tx) error {
		var err error
		if d.Summary, err = summary(ctx, tx, vw, work); err != nil {
			return notFound(err)
		}
		var locked string
		if err := rowOf(ctx, tx, detail, args, &d.OriginalTitle, &d.Overview, &d.ContentRating, &d.OriginalLanguage, &locked); err != nil {
			return notFound(err)
		}
		if v.Admin() && locked != "" {
			_ = json.Unmarshal([]byte(locked), &d.LockedFields) // a list that doesn't parse locks nothing
		}
		if d.Genres, err = rowsOf(ctx, tx, genres, args, scanString); err != nil {
			return err
		}
		if d.Companies, err = rowsOf(ctx, tx, companies, args, scanString); err != nil {
			return err
		}
		d.Credits, err = rowsOf(ctx, tx, credits, args, func(r scanner, c *Credit) error {
			var p photo
			err := r.Scan(append([]any{&c.Person, &c.Name, &c.Role, &c.Character}, p.dest()...)...)
			c.Photo = p.image()
			return err
		})
		if err != nil {
			return err
		}
		d.ExternalIDs, err = rowsOf(ctx, tx, externalIDs, args, func(r scanner, x *catalog.ExternalID) error {
			return r.Scan(&x.Provider, &x.Kind, &x.ID)
		})
		if err != nil {
			return err
		}

		if d.ListIDs, err = rowsOf(ctx, tx, workLists, args, func(r scanner, x *id.ID) error { return r.Scan(x) }); err != nil {
			return err
		}
		if d.Versions, err = versions(ctx, tx, args); err != nil {
			return err
		}
		if err := covers(ctx, tx, args, d.Versions); err != nil {
			return err
		}
		if d.Summary.Kind == catalog.KindBook {
			if err := chapters(ctx, tx, args, d.Versions); err != nil {
				return err
			}
		}
		inOrder(d.Versions)
		if d.Extras, err = summaries(ctx, tx, extras, args); err != nil {
			return err
		}

		if err := byKind(ctx, tx, vw, args, &d); err != nil {
			return err
		}

		if d.Collections, err = rowsOf(ctx, tx, workCollections, args, scanCollection); err != nil {
			return err
		}
		return decorateDetail(ctx, tx, vw, &d)
	})
	if err != nil {
		return WorkDetail{}, err
	}
	return d, nil
}

// decorateDetail decorates the summaries on a work's page and gives its
// collections their artwork.
func decorateDetail(ctx context.Context, q querier, vw viewer, d *WorkDetail) error {
	head := []WorkSummary{d.Summary}
	lists := [][]WorkSummary{head, d.Extras, d.Similar}
	var next []WorkSummary
	if d.NextUp != nil {
		next = []WorkSummary{*d.NextUp}
		lists = append(lists, next)
	}
	if err := decorate(ctx, q, vw, lists...); err != nil {
		return err
	}
	d.Summary = head[0]
	if next != nil {
		*d.NextUp = next[0]
	}
	return withCollectionImages(ctx, q, vw, d.Collections)
}

// byKind reads the fields only some kinds' pages have: the child count of
// a series or season, a movie's or series' trailers, a series' next up, an episode's neighbours, a
// book's own fields, and the titles like a movie, series or book.
func byKind(ctx context.Context, tx *sql.Tx, vw viewer, args []any, d *WorkDetail) error {
	d.Similar = []WorkSummary{}
	if k := d.Summary.Kind; k == catalog.KindMovie || k == catalog.KindSeries || k == catalog.KindBook {
		var err error
		if d.Similar, err = summaries(ctx, tx, similar, args); err != nil {
			return err
		}
	}
	if k := d.Summary.Kind; k == catalog.KindSeries || k == catalog.KindSeason {
		if err := rowOf(ctx, tx, childCount, args, &d.Children); err != nil {
			return err
		}
	}
	if k := d.Summary.Kind; k == catalog.KindMovie || k == catalog.KindSeries {
		var err error
		d.Trailers, err = rowsOf(ctx, tx, trailers, args, func(r scanner, t *Trailer) error {
			var v catalog.Trailer
			var p photo
			err := r.Scan(append([]any{&t.ID, &t.Title, &v.Key}, p.dest()...)...)
			t.URL, t.Image = v.URL(), p.image()
			return err
		})
		if err != nil {
			return err
		}
	}
	switch d.Summary.Kind {
	case catalog.KindSeries:
		next, err := scanSummary(queryRow(ctx, tx, seriesNextUp, vw.args(sql.Named("series", d.Summary.ID))))
		switch {
		case errors.Is(err, sql.ErrNoRows):
		case err != nil:
			return err
		default:
			d.NextUp = &next
		}
	case catalog.KindEpisode:
		if err := rowOf(ctx, tx, adjacentEpisodes, args, &d.PreviousEpisode, &d.NextEpisode); err != nil {
			return err
		}
	case catalog.KindBook:
		var err error
		if d.Book, err = book(ctx, tx, args); err != nil {
			return err
		}
	}
	return nil
}

// seasonEpisodeCounts is how many episodes each of a series' seasons lists,
// counted the way Children lists a season's episodes.
var seasonEpisodeCounts = stmt("SeasonEpisodeCounts", `
SELECT w.parent_id, count(*) AS episodes
FROM work w
WHERE w.root_id = @series AND w.kind = 'episode'
  AND `+notHidden+`
  AND `+visible+`
GROUP BY w.parent_id`)

// workKind reads a work's kind if the Viewer sees it.
var workKind = stmt("WorkKind", `
SELECT w.kind
FROM work w
WHERE w.id = @work
  AND `+visible)

// children is a series' seasons or a season's episodes, specials last,
// each with its synopsis.
var children = stmt("Children", `
SELECT `+summaryColumns+`, coalesce(w.overview, '')
FROM work w
LEFT JOIN user_state us ON us.user_id = @user AND us.work_id = w.id
WHERE w.parent_id = @parent AND w.kind IN ('season', 'episode')
  AND `+notHidden+`
  AND `+visible+`
ORDER BY w.kind = 'season' AND coalesce(w.number, 0) = 0, coalesce(w.number, 0), w.id`)

// Children returns all of a series' seasons or a season's episodes, in
// order with specials last. They aren't paged, because one parent has a
// bounded number of children. Any other work has no children. An episode
// that a multi-episode version covers after its first episode is part of
// the first episode's summary, not listed on its own.
func (s *Service) Children(ctx context.Context, v users.Viewer, parent id.ID) ([]WorkSummary, error) {
	vw := viewerOf(v)
	var items []WorkSummary
	err := s.db.Read(ctx, func(tx *sql.Tx) error {
		var kind catalog.WorkKind
		if err := rowOf(ctx, tx, workKind, vw.args(sql.Named("work", parent)), &kind); err != nil {
			return notFound(err)
		}
		// A season's episodes carry their synopses.
		items = []WorkSummary{}
		err := each(ctx, tx, children, vw.args(sql.Named("parent", parent)), func(r scanner) error {
			var overview string
			c, err := scanSummary(r, &overview)
			if err != nil {
				return err
			}
			if kind == catalog.KindSeason {
				c.Overview = overview
			}
			items = append(items, c)
			return nil
		})
		if err != nil {
			return err
		}
		if kind == catalog.KindSeries {
			if err := withEpisodeCounts(ctx, tx, vw, parent, items); err != nil {
				return err
			}
		}
		return decorate(ctx, tx, vw, items)
	})
	if err != nil {
		return nil, err
	}
	return items, nil
}

// withEpisodeCounts gives a series' seasons how many episodes each lists.
func withEpisodeCounts(ctx context.Context, tx *sql.Tx, vw viewer, series id.ID, seasons []WorkSummary) error {
	type count struct {
		season id.ID
		n      int
	}
	counts, err := rowsOf(ctx, tx, seasonEpisodeCounts, vw.args(sql.Named("series", series)), func(r scanner, c *count) error {
		return r.Scan(&c.season, &c.n)
	})
	for _, c := range counts {
		if i := slices.IndexFunc(seasons, func(s WorkSummary) bool { return s.ID == c.season }); i >= 0 {
			seasons[i].Episodes = c.n
		}
	}
	return err
}
