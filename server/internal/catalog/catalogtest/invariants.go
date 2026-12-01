package catalogtest

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"slices"

	"github.com/mmcdole/kivo/internal/id"
	"github.com/mmcdole/kivo/internal/store"
)

type workLibraryRow struct {
	WorkID        id.ID
	LibraryID     id.ID
	IsRoot        bool
	SortTitle     string
	AddedAt       int64
	Year          int64
	ReleaseKey    string
	RuntimeSort   int64
	Resolutions   int64
	DynamicRanges int64
	RatingSort    int64
	CreatorSort   string
	LastAddedAt   int64
}

var invariantRules = []struct {
	name  string
	query string
}{
	{
		"version without parts",
		`SELECT v.id FROM media_version v WHERE NOT EXISTS (SELECT 1 FROM media_file p WHERE p.version_id = v.id)`,
	},
	{
		"version without works",
		`SELECT v.id FROM media_version v WHERE NOT EXISTS (SELECT 1 FROM media_version_work w WHERE w.version_id = v.id)`,
	},
	{
		"version with parts in several libraries",
		`SELECT f.version_id FROM media_file f JOIN library_folder r ON r.id = f.folder_id
		WHERE f.version_id IS NOT NULL
		GROUP BY f.version_id HAVING count(DISTINCT r.library_id) > 1`,
	},
	{
		"identified version with a part outside its root work's library",
		`SELECT DISTINCT f.version_id FROM media_file f
		JOIN library_folder r ON r.id = f.folder_id
		JOIN media_version_work vw ON vw.version_id = f.version_id
		JOIN work w ON w.id = vw.work_id
		JOIN work t ON t.id = w.root_id
		WHERE t.library_id IS NOT r.library_id
		  AND NOT EXISTS (SELECT 1 FROM media_file p WHERE p.version_id = f.version_id AND p.identified IS NOT p.generation)`,
	},
	{
		"root work outside its folder's or its movie's library",
		`SELECT w.id FROM work_folder l JOIN work w ON w.id = l.work_id WHERE w.library_id <> l.library_id`,
	},
	{
		"root work of another kind than its library holds",
		`SELECT w.id FROM work w JOIN library l ON l.id = w.library_id
		WHERE l.kind IS NOT CASE w.kind WHEN 'movie' THEN 'movies' WHEN 'series' THEN 'shows'
		  WHEN 'video' THEN 'videos' WHEN 'book' THEN 'audiobooks' END`,
	},
	{
		"work with a parent that has a library",
		`SELECT id FROM work WHERE parent_id IS NOT NULL AND library_id IS NOT NULL`,
	},
	{
		"version with parts not numbered 1 to n",
		`SELECT version_id FROM media_file WHERE version_id IS NOT NULL
		GROUP BY version_id HAVING min(part) <> 1 OR max(part) <> count(*)`,
	},
	{
		"folder linked to a work that isn't a root",
		`SELECT l.work_id FROM work_folder l JOIN work w ON w.id = l.work_id
		WHERE w.parent_id IS NOT NULL`,
	},
	{
		"work whose root isn't its top ancestor",
		`SELECT c.id FROM work c LEFT JOIN work p ON p.id = c.parent_id
		WHERE (c.parent_id IS NULL AND c.root_id <> c.id) OR (c.parent_id IS NOT NULL AND c.root_id <> p.root_id)`,
	},
	{
		"work under the wrong kind of parent",
		`SELECT c.id FROM work c JOIN work p ON p.id = c.parent_id
		WHERE NOT ((c.kind = 'season' AND p.kind = 'series')
		  OR (c.kind = 'episode' AND p.kind = 'season')
		  OR (c.kind = 'extra' AND p.kind IN ('movie', 'series', 'season')))`,
	},
	{
		"season without a number, or episode without its season's",
		`SELECT id FROM work WHERE (kind = 'season' AND number IS NULL) OR (kind = 'episode' AND parent_number IS NULL)`,
	},
	{
		"episode whose season number isn't its season's",
		`SELECT e.id FROM work e JOIN work s ON s.id = e.parent_id
		WHERE e.kind = 'episode' AND e.parent_number IS NOT s.number`,
	},
}

