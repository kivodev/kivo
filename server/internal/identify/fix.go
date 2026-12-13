package identify

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"maps"
	"slices"
	"time"

	"github.com/mmcdole/kivo/internal/catalog"
	"github.com/mmcdole/kivo/internal/fault"
	"github.com/mmcdole/kivo/internal/id"
	"github.com/mmcdole/kivo/internal/identify/dbq"
	"github.com/mmcdole/kivo/internal/metadata"
	"github.com/mmcdole/kivo/internal/parse"
	"github.com/mmcdole/kivo/internal/store"
	"github.com/mmcdole/kivo/internal/users"
)

// requestWait bounds the provider calls made while a client waits. These
// are Fix match's searches and lookups, and an edit's episode groups.
const requestWait = 10 * time.Second

// ErrBookMatch means a book's "Fix match" chose something other than an
// Audible book.
var ErrBookMatch = fault.New(fault.Invalid, "a book matches an Audible book")

// FixMatch re-describes a root work, in place, as the match an admin chose
// by its provider ID. The root keeps its own ID, history and watch state. It
// takes the match's ID, is refreshed from it, and its match is locked
// against automatic changes.
//
// The root work is the one the work is under, such as the series of an
// episode or season. A series' episodes are looked up again by the name of
// each version under it. A book instead takes the Audible book's ASIN as an
// admin's edit, and is refreshed from it.
//
// The root's folder is held while this runs, and everything is written in
// one transaction. FixMatch returns the work, or its root when the work
// was removed along with the old episodes. The work must be one the Viewer
// can see.
func (i *Identifier) FixMatch(ctx context.Context, v users.Viewer, work id.ID, match catalog.ExternalID) (id.ID, error) {
	w, err := i.visibleWork(ctx, v, work)
	if err != nil {
		return id.ID{}, err
	}
	if w.Kind == catalog.KindBook {
		if match.Provider != catalog.ASIN.Provider || match.Kind != catalog.ASIN.Kind {
			return id.ID{}, fault.About(ErrBookMatch, fault.Field{Name: "/matchId", Code: "invalid"})
		}
		if !parse.IsASIN(match.ID) {
			return id.ID{}, fmt.Errorf("%w: %q is no ASIN", catalog.ErrInvalid, match.ID)
		}
		err := i.db.Write(ctx, func(ctx context.Context, tx *store.Tx) error {
			if err := i.deps.Catalog.SetASIN(ctx, tx, work, match.ID); err != nil {
				return err
			}
			return i.deps.Metadata.Refresh(ctx, tx, work)
		})
		return work, err
	}
	root, err := i.matchable(ctx, w, match)
	if err != nil {
		return id.ID{}, err
	}
	lang, _, err := i.deps.Metadata.Locale(ctx, root)
	if err != nil {
		return id.ID{}, err
	}
	rctx, cancel := context.WithTimeout(ctx, requestWait)
	c, err := i.deps.Metadata.Resolve(rctx, match, lang)
	cancel()
	if err != nil {
		return id.ID{}, err
	}
	err = i.withFolders(ctx, root, func(folders []*snapshot) error {
		return i.fixMatch(ctx, root, c, folders)
	})
	if err != nil {
		return id.ID{}, err
	}
	if _, err := i.deps.Catalog.Work(ctx, work); errors.Is(err, catalog.ErrNotFound) {
		return root, nil
	}
	return work, nil
}

// visibleWork returns a work the Viewer can see.
func (i *Identifier) visibleWork(ctx context.Context, v users.Viewer, work id.ID) (catalog.Work, error) {
	if err := i.deps.Catalog.Visible(ctx, v, work); err != nil {
		return catalog.Work{}, err
	}
	return i.deps.Catalog.Work(ctx, work)
}

