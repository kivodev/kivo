package query

import (
	"context"
	"database/sql"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/mmcdole/kivo/internal/catalog"
	"github.com/mmcdole/kivo/internal/id"
	"github.com/mmcdole/kivo/internal/store"
)

// compiler builds one statement's WHERE clause and order, with their
// parameters, and notes what they read besides each work and its
// work_library row.
type compiler struct {
	params []any
	now    time.Time
	seed   string

	nested bool // the works include seasons, episodes or extras, so each one's root r is read
	list   bool // the works are a list's, so the order may be one of listSorts
	rolls  bool // the works include series or seasons
	state  bool // a rule or the order reads the user's state us
	played bool // a rule or the order reads played pl
}

// reading is what a read asks of a query beyond the query itself: where to
// look for its works, and what to say of them besides.
type reading struct {
	// library is the one library to read, which the Viewer must be granted
	// like any other, or zero for every library that holds the query's
	// kinds.
	library id.ID
	// list is the one manual list to read, or zero: the query selects from
	// the works in it, if it is the user's, and may sort by listSorts.
	list      id.ID
	unmatched bool // only the works not yet matched
	letters   bool // counted also counts the works by first character
}

// compiled is a compiled statement and its bound parameters; it also takes
// @limit and @offset.
type compiled struct {
	sql  string
	args []any
}

