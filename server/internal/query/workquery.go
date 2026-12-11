package query

import (
	"cmp"
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"hash/fnv"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/mmcdole/kivo/internal/catalog"
	"github.com/mmcdole/kivo/internal/id"
	"github.com/mmcdole/kivo/internal/users"
	"github.com/mmcdole/kivo/internal/workquery"
)

// seedOf makes the random order of an unsaved query the same all UTC day.
func seedOf(q workquery.Query, now time.Time) string {
	b, _ := json.Marshal(q)
	h := fnv.New32a()
	h.Write(b)
	return fmt.Sprintf("%d/%d", h.Sum32(), now.UTC().Unix()/86400)
}

// listSeed makes a saved list's random order the same all UTC day.
func listSeed(list id.ID, now time.Time) string {
	return fmt.Sprintf("%s/%d", list, now.UTC().Unix()/86400)
}

// Scope is where a read looks for a query's works.
type Scope struct {
	// Library is the one library to read, or zero for every library that
	// holds the query's kinds.
	Library   id.ID
	Unmatched bool // only the works not yet matched
}

// QueryWorks runs a query as the Viewer. An invalid query returns an
// *workquery.InvalidError saying what's wrong. The first page, at offset 0, has
// the Total; a later page's Total is 0.
//
// A read of one library is the library's grid when the query's kinds are
// those of its top-level works: its first page has the Letters when the
// query sorts by title first, A to Z. A library the Viewer doesn't see is
// ErrNotFound.
func (s *Service) QueryWorks(ctx context.Context, v users.Viewer, q workquery.Query, in Scope, o GridOptions) (GridPage[WorkSummary], error) {
	return s.queryWorksAt(ctx, v, q, in, o, time.Now())
}

func (s *Service) queryWorksAt(ctx context.Context, v users.Viewer, q workquery.Query, in Scope, o GridOptions, now time.Time) (GridPage[WorkSummary], error) {
	if problems := q.Validate(); len(problems) > 0 {
		return GridPage[WorkSummary]{}, &workquery.InvalidError{Problems: problems}
	}
	rd := reading{library: in.Library, unmatched: in.Unmatched, letters: !in.Library.IsZero() && titled(q)}
	return s.runQuery(ctx, viewerOf(v), q, seedOf(q, now), nil, rd, o, now)
}

// titled reports whether q's works are in the order of their sort titles,
// A to Z, which the letters' starts are in.
func titled(q workquery.Query) bool {
	return len(q.Sort) == 0 || q.Sort[0].Field == "title" && q.Sort[0].Direction != "desc"
}

// runQuery reads a page of a valid query, from one snapshot. A read of a
// library the Viewer doesn't see is ErrNotFound.
func (s *Service) runQuery(ctx context.Context, vw viewer, q workquery.Query, seed string, only []catalog.WorkKind, rd reading, o GridOptions, now time.Time) (GridPage[WorkSummary], error) {
	limit, err := o.limit()
	if err != nil {
		return GridPage[WorkSummary]{}, err
	}
	var out GridPage[WorkSummary]
	err = s.db.Read(ctx, func(tx *sql.Tx) error {
		if !rd.library.IsZero() {
			if err := library(ctx, tx, vw, rd.library); err != nil {
				return notFound(err)
			}
		}
		items, total, letters, err := readQuery(ctx, tx, vw, q, seed, only, rd, o.Offset, limit, now)
		if err != nil {
			return err
		}
		if rd.unmatched {
			if err := withPath(ctx, tx, vw, rd.library, items); err != nil {
				return err
			}
		}
		out, err = summaryPage(ctx, tx, vw, items, total, letters)
		return err
	})
	if err != nil {
		return GridPage[WorkSummary]{}, err
	}
	return out, nil
}

// readQuery reads the page of a valid query's works at offset. The first
// page, at offset 0, counts the query's works in the statement that reads
// it, and has the letters the read asks for. A later page doesn't count:
// its total is 0, and it has no letters.
func readQuery(ctx context.Context, tx *sql.Tx, vw viewer, q workquery.Query, seed string, only []catalog.WorkKind, rd reading,
	offset, limit int, now time.Time) (items []WorkSummary, total int, letters []Letter, err error) {
	c := compile(q, vw, now, seed, only, rd)
	args := append(c.args, sql.Named("limit", limit), sql.Named("offset", offset))
	if offset == 0 {
		return countedSummaries(ctx, tx, statement{sql: c.counted}, args, rd.letters)
	}
	items, err = summaries(ctx, tx, statement{sql: c.page}, args)
	return items, 0, nil, err
}

