package markers

import (
	"context"
	"fmt"

	"github.com/mmcdole/kivo/internal/markers/dbq"
	"github.com/mmcdole/kivo/internal/store"
	"github.com/mmcdole/kivo/internal/tasks"
)

// prune is the nightly "Clean intro and credits" task. It first removes the
// fingerprints no file needs: those of files that no longer exist, and
// those of a file's older generations and versions. It then removes the
// markers found and decisions made at older generations. A file gone from
// disk keeps its fingerprints while its row is kept, in case it comes back.
func (s *Service) prune(ctx context.Context) error {
	removed, kept, err := s.results.Prune(ctx, tasks.Progress)
	if err != nil {
		return err
	}
	stale, err := s.pruneMarkers(ctx)
	if err != nil {
		return err
	}
	tasks.Summarize(ctx, fmt.Sprintf("Removed %d fingerprints and %d stale markers. %d files still have fingerprints.", removed, stale, kept))
	return nil
}

// pruneMarkers removes the markers and decisions recorded for files at an
// older generation than the file's current one. It works a batch at a time
// and returns how many rows it removed.
func (s *Service) pruneMarkers(ctx context.Context) (int64, error) {
	var total int64
	for _, prune := range []func(*dbq.Queries, context.Context, int64) (int64, error){(*dbq.Queries).PruneMarkers, (*dbq.Queries).PruneDecided} {
		err := s.db.Drain(ctx, func(ctx context.Context, tx *store.Tx) (int, error) {
			n, err := prune(dbq.New(tx), ctx, store.BatchSize)
			if err == nil {
				tx.AfterCommit(func() { total += n })
			}
			return int(n), err
		})
		if err != nil {
			return total, err
		}
	}
	return total, nil
}