// compile turns a valid query into SQL. It is the only way a WorkQuery
// becomes a statement: the SQL always carries the Viewer predicate, before
// any cap or page is cut, and values go in as bound parameters. seed fixes
// a random sort's order, and only narrows the query to those kinds, after
// any cap, when it's set.
//
// When counted is true, the statement reads each work's summary columns
// followed by how many works the query selects, and then for a read that
// asks for letters how many start with each character: a page with no works
// has no row to carry them, so it is for the first page, where no works
// means none selected. When counted is false, it reads a page of works
// alone.
//
// A statement selects in matched the ID of each work the query selects,
// with the columns its order reads, and joins the user's state there only
// when a rule or the order reads it. It cuts the page from those, and
// builds summaries for the page's works alone.
//
// A statement reads every work the query selects and sorts them, but for a
// read of one library in an order a page can be read in (see ordered).
// There it reads no further than the page's end: through the order's
// index, or for an order of the user's own, first the works that have a
// key, from the user's rows, and then the rest by title. Its counted
// statement counts the works in a pass of its own, unless the query has a
// cap.
//
// A read of a list in its custom order also reads no further than the
// page's end, through the index of the list's places, sorting only works
// left at one place.
func compile(q WorkQuery, vw viewer, now time.Time, seed string, only []catalog.WorkKind, rd reading, counted bool) compiled {
	kinds := narrowed(q, only)
	_, _, nested := scope(kinds, !rd.list.IsZero())
	c := &compiler{now: now, seed: seed, nested: nested, list: !rd.list.IsZero(),
		rolls: slices.Contains(kinds, catalog.KindSeries) || slices.Contains(kinds, catalog.KindSeason)}
	where := ""
	if q.Where != nil {
		where = "\n  AND " + c.group(*q.Where)
	}
	rules := *c // reads what the rules read, and not what only the order does
	columns, by := c.order(q)
	limit := ""
	if q.MaxWorks != nil {
		limit = "\nLIMIT " + c.bind(*q.MaxWorks)
	}
	with := "WITH "
	if c.played {
		with += played(kinds) + ",\n"
	}
	args := vw.args(append(c.params, sql.Named("only", set(only)), sql.Named("library", rd.library), sql.Named("list", rd.list))...)

	// selected selects the works with cols, reading work_library as
	// matching does from, and keeping those that also pass and.
	selected := func(from, cols, and string) string {
		return "SELECT wl.work_id AS id, w.kind AS kind, " + cols + c.matching(kinds, rd, from) + where + and
	}
	// capped cuts selected works in the order orderBy at the query's cap.
	capped := func(works, orderBy string) string {
		if limit == "" {
			return works
		}
		works += "\nORDER BY " + orderBy + limit
		if len(only) > 0 {
			works = "SELECT * FROM (\n" + works + "\n) WHERE kind IN (SELECT value FROM json_each(@only))"
		}
		return works
	}
	// emit cuts its page from matched in the order orderBy. It counts the
	// works of countFrom, a table of them with their sort titles t, when
	// one is given: how many there are, or for letters how many start with
	// each character, a code point or 0 for an empty title, and then their sum.
	emit := func(matched, orderBy, countFrom string) compiled {
		rail, counts := "", ""
		switch {
		case countFrom != "" && rd.letters:
			rail = "rail AS MATERIALIZED (SELECT coalesce(unicode(t), 0) AS initial, count(*) AS n FROM " + countFrom + " GROUP BY 1),\n"
			counts = ", (SELECT sum(n) FROM rail), (SELECT json_group_array(json_array(initial, n)) FROM rail)"
		case countFrom != "":
			counts = ", (SELECT count(*) FROM " + countFrom + ")"
		}
		sql := with + "matched AS " + matched + ",\n" + rail + `page AS (SELECT * FROM matched ORDER BY ` + orderBy + ` LIMIT @limit OFFSET @offset)
SELECT ` + summaryColumns + counts + `
FROM page p
JOIN work w ON w.id = p.id
LEFT JOIN user_state us ON us.user_id = @user AND us.work_id = w.id
ORDER BY p.` + strings.ReplaceAll(orderBy, ", ", ", p.")
		return compiled{sql: sql, args: args}
	}
	countPass := func() string {
		if !counted {
			return ""
		}
		return "(SELECT wl.sort_title AS t" + rules.matching(kinds, rd, "") + where + ")"
	}

	if c.placed(q) {
		// The places order the works by themselves: k0, and id for two
		// works left at one place.
		const orderBy = "k0, id"
		matched := "(\n" + selected(sortListPosition, "lw.position AS k0", "") + "\n)"
		return emit(matched, orderBy, countPass())
	}
	if f := ordered(q, kinds); f != nil && !rd.library.IsZero() {
		if f.indexed != "" && (!counted || limit == "") {
			walkCols, walkBy := f.walk()
			matched := "(\n" + capped(selected(f.indexed, walkCols, ""), walkBy) + "\n)"
			return emit(matched, walkBy, countPass())
		}
		if f.indexed == "" && limit == "" {
			if from := c.mine(f, kinds); from != "" {
				// The works with a key, in order, and then those without, by title:
				// order names the key k0 and the sort title k1.
				key, ends := c.value(f, f.sort), "\nLIMIT @limit + @offset\n)"
				matched := "(\nSELECT * FROM (\n" + selected(from, columns, "\n  AND "+key+" IS NOT NULL") + "\nORDER BY " + by + ends +
					"\nUNION ALL\nSELECT * FROM (\n" + selected("sort_title", columns, "\n  AND "+key+" IS NULL") + "\nORDER BY k1, id" + ends + "\n)"
				return emit(matched, by, countPass())
			}
		}
	}
	if counted {
		titled := columns
		if rd.letters {
			titled += ", wl.sort_title AS t"
		}
		return emit("MATERIALIZED (\n"+capped(selected("", titled, ""), by)+"\n)", by, "matched")
	}
	return emit("(\n"+capped(selected("", columns, ""), by)+"\n)", by, "")
}

// holdingLibraries reads the libraries of @kinds the Viewer is granted,
// among @among when it's set, and no more than two: what matters is
// whether there is one.
var holdingLibraries = stmt("HoldingLibraries", `
SELECT l.id
FROM library l
WHERE l.kind IN (SELECT value FROM json_each(@kinds))
  AND (@among IS NULL OR l.id IN (SELECT unhex(value) FROM json_each(@among)))
  AND `+libraryVisible+`
LIMIT 2`)

