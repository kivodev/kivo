package query

import (
	"context"
	"database/sql"

	"github.com/mmcdole/kivo/internal/id"
	"github.com/mmcdole/kivo/internal/users"
)

// CollectionSource is where a collection comes from. Its values are the
// API's.
type CollectionSource string

// Collection is a movie collection or a videos library's folder.
type Collection struct {
	ID     id.ID
	Name   string
	Source CollectionSource
	Items  int    // how many of its works the Viewer sees
	Images Images // its poster and backdrop
}

// CollectionPage is a collection's page: the collection and its works.
type CollectionPage struct {
	Collection Collection
	Items      []WorkSummary // in release order
}

// collectionColumns are a collection c's ID, name and source. The source
// comes from the key's prefix.
const collectionColumns = `c.id, c.name, CASE WHEN c.key LIKE 'folder:%' THEN 'folder' ELSE 'provider' END`

// scanCollection scans collectionColumns and the collection's work count.
func scanCollection(r scanner, c *Collection) error {
	return r.Scan(&c.ID, &c.Name, &c.Source, &c.Items)
}

// inCollection counts a collection c's works that the Viewer sees in the
// library. Provisional works are never in collections.
var inCollection = `SELECT count(*) FROM collection_work cw JOIN work w ON w.id = cw.work_id
    WHERE cw.collection_id = c.id AND NOT w.provisional
      AND EXISTS (SELECT 1 FROM work_library cl WHERE cl.library_id = @library AND cl.work_id = w.id)
      AND ` + visible

// collectionLetters counts the collections with a visible work in the
// library by the first character of their sort name, for the list's letter
// rail. The character is a code point, or 0 for an empty name. The groups
// come in the list's order, and the counts add up to the list's total.
var collectionLetters = stmt("CollectionLetters", `
SELECT coalesce(unicode(c.sort_name), 0) AS initial, count(*) AS n
FROM collection c
WHERE (`+inCollection+`) > 0
GROUP BY 1
ORDER BY 1`)

// collections lists the collections with a visible work in the library, by
// sort name, with how many of their works the Viewer sees.
var collections = stmt("Collections", `
SELECT `+collectionColumns+`, (`+inCollection+`) AS items
FROM collection c
WHERE (`+inCollection+`) > 0
ORDER BY c.sort_name, c.id
LIMIT @limit OFFSET @offset`)

// seenInCollection counts a collection c's works that the Viewer sees, in
// any library.
var seenInCollection = `SELECT count(*) FROM collection_work cw JOIN work w ON w.id = cw.work_id
    WHERE cw.collection_id = c.id AND NOT w.provisional
      AND ` + visible

// collection is a collection, with how many of its works the Viewer sees,
// in any library.
var collection = stmt("Collection", `
SELECT `+collectionColumns+`, (
    `+seenInCollection+`) AS items
FROM collection c
WHERE c.id = @collection`)

// collectionItems is a collection's works in release order.
var collectionItems = stmt("CollectionItems", `
SELECT `+summaryColumns+`
FROM collection_work cw
JOIN work w ON w.id = cw.work_id
LEFT JOIN user_state us ON us.user_id = @user AND us.work_id = w.id
WHERE cw.collection_id = @collection AND NOT w.provisional
  AND `+visible+`
ORDER BY coalesce(w.year, 0), w.sort_title, w.id`)

// Collections returns a page of the collections with works in a library that
// the Viewer sees, by name.
func (s *Service) Collections(ctx context.Context, v users.Viewer, lib id.ID, o GridOptions) (GridPage[Collection], error) {
	vw := viewerOf(v)
	return nameList(ctx, s, vw, lib, o, collectionLetters, collections, scanCollection, func(tx *sql.Tx, items []Collection) error {
		return withCollectionImages(ctx, tx, vw, items)
	})
}

// Collection returns a collection's page, read from one snapshot. The page
// lists all of the collection's works that the Viewer sees. A collection
// with no such works is ErrNotFound.
func (s *Service) Collection(ctx context.Context, v users.Viewer, coll id.ID) (CollectionPage, error) {
	vw := viewerOf(v)
	args := vw.args(sql.Named("collection", coll))
	var p CollectionPage
	err := s.db.Read(ctx, func(tx *sql.Tx) error {
		if err := scanCollection(queryRow(ctx, tx, collection, args), &p.Collection); err != nil {
			return notFound(err)
		}
		if p.Collection.Items == 0 {
			return ErrNotFound
		}
		var err error
		if p.Items, err = summaries(ctx, tx, collectionItems, args); err != nil {
			return err
		}
		if err := decorate(ctx, tx, vw, p.Items); err != nil {
			return err
		}
		one := []Collection{p.Collection}
		err = withCollectionImages(ctx, tx, vw, one)
		p.Collection = one[0]
		return err
	})
	if err != nil {
		return CollectionPage{}, err
	}
	return p, nil
}
