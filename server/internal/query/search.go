package query

import (
	"cmp"
	"context"
	"database/sql"
	"fmt"
	"slices"
	"strings"
	"sync"

	"github.com/mmcdole/kivo/internal/id"
	"github.com/mmcdole/kivo/internal/store"
	"github.com/mmcdole/kivo/internal/users"
)

// In the search statements, @match is the query's words, each quoted, with
// the last one a prefix. @key is the query as store.SearchKey makes it.
// match_rank is store's FTS5 auxiliary function.

// searchWorks lists the works with every word of the query in their titles,
// alternative titles or people, best first. Works whose title matches come
// first, ranked by how it matches: the title is the query, then it starts
// with the query, then it holds the query as a phrase, then it holds the
// query's words. Works matched by alternative titles come next, then works
// matched only by their people. Within each rank the most voted come first,
// then by title. Only the page's rows are made into summaries.
var searchWorks = stmt("SearchWorks", `
WITH matches AS MATERIALIZED (
  SELECT w.id, w.kind, coalesce(w.community_votes, 0) AS votes, w.sort_title,
    match_rank(work_fts, w.title, @key) AS rank
  FROM work_fts
  JOIN work w ON w.rid = work_fts.rowid
  WHERE work_fts MATCH @match
    AND w.kind NOT IN ('season', 'extra')
    AND (@kind = '' OR w.kind = @kind)
    AND `+visible+`
)
SELECT `+summaryColumns+`, m.rank
FROM (`+workPreviews()+`) m
JOIN work w ON w.id = m.id
LEFT JOIN user_state us ON us.user_id = @user AND us.work_id = w.id
ORDER BY m.rank, m.votes DESC, m.sort_title, m.id`)

// Each small top-N sort reads the same ranked matches. Numbering every
// row in a window would sort the entire library on a one-letter search.
func workPreviews() string {
	var queries []string
	for _, kind := range []string{"movie", "series", "episode", "video", "book"} {
		queries = append(queries, `SELECT * FROM (
   SELECT * FROM matches WHERE kind = '`+kind+`'
   ORDER BY rank, votes DESC, sort_title, id LIMIT @limit OFFSET @offset
 )`)
	}
	return strings.Join(queries, " UNION ALL ")
}

// creditedOn selects a person p's credits on works the Viewer sees, leaving
// out extras.
var creditedOn = `FROM credit c JOIN work w ON w.id = c.work_id
    WHERE c.person_id = p.id AND w.kind <> 'extra'
      AND ` + visible

// searchPeople lists the people whose names have every word of the query
// and who are credited on a work the Viewer sees, best first. They rank by
// how their name matches, the way works rank by title, then by how many
// credits they have, then by name. Each comes with their photo, their most
// common role on the root works the Viewer sees, and how many root works
// have that role. Those are movies, shows, videos and books, and an
// episode counts as its series.
//
// The candidates are ranked first, unfiltered. LIMIT -1 keeps SQLite from
// flattening them into the outer query, so their rows come in order and the
// Viewer filter stops once the page is full.
var searchPeople = stmt("SearchPeople", `
SELECT p.id, p.name, `+photoColumns+`,
  coalesce((SELECT c.role `+creditedOn+`
    GROUP BY c.role ORDER BY count(DISTINCT w.root_id) DESC, c.role LIMIT 1), ''),
  (SELECT count(DISTINCT w.root_id) `+creditedOn+`), m.rank
FROM (
  SELECT p.id, match_rank(person_fts, p.name, @key) AS rank,
    (SELECT count(*) FROM credit c WHERE c.person_id = p.id) AS credits
  FROM person_fts
  JOIN person p ON p.rid = person_fts.rowid
  WHERE person_fts MATCH @match
  ORDER BY rank, credits DESC, p.sort_name, p.id
  LIMIT -1
) m
JOIN person p ON p.id = m.id
LEFT JOIN image i ON i.person_id = p.id AND i.kind = 'photo'
WHERE EXISTS (SELECT 1 `+creditedOn+`)
LIMIT @limit OFFSET @offset`)

// searchCollections lists the collections whose names have every word of
// the query and that hold a work the Viewer sees, best first. They rank by
// how their name matches, the way works rank by title, then by name. Each
// comes with how many of its works the Viewer sees. Like SearchPeople, it
// ranks the candidates first and filters them after.
var searchCollections = stmt("SearchCollections", `
SELECT `+collectionColumns+`, (`+seenInCollection+`) AS items, m.rank
FROM (
  SELECT c.id, match_rank(collection_fts, c.name, @key) AS rank
  FROM collection_fts
  JOIN collection c ON c.rid = collection_fts.rowid
  WHERE collection_fts MATCH @match
  ORDER BY rank, c.sort_name, c.id
  LIMIT -1
) m
JOIN collection c ON c.id = m.id
WHERE (`+seenInCollection+`) > 0
LIMIT @limit OFFSET @offset`)

// Search result limits: the default when a request asks for none, and the
// most a request may ask for.
const (
	defaultSearchLimit = 20
	maxSearchLimit     = 100
)

// Results are a search's matches: works, people and collections, each best
// first.
type Results struct {
	Works       []WorkSummary
	People      []PersonMatch
	Collections []Collection
	Sections    []SearchSection
}

// PersonMatch is a person that search found. Role is the person's most
// common role on the root works the Viewer sees, and Roots is how many
// root works have that role.
type PersonMatch struct {
	ID    id.ID
	Name  string
	Photo *Image
	Role  string // a credit role, such as actor, director or author
	Roots int
}

// SearchOptions pages one kind, or previews each kind independently.
type SearchOptions struct {
	Kind          string
	Offset, Limit int
}

