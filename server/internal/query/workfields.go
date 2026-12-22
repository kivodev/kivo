package query

import (
	"context"
	"database/sql"
	"fmt"
	"slices"
	"strings"

	"github.com/mmcdole/kivo/internal/catalog"
	"github.com/mmcdole/kivo/internal/id"
	"github.com/mmcdole/kivo/internal/store"
	"github.com/mmcdole/kivo/internal/users"
	"github.com/mmcdole/kivo/internal/workquery"
)

// fieldDef is a field with what compiling it needs. A scalar field reads
// expr, NULL when unset; a set field reads rows of from joined by on, each
// row's value in value; bits fields read a mask column of work_library. A
// sortable field orders by sort.
//
// A field of a series that its seasons and episodes share, such as its
// genres, joins on w.root_id, which is a root work's own ID.
type fieldDef struct {
	workquery.Field
	expr  string
	sort  string
	from  string
	on    string
	value string

	bits   map[string]int64
	column string

	ms      bool   // expr is in epoch milliseconds, which a rule compares as its UTC day
	state   bool   // expr or sort reads the user's state us
	inherit string // what a season or episode with no expr takes: its series', read from the root r
	rolled  bool   // a series' or season's expr and sort are pl.at, rolled up in played
	// indexed is the work_library column the field sorts by, when an index
	// in sortIndexes holds a library's root works in the sort's order.
	indexed string

	stmt *fieldValues // reads the field's values, for fields whose values the works have
}

// sortIndexes are the indexes that hold a library's root works in a sort's
// order, by the work_library column they order: by that column, in its
// field's default direction, then by sort title and ID. Each holds is_root
// too, so a read of the root rows that names no other column of
// work_library takes them from the index alone.
var sortIndexes = map[string]string{
	"sort_title":    "work_library_title",
	"added_at":      "work_library_added",
	"release_key":   "work_library_release",
	"rating_sort":   "work_library_rating",
	"runtime_sort":  "work_library_runtime",
	"creator_sort":  "work_library_creator",
	"last_added_at": "work_library_last_added",
}

// creditOf is the work to read a role's credits from: a season's or
// episode's own, or else its series'.
func creditOf(role string) string {
	return `x.work_id = CASE WHEN w.parent_id IS NOT NULL AND NOT EXISTS (
      SELECT 1 FROM credit own WHERE own.work_id = w.id AND own.role = '` + role + `') THEN w.root_id ELSE w.id END
    AND x.role = '` + role + `'`
}

// dayOf renders an epoch-milliseconds expression as a UTC day.
func dayOf(ms string) string { return "date(" + ms + " / 1000, 'unixepoch')" }

// played is the user's last play of each series and season among kinds,
// which have no state of their own: a series' is the latest of the works
// under it and itself, a season's of the works in it. A work is never both
// a root and a parent under one, so each has one row.
func played(kinds []catalog.WorkKind) string {
	var parts []string
	if slices.Contains(kinds, catalog.KindSeries) {
		parts = append(parts, `SELECT pw.root_id, max(pu.last_played_at)
  FROM user_state pu CROSS JOIN work pw ON pw.id = pu.work_id
  WHERE pu.user_id = @user AND pu.last_played_at IS NOT NULL
  GROUP BY pw.root_id`)
	}
	if slices.Contains(kinds, catalog.KindSeason) {
		parts = append(parts, `SELECT pw.parent_id, max(pu.last_played_at)
  FROM user_state pu CROSS JOIN work pw ON pw.id = pu.work_id
  WHERE pu.user_id = @user AND pu.last_played_at IS NOT NULL AND pw.parent_id <> pw.root_id
  GROUP BY pw.parent_id`)
	}
	return "played (work, at) AS MATERIALIZED (\n  " + strings.Join(parts, "\n  UNION ALL\n  ") + "\n)"
}

