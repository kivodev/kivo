package markers

import (
	"cmp"
	"context"
	"database/sql"
	"errors"
	"log/slog"
	"slices"
	"time"

	"github.com/mmcdole/kivo/internal/catalog"
	"github.com/mmcdole/kivo/internal/id"
	"github.com/mmcdole/kivo/internal/markers/dbq"
	"github.com/mmcdole/kivo/internal/markers/detect"
	"github.com/mmcdole/kivo/internal/media"
	"github.com/mmcdole/kivo/internal/store"
	"github.com/mmcdole/kivo/internal/tasks"
)

// What detection decided for a file, as its marker_file row records it.
const (
	decidedDone = "done" // it found markers
	decidedNone = "none" // it found none
)

// playedLately is how recently a series must have been played for its
// seasons to have their markers found first.
const playedLately = 30 * 24 * time.Hour

// find finds one episode file's markers. It fingerprints the file, unless
// its library finds no markers or the file is fingerprinted already. Then
// it decides the file's season once none of the season's other files is
// still to be read. A file fingerprinted before is decided at once, because
// a later read may never have decided its season. A file the media package
// can't read is recorded as failed. It isn't read again until it changes,
// and it counts as read for its season.
func (s *Service) find(ctx context.Context, file id.ID) error {
	f, err := s.deps.Catalog.File(ctx, file)
	switch {
	case errors.Is(err, catalog.ErrNotFound):
		return nil // deleted, or merged into a gone file by a move
	case err != nil:
		return err
	case !f.Present || f.Probe.Duration <= 0 || !s.deps.Media.Chromaprint(ctx):
		return nil
	}
	if settled, err := s.settled(ctx, f.ID, detect.RulesVersion); settled || err != nil {
		return err
	}
	ep, err := s.q.FileSeason(ctx, f.ID)
	if errors.Is(err, sql.ErrNoRows) {
		return nil // not an episode's
	}
	if err != nil {
		return err
	}
	lib, err := s.deps.Catalog.Library(ctx, f.Library)
	if err != nil || lib.Markers == catalog.Never {
		return err
	}
	if !s.fingerprinted(f.ID, f.Generation) {
		if err := s.results.Room.Check(); err != nil {
			return err
		}
		fp, err := s.fingerprint(ctx, fileToRead{File: f, part: int(ep.Part.Int64), parts: int(ep.Parts)}, ep.OriginalLanguage)
		switch {
		case ctx.Err() != nil:
			return ctx.Err() // the task stopped or the window closed, which isn't the file's failure
		case errors.Is(err, media.ErrSourceCorrupt), errors.Is(err, media.ErrUnsupported):
			err = s.fail(ctx, f, err)
		case err == nil:
			err = s.keepFingerprint(ctx, f, fp)
		}
		if err != nil {
			return err
		}
		if waiting, err := s.waiting(ctx, ep.SeasonID); waiting || err != nil {
			return err // the season's last file to be read decides it
		}
	}
	return s.decide(ctx, ep.SeasonID)
}

// settled reports whether a file's markers are decided at its generation
// by rules, or failed at it.
func (s *Service) settled(ctx context.Context, file id.ID, rules int64) (bool, error) {
	return s.q.Settled(ctx, dbq.SettledParams{ID: file, Rules: rules})
}

// waiting reports whether any of a season's files is still to be read,
// meaning it is neither fingerprinted nor failed. It reads the season's file
// list directly rather than loading full catalog.File records for every
// episode.
func (s *Service) waiting(ctx context.Context, season id.ID) (bool, error) {
	if _, err := s.q.Season(ctx, season); errors.Is(err, sql.ErrNoRows) {
		return false, nil
	} else if err != nil {
		return false, err
	}
	rows, err := s.q.SeasonFiles(ctx, season)
	if err != nil || len(rows) == 0 {
		return false, err
	}
	lib, err := s.deps.Catalog.Library(ctx, rows[0].LibraryID)
	if err != nil || lib.Markers == catalog.Never {
		return false, err
	}
	seen := make(map[id.ID]bool, len(rows))
	for _, row := range rows {
		if seen[row.ID] {
			continue
		}
		seen[row.ID] = true
		if s.fingerprinted(row.ID, row.Generation) {
			continue
		}
		failed, err := s.settled(ctx, row.ID, -1) // no rules version is -1, so only a failure counts
		if err != nil || !failed {
			return !failed, err
		}
	}
	return false, nil
}

// Placed asks for the markers of each placed episode's files once tx
// commits. It does so only when lib finds markers as media is added.
func (s *Service) Placed(ctx context.Context, tx *store.Tx, lib catalog.Library, episodes []id.ID) error {
	if lib.Markers != catalog.NightlyAndAdded {
		return nil
	}
	files, err := dbq.New(tx).EpisodeFiles(ctx, id.Set(episodes...))
	if err != nil {
		return err
	}
	tx.AfterCommit(func() { s.deps.Tasks.Enqueue(TaskFindMarkers, files...) })
	return nil
}

// fail records that a file's fingerprint failed at its generation, with
// the reason. It settles a file only for a failure. The done and none
// outcomes are recorded with the markers, by storeFile.
func (s *Service) fail(ctx context.Context, f catalog.File, failure error) error {
	slog.WarnContext(ctx, "markers: can't fingerprint it", "file", f.RelPath, "err", failure)
	return s.db.Write(ctx, func(ctx context.Context, tx *store.Tx) error {
		return dbq.New(tx).SetFailed(ctx, dbq.SetFailedParams{
			FileID: f.ID, Generation: f.Generation, Rules: detect.RulesVersion,
			Reason: sql.NullString{String: failure.Error(), Valid: true}, UpdatedAt: time.Now().UnixMilli(),
		})
	})
}