const expectedWorkLibrariesSQL = `WITH RECURSIVE avail (work_id, added_at) AS (
  SELECT vw.work_id, d.added_at FROM media_version_work vw
  JOIN work d ON d.id = vw.work_id
  WHERE NOT EXISTS (
    SELECT 1 FROM media_file f2 WHERE f2.version_id = vw.version_id AND f2.status = 'gone')
  UNION
  SELECT w.parent_id, a.added_at FROM avail a JOIN work w ON w.id = a.work_id
  WHERE w.parent_id IS NOT NULL AND w.kind <> 'extra'
)
SELECT a.work_id, t.library_id, w.parent_id IS NULL AS is_root, w.sort_title, w.added_at,
  k.year, k.release_key, k.runtime_sort, k.resolutions, k.dynamic_ranges, k.rating_sort, k.creator_sort,
  CAST(max(a.added_at) AS INTEGER) AS last_added_at
FROM avail a JOIN work w ON w.id = a.work_id JOIN work t ON t.id = w.root_id JOIN work_browse_keys k ON k.work_id = a.work_id
GROUP BY a.work_id
ORDER BY a.work_id`

const actualWorkLibrariesSQL = `SELECT work_id, library_id, is_root, sort_title, added_at, year, release_key, runtime_sort, resolutions, dynamic_ranges, rating_sort, creator_sort, last_added_at FROM work_library ORDER BY work_id`

// CheckInvariants checks the catalog's integrity rules across the whole
// database and returns every violation. Tests run it after each test.
func CheckInvariants(ctx context.Context, db *store.DB) error {
	r := db.Reader()
	var errs []error
	for _, rule := range invariantRules {
		bad, err := queryIDs(ctx, r, rule.query)
		if err != nil {
			return fmt.Errorf("check %s: %w", rule.name, err)
		}
		for _, b := range bad {
			errs = append(errs, fmt.Errorf("%s: %v", rule.name, b))
		}
	}

	want, err := queryWorkLibraries(ctx, r, expectedWorkLibrariesSQL)
	if err != nil {
		return err
	}
	got, err := queryWorkLibraries(ctx, r, actualWorkLibrariesSQL)
	if err != nil {
		return err
	}
	if !slices.Equal(want, got) {
		errs = append(errs, fmt.Errorf("work_library is stale:\n want %v\n got  %v", want, got))
	}

	rows, err := r.QueryContext(ctx, `PRAGMA foreign_key_check`)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var table, parent string
		var rowid, fk any
		if err := rows.Scan(&table, &rowid, &parent, &fk); err != nil {
			return err
		}
		errs = append(errs, fmt.Errorf("foreign key: %s row %v references a missing %s", table, rowid, parent))
	}
	return errors.Join(append(errs, rows.Err())...)
}

func queryIDs(ctx context.Context, r *sql.DB, query string) ([]id.ID, error) {
	rows, err := r.QueryContext(ctx, query)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []id.ID
	for rows.Next() {
		var x id.ID
		if err := rows.Scan(&x); err != nil {
			return nil, err
		}
		out = append(out, x)
	}
	return out, rows.Err()
}

func queryWorkLibraries(ctx context.Context, r *sql.DB, query string) ([]workLibraryRow, error) {
	rows, err := r.QueryContext(ctx, query)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []workLibraryRow
	for rows.Next() {
		var row workLibraryRow
		if err := rows.Scan(
			&row.WorkID,
			&row.LibraryID,
			&row.IsRoot,
			&row.SortTitle,
			&row.AddedAt,
			&row.Year,
			&row.ReleaseKey,
			&row.RuntimeSort,
			&row.Resolutions,
			&row.DynamicRanges,
			&row.RatingSort,
			&row.CreatorSort,
			&row.LastAddedAt,
		); err != nil {
			return nil, err
		}
		out = append(out, row)
	}
	return out, rows.Err()
}