// unplayedEpisodes is the rest of a SELECT ... FROM over the episodes e the
// user hasn't played, those with column pointing at w and in a library the
// Viewer is granted. A series or season with none is played.
func unplayedEpisodes(column string) string {
	return `work e WHERE ` + column + ` = w.id AND e.kind = 'episode'
      AND EXISTS (SELECT 1 FROM work_library el WHERE el.work_id = e.id AND ` + catalog.Granted("el.library_id") + `)
      AND NOT EXISTS (SELECT 1 FROM user_state eu WHERE eu.user_id = @user AND eu.work_id = e.id AND eu.played)`
}

// rollupPlayState is a series' or season's play state from its episodes,
// those with column pointing at w: played when the user has played every
// one in a library the Viewer is granted, and in progress when the user
// has played or started any. The works with one played or started are read
// once for the statement, from the user's states.
func rollupPlayState(column string) string {
	return `CASE
      WHEN NOT EXISTS (SELECT 1 FROM ` + unplayedEpisodes(column) + `)
        THEN 'played'
      WHEN w.id IN (SELECT ` + column + ` FROM user_state eu CROSS JOIN work e ON e.id = eu.work_id
        WHERE eu.user_id = @user AND (eu.played OR eu.resumable) AND e.kind = 'episode')
        THEN 'inProgress'
      ELSE 'unplayed' END`
}

// playState is the user's state: a series' and season's roll up their
// episodes; no state means unplayed.
var playState = `CASE w.kind WHEN 'series' THEN ` + rollupPlayState("e.root_id") + `
    WHEN 'season' THEN ` + rollupPlayState("e.parent_id") + `
    ELSE coalesce(CASE WHEN us.played THEN 'played' WHEN us.resumable THEN 'inProgress' END, 'unplayed') END`

// fieldValues are the statements that read a field's values: every one the
// Viewer sees, at most valuesLimit of them, and those of one library's
// top-level works, @library's. A field whose values aren't works' has no
// library statement, and reads all in a library too. A field a rule takes
// no chosen values of has no all statement, and has values in a library
// alone.
type fieldValues struct {
	all, library *statement
}

// valuesLimit caps a search of a field's values in every library.
const valuesLimit = "100"

// workValues is the values statements of a field whose values come from
// works w. sql selects each value and its name, with {works} after the
// join of w, {seen} for the works to read and {limit} at its end.
func workValues(name, sql string) *fieldValues {
	all := stmt("Values"+name, strings.NewReplacer("{works}", "", "{seen}", visible+` AND (@kinds IS NULL OR w.kind IN (SELECT value FROM json_each(@kinds)))`, "{limit}", "\nLIMIT "+valuesLimit).Replace(sql))
	return &fieldValues{all: &all, library: libraryValuesOf(name, sql)}
}

// libraryValuesOf is workValues' statement for one library.
func libraryValuesOf(name, sql string) *statement {
	st := stmt("LibraryValues"+name, strings.NewReplacer(
		"{works}", "\nJOIN work_library wl ON wl.work_id = w.id", "{seen}", libraryWorks, "{limit}", "").Replace(sql))
	return &st
}

// allValues is the values statement of a field whose values aren't
// works'.
func allValues(name, sql string) *fieldValues {
	all := stmt(name, sql)
	return &fieldValues{all: &all}
}

// nameValues is the values statements for a field stored by name.
func nameValues(name, table, workTable, key string) *fieldValues {
	return workValues(name, `
SELECT DISTINCT n.name, n.name
FROM `+table+` n
JOIN `+workTable+` x ON x.`+key+` = n.id
JOIN work w ON w.id = x.work_id{works}
WHERE (@q IS NULL OR instr(fold(n.name), @q) > 0)
  AND (@names IS NULL OR n.name IN (SELECT value FROM json_each(@names)))
  AND {seen}
ORDER BY n.name{limit}`)
}

