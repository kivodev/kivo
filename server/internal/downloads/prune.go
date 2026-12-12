package downloads

import (
	"context"
	"database/sql"
	"log/slog"
	"slices"
	"time"

	"github.com/mmcdole/kivo/internal/downloads/dbq"
	"github.com/mmcdole/kivo/internal/id"
	"github.com/mmcdole/kivo/internal/store"
)

// Prune deletes downloads that became ready or failed more than
// keepDownload ago, with their conversions. It also deletes any conversion
// that has no download. It's the nightly "Clean downloads" task.
func (s *Service) Prune(ctx context.Context) error {
	expired, err := s.pruneExpired(ctx, time.Now().Add(-keepDownload).UnixMilli())
	if err != nil {
		return err
	}
	orphans, err := s.pruneOrphans(ctx)
	if err != nil {
		return err
	}
	if removed := expired + orphans; removed > 0 {
		slog.InfoContext(ctx, "downloads: removed expired downloads", "count", removed)
	}
	return nil
}

func (s *Service) pruneExpired(ctx context.Context, before int64) (int, error) {
	removed := 0
	for {
		expired, err := s.q.ExpiredDownloads(ctx, dbq.ExpiredDownloadsParams{Before: sql.NullInt64{Int64: before, Valid: true}, Limit: store.BatchSize})
		if err != nil || len(expired) == 0 {
			return removed, err
		}
		if err := s.db.Write(ctx, func(ctx context.Context, tx *store.Tx) error {
			for _, d := range expired {
				if _, err := dbq.New(tx).DeleteDownload(ctx, d); err != nil {
					return err
				}
			}
			return nil
		}); err != nil {
			return removed, err
		}
		for _, d := range expired {
			if err := s.deps.Transcoder.DeleteDownload(d.String()); err != nil {
				return removed, err
			}
		}
		removed += len(expired)
	}
}

func (s *Service) pruneOrphans(ctx context.Context) (int, error) {
	names, err := s.deps.Transcoder.Downloads()
	if err != nil {
		return 0, err
	}
	parsed := make(map[string]id.ID, len(names))
	var kept []id.ID
	for _, n := range names {
		if d, err := id.Parse(n); err == nil {
			parsed[n] = d
			kept = append(kept, d)
		}
	}
	known, err := s.q.DownloadsAmong(ctx, id.Set(kept...))
	if err != nil {
		return 0, err
	}
	removed := 0
	for _, n := range names {
		if d, ok := parsed[n]; ok && slices.Contains(known, d) {
			continue
		}
		if err := s.deps.Transcoder.DeleteDownload(n); err != nil {
			return removed, err
		}
		removed++
	}
	return removed, nil
}
