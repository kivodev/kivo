package previews

import (
	"context"
	"fmt"

	"github.com/mmcdole/kivo/internal/cachedir"
	"github.com/mmcdole/kivo/internal/previews/dbq"
	"github.com/mmcdole/kivo/internal/store"
	"github.com/mmcdole/kivo/internal/tasks"
)

// prune is the nightly "Clean up preview thumbnails" task. It removes the
// previews no file needs: those of files that no longer exist, and those of
// a file's earlier generations. Then it forgets previews recorded as made
// that are no longer in the cache, so they're made again. A file gone from
// disk keeps its previews while its row is kept, in case it comes back.
func (s *Service) prune(ctx context.Context) error {
	removed, kept, err := s.results.Prune(ctx, tasks.Progress)
	if err != nil {
		return err
	}
	err = cachedir.PruneMissing(ctx, s.q.Made,
		func(m dbq.MadeRow) (bool, error) { return s.results.Has(m.FileID, m.Generation), nil },
		func(ctx context.Context, lost []dbq.MadeRow) error {
			return s.db.Write(ctx, func(ctx context.Context, tx *store.Tx) error {
				q := dbq.New(tx)
				for _, m := range lost {
					if err := q.Unmake(ctx, dbq.UnmakeParams(m)); err != nil {
						return err
					}
				}
				return nil
			})
		},
	)
	if err != nil {
		return err
	}
	tasks.Summarize(ctx, fmt.Sprintf("Removed %d cached previews. %d files still have previews.", removed, kept))
	return nil
}