// personValues is the values statements for a person field.
func personValues(name, role string) *fieldValues {
	return workValues(name, `
SELECT DISTINCT p.id, p.name
FROM person p
JOIN credit x ON x.person_id = p.id AND x.role = '`+role+`'
JOIN work w ON w.id = x.work_id{works}
WHERE (@q IS NULL OR instr(fold(p.name), @q) > 0)
  AND (@ids IS NULL OR p.id IN (SELECT unhex(value) FROM json_each(@ids)))
  AND {seen}
ORDER BY p.name{limit}`)
}

func tagKeys(values []string) []string {
	keys := make([]string, len(values))
	for i, v := range values {
		keys[i] = strings.ToLower(v)
	}
	return keys
}

var (
	tagValues = workValues("Tag", `
SELECT tag_key(n.name), min(n.name)
FROM tag n
JOIN work_tag x ON x.tag_id=n.id
JOIN work w ON w.id=x.work_id{works}
WHERE (@q IS NULL OR instr(fold(n.name), @q)>0)
  AND (@names IS NULL OR tag_key(n.name) IN (SELECT value FROM json_each(@names)))
  AND {seen}
GROUP BY tag_key(n.name)
ORDER BY tag_key(n.name){limit}`)
	collectionValues = workValues("Collection", `
SELECT DISTINCT c.id, c.name
FROM collection c
JOIN collection_work x ON x.collection_id = c.id
JOIN work w ON w.id = x.work_id{works}
WHERE (@q IS NULL OR instr(fold(c.name), @q) > 0)
  AND (@ids IS NULL OR c.id IN (SELECT unhex(value) FROM json_each(@ids)))
  AND {seen}
ORDER BY c.name{limit}`)
	bookSeriesValues = workValues("BookSeries", `
SELECT DISTINCT s.id, s.name
FROM book_series s
JOIN book_series_book x ON x.series_id = s.id
JOIN work w ON w.id = x.work_id{works}
WHERE (@q IS NULL OR instr(fold(s.name), @q) > 0)
  AND (@ids IS NULL OR s.id IN (SELECT unhex(value) FROM json_each(@ids)))
  AND {seen}
ORDER BY s.name{limit}`)
	rootWorkValues = workValues("RootWork", `
SELECT w.id, w.title
FROM work w{works}
WHERE w.parent_id IS NULL AND NOT w.provisional
  AND (@q IS NULL OR instr(fold(w.title), @q) > 0)
  AND (@ids IS NULL OR w.id IN (SELECT unhex(value) FROM json_each(@ids)))
  AND {seen}
ORDER BY w.sort_title{limit}`)
	// The years a library's works were released in, oldest first.
	yearValues = &fieldValues{library: libraryValuesOf("Year", `
SELECT cast(w.year AS TEXT), cast(w.year AS TEXT)
FROM work w{works}
WHERE w.year IS NOT NULL
  AND (@q IS NULL OR instr(cast(w.year AS TEXT), @q) > 0)
  AND (@names IS NULL OR cast(w.year AS TEXT) IN (SELECT value FROM json_each(@names)))
  AND {seen}
GROUP BY w.year
ORDER BY w.year{limit}`)}
	// The content ratings, youngest first by the age each one means.
	contentRatingValues = workValues("ContentRating", `
SELECT w.content_rating, w.content_rating
FROM work w{works}
WHERE w.content_rating IS NOT NULL
  AND (@q IS NULL OR instr(fold(w.content_rating), @q) > 0)
  AND (@names IS NULL OR w.content_rating IN (SELECT value FROM json_each(@names)))
  AND {seen}
GROUP BY w.content_rating
ORDER BY min(w.content_rating_age), w.content_rating{limit}`)
	libraryValues = allValues("ValuesLibrary", `
SELECT l.id, l.name
FROM library l
WHERE l.deleting_at IS NULL
  AND (@kinds IS NULL OR l.kind IN (SELECT value FROM json_each(@kinds)))
  AND (@q IS NULL OR instr(fold(l.name), @q) > 0)
  AND (@ids IS NULL OR l.id IN (SELECT unhex(value) FROM json_each(@ids)))
  AND `+libraryVisible+`
ORDER BY l.name
LIMIT `+valuesLimit)
	listValues = allValues("ValuesInList", `
-- viewer-filter: user
SELECT l.id, l.name
FROM list l
WHERE l.user_id = @user AND l.query IS NULL
  AND (@q IS NULL OR instr(fold(l.name), @q) > 0)
  AND (@ids IS NULL OR l.id IN (SELECT unhex(value) FROM json_each(@ids)))
ORDER BY l.built_in DESC, l.name COLLATE NOCASE
LIMIT `+valuesLimit)
	// libraryVideo lists the resolution and dynamic range bit sets of a
	// library's top-level works.
	libraryVideo = stmt("LibraryValuesVideo", `
SELECT DISTINCT wl.resolutions, wl.dynamic_ranges
FROM work_library wl
JOIN work w ON w.id = wl.work_id
WHERE `+libraryWorks)
)