// matchable returns the root work a work's Fix match describes: its series, or
// the movie itself. An extra or another video has no
// match, and a match of the wrong kind is refused.
func (i *Identifier) matchable(ctx context.Context, w catalog.Work, match catalog.ExternalID) (id.ID, error) {
	if w.Kind == catalog.KindExtra {
		return id.ID{}, fmt.Errorf("%w: an extra has no match to fix", ErrInvalid)
	}
	root := w.Root
	t, err := i.deps.Catalog.Work(ctx, root)
	if err != nil {
		return id.ID{}, err
	}
	if t.Kind != catalog.KindMovie && t.Kind != catalog.KindSeries || match.Kind != string(t.Kind) {
		return id.ID{}, fmt.Errorf("%w: a %s can't be matched to a %s", ErrInvalid, t.Kind, match.Kind)
	}
	return root, nil
}

// fixMatch describes the root work as c, locks it, and places its folders'
// versions under it.
func (i *Identifier) fixMatch(ctx context.Context, root id.ID, c metadata.Match, folders []*snapshot) error {
	d := decision{source: sourceManual, match: &c, score: 100}
	var plans []plan
	for _, s := range folders {
		ps, err := readPlacements(ctx, i.q, s.unit.fileIDs())
		if err != nil {
			return err
		}
		stored, err := i.readStored(ctx, s, root, ps)
		if err != nil {
			return err
		}
		rctx, cancel := context.WithTimeout(ctx, requestWait)
		p, err := i.planMatch(rctx, s, stored, d)
		cancel()
		if err != nil {
			return err
		}
		plans = append(plans, p)
	}
	return i.db.Write(ctx, func(ctx context.Context, tx *store.Tx) error {
		for _, p := range plans {
			if err := i.apply(ctx, tx, p, true); err != nil {
				return err
			}
		}
		if len(plans) == 0 {
			if err := i.fixRoot(ctx, tx, root, d); err != nil {
				return err
			}
		}
		return i.deps.Metadata.Refresh(ctx, tx, root)
	})
}

// fixRoot locks the root when none of its folders can be reassigned.
func (i *Identifier) fixRoot(ctx context.Context, tx *store.Tx, root id.ID, d decision) error {
	q := dbq.New(tx)
	st, err := q.WorkState(ctx, root)
	if err != nil {
		return err
	}
	err = i.deps.Catalog.Batch(ctx, tx, func(b *catalog.Batch) error {
		_, err := i.describe(ctx, tx, b, root, st, *d.match, true)
		return err
	})
	if err != nil {
		return err
	}
	f, err := q.FolderOf(ctx, root)
	if errors.Is(err, sql.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	return putMatch(ctx, q, f.LibraryID, f.Subject, d, "")
}

// withFolders holds the work's folders through the manual edit. Lock in
// key order so overlapping edits cannot deadlock. One file per key is
// enough to read its folder, even for a series with hundreds of episodes.
func (i *Identifier) withFolders(ctx context.Context, work id.ID, edit func([]*snapshot) error) error {
	files, err := i.q.FilesOfWork(ctx, work)
	if err != nil {
		return err
	}
	libs := map[id.ID]catalog.Library{}
	first := map[string]dbq.FilesOfWorkRow{}
	for _, f := range files {
		lib, ok := libs[f.LibraryID]
		if !ok {
			lib, err = i.deps.Catalog.Library(ctx, f.LibraryID)
			if err != nil {
				return err
			}
			libs[f.LibraryID] = lib
		}
		key := lockKey(lib, f.RelPath)
		if _, ok := first[key]; !ok {
			first[key] = f
		}
	}

	var folders []*snapshot
	for _, key := range slices.Sorted(maps.Keys(first)) {
		unlock, err := i.folders.Lock(ctx, key)
		if err != nil {
			return err
		}
		defer unlock()

		row := first[key]
		s, err := i.manualSnapshot(ctx, work, libs[row.LibraryID], row)
		if err != nil {
			return err
		}
		if s != nil {
			folders = append(folders, s)
		}
	}
	return edit(folders)
}

// manualSnapshot skips ignored files and files moved into another work's
// folder before the next scan. A manual edit must not claim that folder.
func (i *Identifier) manualSnapshot(ctx context.Context, work id.ID, lib catalog.Library, row dbq.FilesOfWorkRow) (*snapshot, error) {
	f, err := i.deps.Catalog.File(ctx, row.ID)
	if err != nil {
		return nil, err
	}
	if f.Library != lib.ID || f.RelPath != row.RelPath {
		return nil, errStale // the lock is for the old location
	}
	units, err := i.classifyFolder(ctx, lib, f)
	if err != nil {
		return nil, err
	}
	for _, u := range units {
		if !u.has(f.ID) {
			continue
		}
		link, err := i.q.FolderWork(ctx, dbq.FolderWorkParams{LibraryID: lib.ID, Subject: u.subject})
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return nil, err
		}
		if !link.IsZero() && link != work {
			return nil, nil
		}
		return i.unitSnapshot(lib, u)
	}
	return nil, nil
}

