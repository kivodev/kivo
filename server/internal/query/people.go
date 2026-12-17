package query

import (
	"cmp"
	"context"
	"database/sql"
	"slices"
	"strings"

	"github.com/mmcdole/kivo/internal/catalog"
	"github.com/mmcdole/kivo/internal/id"
	"github.com/mmcdole/kivo/internal/users"
)

// Person is a person's page: an actor's, director's, writer's, author's or
// narrator's.
type Person struct {
	ID       id.ID
	Name     string
	Overview string // their biography
	TMDbID   string // for a biography when none is stored
	Photo    *Image
	// Roots are the movies, shows and videos the person is credited on,
	// directly or on an episode, newest first.
	Roots []WorkSummary
	// Series are the series of the books the person wrote, by name. Each
	// lists those books in series order.
	Series []BookSeries
	// Standalone are the books the person wrote that are in no series, by
	// title.
	Standalone []WorkSummary
	Narrated   []WorkSummary // the books the person narrated, by title
}

// personOne reads a person credited on a work the Viewer sees, with their
// biography and photo.
var personOne = stmt("Person", `
SELECT p.id, p.name, coalesce(p.overview, ''),
  coalesce((SELECT min(ext_id) FROM person_external_id
    WHERE person_id = p.id AND provider = 'tmdb' AND kind = 'person' HAVING count(*) = 1), ''), `+photoColumns+`
FROM person p
LEFT JOIN image i ON i.person_id = p.id AND i.kind = 'photo'
WHERE p.id = @person
  AND EXISTS (SELECT 1 FROM credit c JOIN work w ON w.id = c.work_id
    WHERE c.person_id = p.id AND w.kind <> 'extra'
    AND `+visible+`)`)

// personBooks lists the books a person is credited on in a role, by title.
var personBooks = stmt("PersonBooks", `
SELECT `+summaryColumns+`
FROM credit pc
JOIN work w ON w.id = pc.work_id
LEFT JOIN user_state us ON us.user_id = @user AND us.work_id = w.id
WHERE pc.person_id = @person AND pc.role = @role AND w.kind = 'book'
  AND `+visible+`
ORDER BY w.sort_title, w.id`)

// personRoots lists the movies, shows and videos a person is credited on,
// directly or on an episode, newest first.
var personRoots = stmt("PersonRoots", `
SELECT `+summaryColumns+`
FROM work w
LEFT JOIN user_state us ON us.user_id = @user AND us.work_id = w.id
WHERE w.id IN (SELECT pw.root_id FROM credit pc JOIN work pw ON pw.id = pc.work_id
    WHERE pc.person_id = @person AND pw.kind <> 'extra')
  AND w.kind IN ('movie', 'series', 'video')
  AND `+visible+`
ORDER BY coalesce(w.year, 0) DESC, w.sort_title, w.id`)

// Person returns a person's page: the root works and books the Viewer sees that
// the person is credited on. A person credited on none of them is
// ErrNotFound.
func (s *Service) Person(ctx context.Context, v users.Viewer, person id.ID) (Person, error) {
	vw := viewerOf(v)
	args := vw.args(sql.Named("person", person))
	var p Person
	var wrote []WorkSummary
	err := s.db.Read(ctx, func(tx *sql.Tx) error {
		if err := readPerson(ctx, tx, args, &p); err != nil {
			return err
		}
		var err error
		if p.Roots, err = summaries(ctx, tx, personRoots, args); err != nil {
			return err
		}
		if wrote, err = summaries(ctx, tx, personBooks, vw.args(sql.Named("person", person), sql.Named("role", catalog.RoleAuthor))); err != nil {
			return err
		}
		if p.Narrated, err = summaries(ctx, tx, personBooks, vw.args(sql.Named("person", person), sql.Named("role", catalog.RoleNarrator))); err != nil {
			return err
		}
		return decorate(ctx, tx, vw, p.Roots, wrote, p.Narrated)
	})
	if err != nil {
		return Person{}, err
	}
	bySeries := map[id.ID]*BookSeries{}
	for _, c := range wrote {
		if c.Book == nil || len(c.Book.Series) == 0 {
			p.Standalone = append(p.Standalone, c)
			continue
		}
		for _, r := range c.Book.Series {
			g := bySeries[r.ID]
			if g == nil {
				g = &BookSeries{ID: r.ID, Name: r.Name}
				bySeries[r.ID] = g
			}
			g.Books = append(g.Books, c)
		}
	}
	for _, g := range bySeries {
		slices.SortStableFunc(g.Books, func(a, b WorkSummary) int {
			return comparePositions(a.Book.position(g.ID), b.Book.position(g.ID))
		})
		p.Series = append(p.Series, *g)
	}
	slices.SortFunc(p.Series, func(a, b BookSeries) int {
		return cmp.Or(strings.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name)), strings.Compare(a.ID.String(), b.ID.String()))
	})
	return p, nil
}

// position is the number a book's position in a series orders by. It is
// NULL when the book has no number in that series.
func (b *BookInfo) position(series id.ID) sql.NullFloat64 {
	for _, r := range b.Series {
		if r.ID == series {
			return r.num
		}
	}
	return sql.NullFloat64{}
}

// comparePositions orders positions as SeriesBooks does: by number, with
// positions that have no number last. The summaries are already sorted by
// title, so a stable sort breaks ties by title.
func comparePositions(a, b sql.NullFloat64) int {
	switch {
	case a.Valid && b.Valid:
		return cmp.Compare(a.Float64, b.Float64)
	case a.Valid:
		return -1
	case b.Valid:
		return 1
	}
	return 0
}

// PersonBiography applies the same visibility check without rebuilding the filmography.
func (s *Service) PersonBiography(ctx context.Context, v users.Viewer, person id.ID) (string, string, error) {
	args := viewerOf(v).args(sql.Named("person", person))
	var p Person
	err := s.db.Read(ctx, func(tx *sql.Tx) error {
		return readPerson(ctx, tx, args, &p)
	})
	return p.Overview, p.TMDbID, err
}

func readPerson(ctx context.Context, tx *sql.Tx, args []any, p *Person) error {
	var ph photo
	if err := rowOf(ctx, tx, personOne, args, append([]any{&p.ID, &p.Name, &p.Overview, &p.TMDbID}, ph.dest()...)...); err != nil {
		return notFound(err)
	}
	p.Photo = ph.image()
	return nil
}