// countedSummaries runs a compiled query's counted statement and returns
// its summaries and its count, 0 when it has no rows. With letters, it
// returns where each letter starts, which is nowhere when it has no rows.
func countedSummaries(ctx context.Context, q querier, st statement, args []any, letters bool) ([]WorkSummary, int, []Letter, error) {
	total := 0
	var counts sql.NullString
	more := []any{&total}
	if letters {
		more = append(more, &counts)
	}
	out, err := rowsOf(ctx, q, st, args, func(r scanner, c *WorkSummary) (err error) {
		*c, err = scanSummary(r, more...)
		return err
	})
	if err != nil || !letters {
		return out, total, nil, err
	}
	// The rail's rows are each a character and how many works start with
	// it. In the characters' order they are in the works' order, because
	// UTF-8 sorts by code point.
	var rows [][2]int64
	if counts.Valid {
		if err := json.Unmarshal([]byte(counts.String), &rows); err != nil {
			return nil, 0, nil, err
		}
	}
	slices.SortFunc(rows, func(a, b [2]int64) int { return cmp.Compare(a[0], b[0]) })
	byLetter := make([]letterCount, len(rows))
	for i, r := range rows {
		byLetter[i] = letterCount{Initial: r[0], N: r[1]}
	}
	starts, _ := railLetters(byLetter)
	return out, total, starts, nil
}

// pathsOf reads, for each of a set of works, the first file by path of the
// work or its descendants in @library, or in any visible library when
// @any_library is true.
var pathsOf = stmt("PathsOf", `
SELECT w.id, coalesce(r.path, ''), coalesce(f.rel_path, '')
FROM json_each(@works) j
JOIN work w ON w.id = unhex(j.value)
LEFT JOIN media_file f ON f.id = (
  -- CROSS JOIN reads the work's tree first, not the library's files.
  SELECT df.id FROM work d
  CROSS JOIN media_version_work dv ON dv.work_id = d.id
  CROSS JOIN media_file df ON df.version_id = dv.version_id
  CROSS JOIN library_folder dr ON dr.id = df.folder_id
  CROSS JOIN library l ON l.id = dr.library_id
  WHERE d.root_id = w.id AND l.deleting_at IS NULL
    AND (@any_library OR dr.library_id = @library)
    AND `+libraryVisible+`
  ORDER BY dr.path, df.rel_path LIMIT 1)
LEFT JOIN library_folder r ON r.id = f.folder_id
WHERE `+visible)

// withPath sets each summary's Path to what it was parsed from, in one
// statement for the page.
func withPath(ctx context.Context, q querier, vw viewer, lib id.ID, items []WorkSummary) error {
	if len(items) == 0 {
		return nil
	}
	works := make([]id.ID, len(items))
	for i, c := range items {
		works[i] = c.ID
	}
	type row struct {
		work        id.ID
		folder, rel string
	}
	rows, err := rowsOf(ctx, q, pathsOf, vw.args(
		sql.Named("works", id.Set(works...)),
		sql.Named("library", lib),
		sql.Named("any_library", lib.IsZero()),
	), func(r scanner, x *row) error {
		return r.Scan(&x.work, &x.folder, &x.rel)
	})
	if err != nil {
		return err
	}
	byWork := make(map[id.ID]row, len(rows))
	for _, r := range rows {
		byWork[r.work] = r
	}
	for i := range items {
		if r, ok := byWork[items[i].ID]; ok {
			items[i].Path = parsedFrom(items[i].Kind, r.folder, r.rel)
		}
	}
	return nil
}

// parsedFrom returns what an unmatched work was parsed from. For a series,
// that is its top folder under the library folder. For a book, it is the
// book's folder. Otherwise it is the file itself. It is empty for a work
// with no file.
func parsedFrom(kind catalog.WorkKind, folder, rel string) string {
	if rel == "" {
		return ""
	}
	dir := path.Dir(rel)
	switch {
	case dir == ".":
	case kind == catalog.KindSeries:
		rel, _, _ = strings.Cut(rel, "/")
	case kind == catalog.KindBook:
		rel = dir
	}
	return filepath.Join(folder, rel)
}