// Unmatch returns a movie or series to the state identify gives files that
// nothing matched.
//
// The work stays, with its watch state, but loses its external IDs,
// metadata and artwork. It takes its title and year from its file names and
// becomes provisional. A series' episodes are numbered from their names
// again, and their state follows them.
//
// Its folders' decisions become a manual unmatched decision, and the work
// is locked, so automatic matching leaves it alone until a FixMatch.
// Unmatch returns the work it unmatched. The work must be one the Viewer
// can see.
func (i *Identifier) Unmatch(ctx context.Context, v users.Viewer, work id.ID) (id.ID, error) {
	w, err := i.visibleWork(ctx, v, work)
	if err != nil {
		return id.ID{}, err
	}
	if w.Kind != catalog.KindMovie && w.Kind != catalog.KindSeries {
		return id.ID{}, fmt.Errorf("%w: only a movie or series can be unmatched", ErrInvalid)
	}

	err = i.withFolders(ctx, work, func(folders []*snapshot) error {
		return i.unmatch(ctx, w, folders)
	})
	if err != nil {
		return id.ID{}, err
	}
	return work, nil
}

func (i *Identifier) unmatch(ctx context.Context, w catalog.Work, folders []*snapshot) error {
	if len(folders) == 0 {
		return fmt.Errorf("%w: the work has no files to name it by", ErrInvalid)
	}
	u := folders[0].unit
	return i.db.Write(ctx, func(ctx context.Context, tx *store.Tx) error {
		return i.deps.Catalog.Batch(ctx, tx, func(b *catalog.Batch) error {
			// Artwork goes first, while the work still has the trailers that own some of it.
			if err := i.deps.Metadata.ClearArtwork(ctx, tx, w.ID); err != nil {
				return err
			}
			if err := b.Unmatch(ctx, w.ID, u.localTitle(), u.year); err != nil {
				return err
			}
			q := dbq.New(tx)
			for _, s := range folders {
				if err := i.unmatchFolder(ctx, tx, b, q, w, s); err != nil {
					return err
				}
			}
			return nil
		})
	})
}

func (i *Identifier) unmatchFolder(ctx context.Context, tx *store.Tx, b *catalog.Batch, q *dbq.Queries, w catalog.Work, s *snapshot) error {
	if w.Kind == catalog.KindSeries {
		ps, err := readPlacements(ctx, q, s.unit.fileIDs())
		if err != nil {
			return err
		}
		for _, e := range s.unit.versions {
			p := ps.of(e)
			if p == nil || p.foreign(w.ID) {
				continue // not an episode of this series
			}
			works, err := i.parsedEpisodes(ctx, tx, w.ID, e)
			if err != nil {
				return err
			}
			if slices.Equal(works, p.workIDs()) {
				continue
			}
			if err := i.reassign(ctx, tx, b, p.version, works); err != nil {
				return err
			}
		}
	}
	return putMatch(ctx, q, s.lib.ID, s.unit.subject, decision{source: sourceManual}, "")
}
