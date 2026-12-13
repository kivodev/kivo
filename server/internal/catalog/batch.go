package catalog

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"github.com/mmcdole/kivo/internal/catalog/dbq"
	"github.com/mmcdole/kivo/internal/events"
	"github.com/mmcdole/kivo/internal/id"
	"github.com/mmcdole/kivo/internal/store"
)

// Batch defers work_library updates until the transaction's catalog writes
// are done. A move or merge must include the old parent, since the final
// tree no longer links it to the episode.
type Batch struct {
	tx    *store.Tx
	q     *dbq.Queries
	works []id.ID
}

// Batch rebuilds each affected work and its ancestors once after fn succeeds.
func (c *Catalog) Batch(ctx context.Context, tx *store.Tx, fn func(*Batch) error) error {
	b := &Batch{tx: tx, q: dbq.New(tx)}
	if err := fn(b); err != nil {
		return err
	}
	if err := c.refreshLibraries(ctx, tx, b.works); err != nil {
		return fmt.Errorf("rebuild work libraries: %w", err)
	}
	return nil
}

// refreshLibraries resolves the affected works together, so episodes of
// the same season share one lookup and one rebuild of their season and series.
func (c *Catalog) refreshLibraries(ctx context.Context, tx *store.Tx, works []id.ID) error {
	if len(works) == 0 {
		return nil
	}
	affected, err := dbq.New(tx).Ancestors(ctx, id.Set(works...))
	if err != nil {
		return err
	}
	for _, w := range affected {
		if err := c.rebuildWork(ctx, tx, w); err != nil {
			return err
		}
	}
	return nil
}

// rebuildWork rebuilds one work's work_library row from its descendants.
// When the row changed and the work was a root before or is one after,
// it publishes a change for those libraries.
func (c *Catalog) rebuildWork(ctx context.Context, tx *store.Tx, w id.ID) error {
	q := dbq.New(tx)
	was, err := q.ClearWorkLibrary(ctx, w)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return err
	}
	is, err := q.FillWorkLibrary(ctx, w)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return err
	}
	if was == dbq.ClearWorkLibraryRow(is) {
		return nil
	}
	var libs []id.ID
	if was.IsRoot {
		libs = append(libs, was.LibraryID)
	}
	if is.IsRoot {
		libs = append(libs, is.LibraryID)
	}
	c.tell(tx, libs)
	return nil
}

// tell publishes libraryChanged for libs once the write commits.
func (c *Catalog) tell(tx *store.Tx, libs []id.ID) {
	if len(libs) == 0 {
		return
	}
	tx.AfterCommit(func() {
		c.bus.Publish(events.Event{Kind: events.LibraryChanged, Scope: events.Scope{Libraries: libs}})
	})
}

// refreshFiles rebuilds work_library for the works whose versions use files.
func (c *Catalog) refreshFiles(ctx context.Context, tx *store.Tx, files []id.ID) error {
	if len(files) == 0 {
		return nil
	}
	_, works, err := versionsOfFiles(ctx, dbq.New(tx), files)
	if err != nil {
		return err
	}
	return c.refreshLibraries(ctx, tx, works)
}

// versionsOfFiles returns the versions that use files, and the works those
// versions cover.
func versionsOfFiles(ctx context.Context, q *dbq.Queries, files []id.ID) (versions, works []id.ID, err error) {
	if versions, err = q.VersionsOfFiles(ctx, id.Set(files...)); err != nil {
		return nil, nil, err
	}
	works, err = q.WorksOfVersions(ctx, id.Set(versions...))
	return versions, works, err
}