// Resolutions and ranges are stored as bit sets in work_library, a bit for
// each a work's versions have. The work_browse_keys view sets the bits.
var (
	resolutionBits = map[workquery.Resolution]int64{workquery.ResolutionSD: 1, workquery.Resolution720p: 2, workquery.Resolution1080p: 4, workquery.Resolution4K: 8}
	rangeBits      = map[workquery.Range]int64{workquery.HDR: 1, workquery.DolbyVision: 2}
)

// named is a bit set's bits by their values' names, as a rule gives them.
func named[V ~string](bits map[V]int64) map[string]int64 {
	out := make(map[string]int64, len(bits))
	for v, bit := range bits {
		out[string(v)] = bit
	}
	return out
}

// Manual lists also accept extras, which smart lists cannot select.
var listKinds = append(workquery.Kinds(), catalog.KindExtra)

// fieldsByKey binds each query field to its SQL implementation.
var fieldsByKey = func() map[string]*fieldDef {
	bindings := map[string]*fieldDef{
		"genre": {from: "work_genre x JOIN genre n ON n.id = x.genre_id", on: "x.work_id = w.root_id", value: "n.name",
			stmt: nameValues("Genre", "genre", "work_genre", "genre_id")},
		"year":          {expr: "nullif(wl.year, 0)", sort: "nullif(wl.year, 0)", stmt: yearValues},
		"playState":     {expr: playState, state: true},
		"rating":        {expr: "CASE WHEN w.community_votes IS NOT NULL THEN w.community_rating END", sort: "nullif(wl.rating_sort, -1)", indexed: "rating_sort"},
		"releaseDate":   {expr: "nullif(wl.release_key, '')", sort: "nullif(wl.release_key, '')", indexed: "release_key"},
		"addedAt":       {expr: "wl.added_at", ms: true, sort: "wl.added_at", indexed: "added_at"},
		"actor":         {from: "credit x", on: creditOf("actor"), value: "x.person_id", stmt: personValues("Actor", "actor")},
		"director":      {from: "credit x", on: creditOf("director"), value: "x.person_id", stmt: personValues("Director", "director")},
		"library":       {expr: "wl.library_id", stmt: libraryValues},
		"contentRating": {expr: "w.content_rating", inherit: "r.content_rating", stmt: contentRatingValues},
		"tag":           {from: "work_tag x JOIN tag n ON n.id = x.tag_id", on: "x.work_id = w.root_id", value: "tag_key(n.name)", stmt: tagValues},
		"company": {from: "work_company x JOIN company n ON n.id = x.company_id", on: "x.work_id = w.root_id", value: "n.name",
			stmt: nameValues("Company", "company", "work_company", "company_id")},
		"resolution":   {bits: named(resolutionBits), column: "resolutions"},
		"dynamicRange": {bits: named(rangeBits), column: "dynamic_ranges"},
		"collection":   {from: "collection_work x", on: "x.work_id = w.id", value: "x.collection_id", stmt: collectionValues},
		"bookSeries":   {from: "book_series_book x", on: "x.work_id = w.id", value: "x.series_id", stmt: bookSeriesValues},
		"inList":       {from: "list_work x JOIN list xl ON xl.id = x.list_id", on: "x.work_id = w.id AND xl.user_id = @user", value: "x.list_id", stmt: listValues},
		"rootWork":     {from: "work x", on: "x.id = w.root_id", value: "x.id", stmt: rootWorkValues},
		"author": {from: "credit x", on: "x.work_id = w.id AND x.role = 'author'", value: "x.person_id", stmt: personValues("Author", "author"),
			sort: "wl.creator_sort", indexed: "creator_sort"},
		"narrator":           {from: "credit x", on: "x.work_id = w.id AND x.role = 'narrator'", value: "x.person_id", stmt: personValues("Narrator", "narrator")},
		"runtimeMs":          {expr: "nullif(wl.runtime_sort, 9223372036854775807)", sort: "nullif(wl.runtime_sort, 9223372036854775807)", indexed: "runtime_sort"},
		"lastEpisodeAddedAt": {expr: "nullif(wl.last_added_at, 0)", ms: true, sort: "nullif(wl.last_added_at, 0)", indexed: "last_added_at"},
		"lastPlayedAt":       {expr: "us.last_played_at", ms: true, sort: "us.last_played_at", state: true, rolled: true},
		"title":              {expr: "w.title", sort: "wl.sort_title", indexed: "sort_title"},
	}
	for _, f := range workquery.Fields() {
		binding := bindings[f.Key]
		if binding == nil {
			panic("missing SQL for work query field " + f.Key)
		}
		binding.Field = f
	}
	return bindings
}()