// compilePage compiles q for a page read without its count. When a page
// of one library's works can be read in the query's order (see ordered)
// and the read names no library, it looks for the one library that holds
// the query's works, for the page to be read so there: the only library of
// their kinds the Viewer is granted, among those a rule every work must
// pass names.
func compilePage(ctx context.Context, db querier, q WorkQuery, vw viewer, now time.Time, seed string, only []catalog.WorkKind, rd reading) (compiled, error) {
	kinds := narrowed(q, only)
	if ordered(q, kinds) == nil || !rd.library.IsZero() {
		return compile(q, vw, now, seed, only, rd, false), nil
	}
	var holding []catalog.LibraryKind
	for _, k := range kinds {
		if l, ok := libraryOf[k]; ok && !slices.Contains(holding, l) {
			holding = append(holding, l)
		}
	}
	var among any
	if q.Where != nil && q.Where.Match == "all" {
		if i := slices.IndexFunc(q.Where.Rules, func(r Rule) bool { return r.Field == "library" && r.Op == "anyOf" }); i >= 0 {
			among = id.Set(parsed(q.Where.Rules[i].Values)...)
		}
	}
	libraries, err := rowsOf(ctx, db, holdingLibraries, vw.args(sql.Named("kinds", set(holding)), sql.Named("among", among)),
		func(r scanner, l *id.ID) error { return r.Scan(l) })
	if err != nil {
		return compiled{}, err
	}
	if len(libraries) == 1 {
		rd.library = libraries[0]
	}
	return compile(q, vw, now, seed, only, rd, false), nil
}

// narrowed is the kinds a statement of q selects: q's, or those of them in
// only, when it has any, for an uncapped query's page of only's kinds. A
// capped query's page keeps only's kinds from its capped works instead.
func narrowed(q WorkQuery, only []catalog.WorkKind) []catalog.WorkKind {
	if q.MaxWorks != nil || len(only) == 0 {
		return q.Kinds
	}
	return slices.DeleteFunc(slices.Clone(q.Kinds), func(k catalog.WorkKind) bool { return !slices.Contains(only, k) })
}

// placed reports whether q's works are a list's in its custom order.
func (c *compiler) placed(q WorkQuery) bool {
	return c.list && len(q.Sort) == 1 && q.Sort[0] == (SortKey{Field: sortListPosition})
}

// ordered is the field a query's works of kinds are ordered by, when a
// page of one library's can be read in that order without reading them
// all: root works alone, ordered by one key in its field's default
// direction, of a field with an index of that order (see sortIndexes) or
// one the user's own state gives (see mine). It is nil for any other
// query.
func ordered(q WorkQuery, kinds []catalog.WorkKind) *fieldDef {
	if _, _, nested := scope(kinds, false); nested || len(q.Sort) > 1 {
		return nil
	}
	key := SortKey{Field: "title"}
	if len(q.Sort) == 1 {
		key = q.Sort[0]
	}
	f := fieldsByKey[key.Field]
	if f == nil || f.indexed == "" && !f.state || key.Direction != "" && key.Direction != f.DefaultDirection {
		return nil
	}
	return f
}

// mine is where the works of kinds with a sort key of f's are, when the
// user's own rows give the key: the user's states us, or played pl for
// series, whose key is rolled up there. It is "" when no one table has
// them.
func (c *compiler) mine(f *fieldDef, kinds []catalog.WorkKind) string {
	switch {
	case !f.state:
		return ""
	case !f.rolled || !c.rolls:
		return "us"
	case slices.Equal(kinds, []catalog.WorkKind{catalog.KindSeries}):
		return "pl"
	}
	return ""
}

// walk is the order of f's index, as order gives a query's: the columns
// it reads and the ORDER BY over their names and id.
func (f *fieldDef) walk() (columns, by string) {
	columns, by = "wl."+f.indexed+" AS k0", "k0"
	if f.DefaultDirection == "desc" {
		by += " DESC"
	}
	if f.indexed != "sort_title" {
		columns, by = columns+", wl.sort_title AS k1", by+", k1"
	}
	return columns, by + ", id"
}

// libraryOf is the kind of library that holds each kind of work a query
// selects. A library holds works of its own kind alone: catalog refuses
// any other.
var libraryOf = map[catalog.WorkKind]catalog.LibraryKind{
	catalog.KindMovie: catalog.Movies, catalog.KindSeries: catalog.Shows, catalog.KindSeason: catalog.Shows,
	catalog.KindEpisode: catalog.Shows, catalog.KindVideo: catalog.Videos, catalog.KindBook: catalog.Audiobooks,
}