// SearchSection describes one nonempty group in display order.
type SearchSection struct {
	Kind    string
	HasMore bool
	rank    int
	count   int
}

// Equal match quality has a predictable order across different kinds.
// Popularity measures are only comparable within a kind.
var searchKinds = []string{"movie", "series", "person", "collection", "book", "video", "episode"}

func (opt SearchOptions) validate() error {
	if opt.Kind != "" && !slices.Contains(searchKinds, opt.Kind) {
		return invalid("kind", "invalid", "unknown search kind")
	}
	if opt.Offset < 0 || opt.Offset != 0 && opt.Kind == "" {
		return invalid("offset", "outOfRange", "offset requires a single kind")
	}
	if opt.Limit < 1 || opt.Limit > maxSearchLimit {
		return invalid("limit", "outOfRange", fmt.Sprintf("limit %d", opt.Limit))
	}
	return nil
}

// Search ranks the visible matches once, keeping an extra hit in each
// category to decide whether to offer another page.
func (s *Service) Search(ctx context.Context, v users.Viewer, q string, opt SearchOptions) (Results, error) {
	opt.Limit = cmp.Or(opt.Limit, defaultSearchLimit)
	if err := opt.validate(); err != nil {
		return Results{}, err
	}
	limit := opt.Limit
	out := Results{Works: []WorkSummary{}, People: []PersonMatch{}, Collections: []Collection{}}
	words := store.SearchWords(q)
	if len(words) == 0 {
		return out, nil
	}
	vw := viewerOf(v)
	args := vw.args(sql.Named("match", matchQuery(words)), sql.Named("key", store.SearchKey(q)), sql.Named("limit", limit+1), sql.Named("offset", opt.Offset))
	// People and works can both have many matches for a short prefix.
	// Read them concurrently on separate connections. Each writes only
	// its own sections, and the map itself is read-only once populated.
	sections := make(map[string]*SearchSection, len(searchKinds))
	for _, kind := range searchKinds {
		sections[kind] = &SearchSection{Kind: kind}
	}
	var peopleErr error
	var peopleDone sync.WaitGroup
	if opt.Kind == "" || opt.Kind == "person" {
		peopleDone.Go(func() {
			peopleErr = s.db.Read(ctx, func(tx *sql.Tx) error {
				return each(ctx, tx, searchPeople, args, func(r scanner) error {
					return out.readPerson(r, sections["person"], limit)
				})
			})
		})
	}
	var err error
	if opt.Kind != "person" {
		err = s.db.Read(ctx, func(tx *sql.Tx) error { return out.readCatalog(ctx, tx, vw, args, opt, sections) })
	}
	peopleDone.Wait()
	if err := cmp.Or(err, peopleErr); err != nil {
		return Results{}, err
	}
	for _, kind := range searchKinds {
		if section := sections[kind]; section.count > 0 {
			out.Sections = append(out.Sections, *section)
		}
	}
	slices.SortStableFunc(out.Sections, func(a, b SearchSection) int { return cmp.Compare(a.rank, b.rank) })
	return out, nil
}

func (out *Results) readCatalog(ctx context.Context, tx *sql.Tx, vw viewer, args []any, opt SearchOptions, sections map[string]*SearchSection) error {
	if opt.Kind != "collection" {
		err := each(ctx, tx, searchWorks, append(args, sql.Named("kind", opt.Kind)), func(r scanner) error {
			return out.readWork(r, sections, opt.Limit)
		})
		if err != nil {
			return err
		}
		if err := decorate(ctx, tx, vw, out.Works); err != nil {
			return err
		}
	}
	if opt.Kind == "" || opt.Kind == "collection" {
		err := each(ctx, tx, searchCollections, args, func(r scanner) error {
			return out.readCollection(r, sections["collection"], opt.Limit)
		})
		if err != nil {
			return err
		}
		return withCollectionImages(ctx, tx, vw, out.Collections)
	}
	return nil
}

// The first visible hit sets the section's rank. The extra hit only
// signals another page and never goes into the returned summaries.
func (s *SearchSection) take(rank, limit int) bool {
	if s.count == 0 {
		s.rank = rank
	}
	s.count++
	s.HasMore = s.count > limit
	return !s.HasMore
}

func (out *Results) readPerson(r scanner, section *SearchSection, limit int) error {
	var rank int
	var p PersonMatch
	var ph photo
	if err := r.Scan(append(append([]any{&p.ID, &p.Name}, ph.dest()...), &p.Role, &p.Roots, &rank)...); err != nil {
		return err
	}
	if section.take(rank, limit) {
		p.Photo = ph.image()
		out.People = append(out.People, p)
	}
	return nil
}

func (out *Results) readWork(r scanner, sections map[string]*SearchSection, limit int) error {
	var rank int
	work, err := scanSummary(r, &rank)
	if err != nil {
		return err
	}
	if sections[string(work.Kind)].take(rank, limit) {
		out.Works = append(out.Works, work)
	}
	return nil
}

func (out *Results) readCollection(r scanner, section *SearchSection, limit int) error {
	var c Collection
	var rank int
	if err := r.Scan(&c.ID, &c.Name, &c.Source, &c.Items, &rank); err != nil {
		return err
	}
	if section.take(rank, limit) {
		out.Collections = append(out.Collections, c)
	}
	return nil
}

// matchQuery makes words into an FTS5 query that requires all of them, with
// the last one a prefix. Each word is quoted as a string, so no user input
// is read as FTS5 syntax.
func matchQuery(words []string) string {
	terms := make([]string, len(words))
	for i, w := range words {
		terms[i] = `"` + strings.ReplaceAll(w, `"`, `""`) + `"`
	}
	return strings.Join(terms, " ") + "*"
}