// The sort keys of a manual list's own orders.
const (
	sortListPosition = "listPosition"
	sortListAddedAt  = "listAddedAt"
)

// listSorts are the orders a manual list has of its own: the place the
// user gave each work, and when each was added to it. They sort by the
// list's row of the work, lw, which only a read of one list has (see
// reading.list), so they are apart from the registry: no rule names them,
// Validate refuses them in a query's sort, and the catalog doesn't list
// them.
var listSorts = map[string]*fieldDef{
	sortListPosition: {Field: workquery.Field{Key: sortListPosition, DefaultDirection: "asc"}, sort: "lw.position"},
	sortListAddedAt:  {Field: workquery.Field{Key: sortListAddedAt, DefaultDirection: "desc"}, sort: "lw.added_at"},
}

// FieldValues returns a field's values the Viewer can see: those matching
// q, or with ids those values' names. With a library, they are the values
// that its top-level works have, all of them: what its grid's filters
// offer. A field with no values to choose returns none; an unknown field,
// or a library the Viewer doesn't see, returns ErrNotFound.
func (s *Service) FieldValues(ctx context.Context, v users.Viewer, field string, lib id.ID, q string, ids []string, kinds ...catalog.WorkKind) ([]workquery.FieldValue, error) {
	f, ok := fieldsByKey[field]
	if !ok {
		return nil, ErrNotFound
	}
	for _, kind := range kinds {
		if !slices.Contains(workquery.Kinds(), kind) {
			return nil, invalid("kinds", "invalid", string(kind))
		}
	}
	// Series metadata also supplies the rules on its seasons and episodes.
	switch field {
	case "genre", "tag", "company", "actor", "director", "rootWork", "contentRating":
		if slices.Contains(kinds, catalog.KindSeason) || slices.Contains(kinds, catalog.KindEpisode) {
			kinds = append(slices.Clone(kinds), catalog.KindSeries)
		}
	}
	if field == "tag" {
		ids = tagKeys(ids)
	}
	vw := viewerOf(v)
	args, err := f.valueArgs(vw, lib, q, ids)
	if err != nil {
		return nil, err
	}
	if field == "library" {
		var libraries []catalog.LibraryKind
		for _, k := range kinds {
			libraries = append(libraries, libraryOf[k])
		}
		args = append(args, sql.Named("kinds", set(libraries)))
	} else {
		args = append(args, sql.Named("kinds", set(kinds)))
	}
	var out []workquery.FieldValue
	err = s.db.Read(ctx, func(tx *sql.Tx) error {
		if !lib.IsZero() {
			if err := library(ctx, tx, vw, lib); err != nil {
				return notFound(err)
			}
		}
		out, err = f.values(ctx, tx, lib, q, ids, args)
		return err
	})
	return out, err
}