// scope is where a query's works are, as SQL literals: the kinds, the
// kinds of library that hold them, and whether any is under a root work.
// It writes the names in allKinds and libraryOf, never the query's own
// text, so a kind that isn't one of them selects nothing. With none of
// them it writes NULL, which no kind is in. A read of a list, listed,
// takes listKinds instead: an extra is under a root, in its library.
func scope(kinds []catalog.WorkKind, listed bool) (works, libraries string, nested bool) {
	known := allKinds
	if listed {
		known = listKinds
	}
	var ws, ls []string
	for _, k := range known {
		if !slices.Contains(kinds, k) {
			continue
		}
		ws = append(ws, "'"+string(k)+"'")
		if l, ok := libraryOf[k]; ok && !slices.Contains(ls, "'"+string(l)+"'") {
			ls = append(ls, "'"+string(l)+"'")
		}
		nested = nested || k == catalog.KindSeason || k == catalog.KindEpisode || k == catalog.KindExtra
	}
	if len(ws) == 0 {
		return "NULL", "NULL", false
	}
	return strings.Join(ws, ", "), strings.Join(ls, ", "), nested
}

// matching is the FROM and WHERE that select a query's works, before its
// rules: the works of kinds that the Viewer sees. It reads work_library wl
// in the libraries the Viewer is granted that hold the kinds, then each
// row's work w, and what the rules and the order read besides: the user's
// state us, and played pl.
//
// A query with seasons or episodes also reads each work's root r, for what
// a work under a root takes from it. Any other work is its own root, so a
// query without them looks up the works of the libraries' root rows alone.
//
// The Viewer predicate is in the form for a statement on wl:
// catalog.Granted on the row's library and catalog.RatingVisible, which
// together are catalog.VisibleWork.
//
// CROSS JOIN and INDEXED BY fix the plan: wl by its primary key, which
// SQLite names sqlite_autoindex_work_library_1, then w, then r. Left to
// choose, SQLite with statistics scans work for its kinds, or reads wl
// through an index that has to look every row up again.
//
// A read of one library reads @library's rows alone, and from says where
// it starts. With a column in sortIndexes, it reads the library's root rows
// through the column's index, so in its order. With "us" or "pl", it
// starts from the user's states or from played, and looks up the row of
// each one's work, so it reads only the works with one.
//
// A read of a list starts from the list's rows lw, if the list is the
// user's, and looks up the row of each one's work, whatever its library: it
// reads only the works in the list. From sortListPosition it reads the rows
// through the index of their places, so in the custom order.
func (c *compiler) matching(kinds []catalog.WorkKind, rd reading, from string) string {
	works, libraries, nested := scope(kinds, !rd.list.IsZero())
	rows, joins, age := "\n  AND wl.is_root", "", "w.content_rating_age"
	if nested {
		rows, joins = "", "\nCROSS JOIN work r ON r.id = w.root_id"
		age = "coalesce(w.content_rating_age, r.content_rating_age)"
	}
	if c.state && from != "us" {
		joins += "\nLEFT JOIN user_state us ON us.user_id = @user AND us.work_id = w.id"
	}
	if c.played && from != "pl" {
		joins += "\nLEFT JOIN played pl ON pl.work = w.id"
	}
	in := "wl.library_id IN (SELECT gl.id FROM library gl WHERE gl.kind IN (" + libraries + ") AND " + catalog.Granted("gl.id") + ")"
	if !rd.library.IsZero() {
		in = "wl.library_id = @library"
	}
	const byKey = "work_library wl INDEXED BY sqlite_autoindex_work_library_1"
	first := "FROM " + byKey
	switch from {
	case "":
	case "us":
		first, in = "FROM user_state us\nCROSS JOIN "+byKey+" ON wl.work_id = us.work_id", in+"\n  AND us.user_id = @user"
	case "pl":
		first = "FROM played pl\nCROSS JOIN " + byKey + " ON wl.work_id = pl.work"
	default:
		first = "FROM work_library wl INDEXED BY " + sortIndexes[from]
	}
	if !rd.list.IsZero() {
		rows := "list_work lw"
		if from == sortListPosition {
			rows += " INDEXED BY list_work_position"
		}
		first = "FROM " + rows + "\nCROSS JOIN work_library wl INDEXED BY work_library_work ON wl.work_id = lw.work_id"
		in = "lw.list_id = (SELECT ul.id FROM list ul WHERE ul.id = @list AND ul.user_id = @user)"
	}
	unmatched := ""
	if rd.unmatched {
		unmatched = "\n  AND w.provisional"
	}
	return `
` + first + `
CROSS JOIN work w ON w.id = wl.work_id` + joins + `
WHERE ` + in + rows + `
  AND w.kind IN (` + works + `)` + unmatched + `
  AND ( -- viewer-filter: wl
    ` + catalog.Granted("wl.library_id") + `
    AND ` + catalog.RatingVisible(age) + `)`
}