// pending lists what the task has left, in the order markerSeasons gives.
// It lists the episode files, in every library that finds markers, whose
// markers aren't decided at their generation by the current rules and
// haven't failed at it. Without Chromaprint there's nothing to
// fingerprint, so nothing is pending.
func (s *Service) pending(ctx context.Context) ([]id.ID, error) {
	if !s.deps.Media.Chromaprint(ctx) {
		return nil, nil
	}
	rows, err := s.q.MarkerSeasons(ctx, detect.RulesVersion)
	if err != nil {
		return nil, err
	}
	var out []id.ID
	for _, sn := range markerSeasons(rows, time.Now()) {
		for _, f := range sn.files {
			if !f.Settled {
				out = append(out, f.ID)
			}
		}
	}
	return out, nil
}

// pendingCount counts the files pending lists.
func (s *Service) pendingCount(ctx context.Context) (int, error) {
	if !s.deps.Media.Chromaprint(ctx) {
		return 0, nil // nothing to fingerprint, so nothing pending
	}
	left, err := s.q.CountPending(ctx, detect.RulesVersion)
	return int(left), err
}

// failed lists the files whose fingerprint failed at their generation.
func (s *Service) failed(ctx context.Context) ([]tasks.Failure, error) {
	return tasks.FileFailures(s.q.Failed(ctx))
}

// retry forgets the failures of the given files, or of every file when
// none are given. It returns the files to fingerprint again.
func (s *Service) retry(ctx context.Context, files ...id.ID) ([]id.ID, error) {
	return tasks.RetryForget(ctx, s.db, func(ctx context.Context, tx *store.Tx, p dbq.ForgetParams) ([]id.ID, error) {
		return dbq.New(tx).Forget(ctx, p)
	}, files...)
}

// markerSeason is a season the nightly task looks at.
type markerSeason struct {
	id            id.ID
	played, added int64
	files         []dbq.MarkerSeasonsRow
}

// markerSeasons groups the rows by season, in the order the nightly task
// does them. Seasons of series played within playedLately of now come
// first, most recently played first. The rest follow, ordered by their
// episodes' latest addition.
func markerSeasons(rows []dbq.MarkerSeasonsRow, now time.Time) []markerSeason {
	var out []markerSeason
	for _, r := range rows {
		if n := len(out); n == 0 || out[n-1].id != r.SeasonID {
			played := r.PlayedAt
			if now.Sub(time.UnixMilli(played)) > playedLately {
				played = 0
			}
			out = append(out, markerSeason{id: r.SeasonID, played: played, added: r.AddedAt})
		}
		out[len(out)-1].files = append(out[len(out)-1].files, r)
	}
	slices.SortStableFunc(out, func(a, b markerSeason) int {
		return cmp.Or(cmp.Compare(b.played, a.played), cmp.Compare(b.added, a.added))
	})
	return out
}

// decide decides the markers of a season's episodes from their files'
// kept fingerprints, without reading any media, and stores them.
func (s *Service) decide(ctx context.Context, season id.ID) error {
	sn, err := s.season(ctx, season)
	if err != nil || len(sn.files) == 0 {
		return err
	}
	s.fingerprints(&sn)
	return s.storeMarkers(ctx, sn, detect.Decide(sn.markerFiles()))
}

// storeMarkers stores each fingerprinted file's markers at the generation
// they were found for. They replace the markers found before, and the
// file's decision is recorded with them. A file that changed since is left
// for its next run.
func (s *Service) storeMarkers(ctx context.Context, sn seasonFiles, found map[id.ID][]detect.Marker) error {
	return s.db.Write(ctx, func(ctx context.Context, tx *store.Tx) error {
		q := dbq.New(tx)
		for _, f := range sn.files {
			if f.fingerprint == nil {
				continue
			}
			if err := storeFile(ctx, q, f, found[f.ID]); err != nil {
				return err
			}
		}
		return nil
	})
}

// storeFile stores one file's markers and its marker_file row through q,
// unless the file changed since the markers were found.
func storeFile(ctx context.Context, q *dbq.Queries, f seasonFile, found []detect.Marker) error {
	cur, err := q.FileGeneration(ctx, f.ID)
	if errors.Is(err, sql.ErrNoRows) || err == nil && cur != f.Generation {
		return nil
	}
	if err != nil {
		return err
	}
	if err := q.DeleteFoundMarkers(ctx, f.ID); err != nil {
		return err
	}
	for _, m := range found {
		err := q.InsertMarker(ctx, dbq.InsertMarkerParams{
			FileID: f.ID, Generation: f.Generation, Kind: m.Kind, Source: string(FingerprintSource),
			StartMs: m.Start.Milliseconds(), EndMs: sql.NullInt64{Int64: m.End.Milliseconds(), Valid: true},
			Final: m.Final, Reason: m.Reason,
		})
		if err != nil {
			return err
		}
	}
	state := decidedNone
	if len(found) > 0 {
		state = decidedDone
	}
	return q.SetDecided(ctx, dbq.SetDecidedParams{
		FileID: f.ID, Generation: f.Generation, Rules: detect.RulesVersion, State: state, UpdatedAt: time.Now().UnixMilli(),
	})
}