// valueArgs is the arguments of f's values statements: the search q
// folded, the library, and ids as the names or the IDs they are.
func (f *fieldDef) valueArgs(vw viewer, lib id.ID, q string, ids []string) ([]any, error) {
	var search any
	if q != "" {
		search = store.Fold(q)
	}
	args := vw.args(sql.Named("q", search), sql.Named("library", lib))
	if !f.IDs {
		return append(args, sql.Named("names", set(ids))), nil
	}
	parsed := make([]id.ID, 0, len(ids))
	for _, raw := range ids {
		u, err := id.Parse(raw)
		if err != nil {
			return nil, invalid("ids", "invalid", fmt.Sprintf("id %q", raw))
		}
		parsed = append(parsed, u)
	}
	var picked any
	if len(parsed) > 0 {
		picked = id.Set(parsed...)
	}
	return append(args, sql.Named("ids", picked)), nil
}

// values reads f's values with args: its fixed ones, those of them lib's
// works have for a bits field, or its statement's.
func (f *fieldDef) values(ctx context.Context, tx querier, lib id.ID, q string, ids []string, args []any) ([]workquery.FieldValue, error) {
	if f.stmt == nil {
		inline := f.Inline
		if f.bits != nil && !lib.IsZero() {
			var err error
			if inline, err = f.present(ctx, tx, args); err != nil {
				return nil, err
			}
		}
		return inlineValues(inline, q, ids), nil
	}
	st := f.stmt.all
	if !lib.IsZero() && f.stmt.library != nil {
		st = f.stmt.library
	}
	if st == nil {
		return nil, nil
	}
	return rowsOf(ctx, tx, *st, args, func(r scanner, fv *workquery.FieldValue) error {
		if !f.IDs {
			return r.Scan(&fv.Value, &fv.Name)
		}
		var u id.ID
		err := r.Scan(&u, &fv.Name)
		fv.Value = u.String()
		return err
	})
}

// present is the values of a bits field that @library's top-level works
// have, in the field's own order.
func (f *fieldDef) present(ctx context.Context, q querier, args []any) ([]workquery.FieldValue, error) {
	var has int64
	err := each(ctx, q, libraryVideo, args, func(r scanner) error {
		var resolutions, ranges int64
		err := r.Scan(&resolutions, &ranges)
		if f.column == "resolutions" {
			has |= resolutions
		} else {
			has |= ranges
		}
		return err
	})
	var out []workquery.FieldValue
	for _, v := range f.Inline {
		if has&f.bits[v.Value] != 0 {
			out = append(out, v)
		}
	}
	return out, err
}

// inlineValues filters a field's fixed values by q or ids.
func inlineValues(values []workquery.FieldValue, q string, ids []string) []workquery.FieldValue {
	if len(values) == 0 {
		return nil
	}
	out := make([]workquery.FieldValue, 0, len(values))
	key := store.Fold(q)
	for _, v := range values {
		switch {
		case len(ids) > 0:
			for _, want := range ids {
				if v.Value == want {
					out = append(out, v)
				}
			}
		case key == "" || strings.Contains(store.Fold(v.Name), key):
			out = append(out, v)
		}
	}
	return out
}