// bind adds a parameter and returns its name.
func (c *compiler) bind(v any) string {
	name := "p" + strconv.Itoa(len(c.params))
	c.params = append(c.params, sql.Named(name, v))
	return "@" + name
}

// value is a field's expr or sort as the statement's works have it: a
// season's or episode's own or else its series', and a series' or season's
// rolled up from its works.
func (c *compiler) value(f *fieldDef, expr string) string {
	c.state = c.state || f.state
	switch {
	case f.inherit != "" && c.nested:
		return "coalesce(" + expr + ", " + f.inherit + ")"
	case f.rolled && c.rolls:
		c.played = true
		return "CASE WHEN w.kind IN ('series', 'season') THEN pl.at ELSE " + expr + " END"
	}
	return expr
}

func (c *compiler) group(g RuleGroup) string {
	parts := make([]string, 0, len(g.Rules)+len(g.Groups))
	for _, r := range g.Rules {
		parts = append(parts, c.rule(r))
	}
	for _, sub := range g.Groups {
		parts = append(parts, c.group(sub))
	}
	joiner := " AND "
	if g.Match == "any" {
		joiner = " OR "
	}
	return "(" + strings.Join(parts, joiner) + ")"
}

func (c *compiler) rule(r Rule) string {
	f := fieldsByKey[r.Field]
	switch {
	case f.bits != nil:
		return c.bitsRule(f, r)
	case f.from != "":
		return c.setRule(f, r)
	}
	expr := c.value(f, f.expr)
	switch {
	case f.Type == FieldText:
		return c.textRule(expr, r)
	case f.ms:
		return c.scalarRule(f, dayOf(expr), r)
	case f.Type == FieldNumber || f.Type == FieldDate:
		return c.scalarRule(f, expr, r)
	}
	return c.choiceRule(f, expr, r)
}

func (c *compiler) textRule(expr string, r Rule) string {
	p := c.bind(store.Fold(r.Values[0]))
	fold := "fold(" + expr + ")"
	switch r.Op {
	case "contains":
		return "instr(" + fold + ", " + p + ") > 0"
	case "notContains":
		return "(" + expr + " IS NULL OR instr(" + fold + ", " + p + ") = 0)"
	}
	return "substr(" + fold + ", 1, length(" + p + ")) = " + p
}

func (c *compiler) scalarRule(f *fieldDef, expr string, r Rule) string {
	switch r.Op {
	case "isSet":
		return expr + " IS NOT NULL"
	case "isNotSet":
		return expr + " IS NULL"
	case "within":
		return expr + " BETWEEN " + c.bind(c.cutoff(r.Values[0])) + " AND " + c.bind(c.today())
	case "notWithin":
		return "(" + expr + " IS NULL OR " + expr + " NOT BETWEEN " + c.bind(c.cutoff(r.Values[0])) + " AND " + c.bind(c.today()) + ")"
	case "between":
		return expr + " BETWEEN " + c.bind(f.scalar(r.Values[0])) + " AND " + c.bind(f.scalar(r.Values[1]))
	case "gte":
		return expr + " >= " + c.bind(f.scalar(r.Values[0]))
	case "lte":
		return expr + " <= " + c.bind(f.scalar(r.Values[0]))
	}
	return expr + " = " + c.bind(f.scalar(r.Values[0]))
}

// scalar is value as its field's expression compares: a number, or a day.
func (f *fieldDef) scalar(value string) any {
	if f.Type == FieldNumber {
		n, _ := strconv.ParseFloat(value, 64)
		return n
	}
	return value
}

// today is the current UTC day.
func (c *compiler) today() string { return c.now.UTC().Format(time.DateOnly) }

// cutoff is the day that period, such as P30D, before now.
func (c *compiler) cutoff(period string) string {
	n, _ := strconv.Atoi(period[1 : len(period)-1])
	t := c.now.UTC()
	switch period[len(period)-1] {
	case 'D':
		t = t.AddDate(0, 0, -n)
	case 'W':
		t = t.AddDate(0, 0, -7*n)
	case 'M':
		t = t.AddDate(0, -n, 0)
	default:
		t = t.AddDate(-n, 0, 0)
	}
	return t.Format(time.DateOnly)
}

func (c *compiler) choiceRule(f *fieldDef, expr string, r Rule) string {
	in := expr + " IN " + c.members(f, r.Values)
	if r.Op == "noneOf" {
		return "(" + expr + " IS NULL OR NOT " + in + ")"
	}
	return in
}

// setRule is a rule on a field whose values are rows joined to the work.
func (c *compiler) setRule(f *fieldDef, r Rule) string {
	exists := func(where string) string {
		return "EXISTS (SELECT 1 FROM " + f.from + " WHERE " + f.on + where + ")"
	}
	switch r.Op {
	case "isSet":
		return exists("")
	case "isNotSet":
		return "NOT " + exists("")
	case "allOf":
		wanted := distinct(r.Values)
		return "(SELECT count(DISTINCT " + f.value + ") FROM " + f.from + " WHERE " + f.on + " AND " + f.value +
			" IN " + c.members(f, wanted) + ") = " + c.bind(len(wanted))
	case "noneOf":
		return "NOT " + exists(" AND "+f.value+" IN "+c.members(f, r.Values))
	}
	return exists(" AND " + f.value + " IN " + c.members(f, r.Values))
}

// members is the SQL list of a rule's values, bound as one parameter.
func (c *compiler) members(f *fieldDef, values []string) string {
	if !f.ids {
		return "(SELECT value FROM json_each(" + c.bind(set(values)) + "))"
	}
	return "(SELECT unhex(value) FROM json_each(" + c.bind(id.Set(parsed(values)...)) + "))"
}

// parsed is a valid rule's values as the IDs they are.
func parsed(values []string) []id.ID {
	ids := make([]id.ID, len(values))
	for i, v := range values {
		ids[i], _ = id.Parse(v)
	}
	return ids
}

func distinct(values []string) []string {
	out := slices.Clone(values)
	slices.Sort(out)
	return slices.Compact(out)
}

// bitsRule is a rule on a field stored as a bit mask in work_library.
func (c *compiler) bitsRule(f *fieldDef, r Rule) string {
	column := "wl." + f.column
	switch r.Op {
	case "isSet":
		return column + " <> 0"
	case "isNotSet":
		return column + " = 0"
	}
	var mask int64
	for _, v := range r.Values {
		mask |= f.bits[v]
	}
	m := strconv.FormatInt(mask, 10)
	switch r.Op {
	case "allOf":
		return "(" + column + " & " + m + ") = " + m
	case "noneOf":
		return "(" + column + " & " + m + ") = 0"
	}
	return "(" + column + " & " + m + ") <> 0"
}

// order is a query's order: the columns it reads, named k0 onwards, and
// the ORDER BY over those names and id, each term starting with a name. A
// work with no value sorts last whichever way the key runs; ties go by
// season and episode number, which only works under a root have, sort
// title, then ID.
func (c *compiler) order(q WorkQuery) (columns, by string) {
	keys := q.Sort
	if len(keys) == 0 {
		keys = []SortKey{{Field: "title"}}
	}
	var cols, terms []string
	column := func(expr string) string {
		name := "k" + strconv.Itoa(len(cols))
		cols = append(cols, expr+" AS "+name)
		return name
	}
	for _, k := range keys {
		if k.Field == sortRandom {
			terms = append(terms, column("sha256(w.id, "+c.bind(c.seed)+")"))
			continue
		}
		f := fieldsByKey[k.Field]
		if own := listSorts[k.Field]; c.list && own != nil {
			f = own
		}
		dir := k.Direction
		if dir == "" {
			dir = f.DefaultDirection
		}
		name := column(c.value(f, f.sort))
		terms = append(terms, name+" IS NULL", name+" "+strings.ToUpper(dir))
	}
	if c.nested {
		terms = append(terms, column("w.parent_number"), column("w.number"))
	}
	terms = append(terms, column("wl.sort_title"), "id")
	return strings.Join(cols, ", "), strings.Join(terms, ", ")
}
