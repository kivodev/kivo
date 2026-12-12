package downloads

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/mmcdole/kivo/internal/catalog"
	"github.com/mmcdole/kivo/internal/config"
	"github.com/mmcdole/kivo/internal/delivery"
	"github.com/mmcdole/kivo/internal/downloads/dbq"
	"github.com/mmcdole/kivo/internal/id"
	"github.com/mmcdole/kivo/internal/media"
	"github.com/mmcdole/kivo/internal/mediaplan"
	"github.com/mmcdole/kivo/internal/store"
	"github.com/mmcdole/kivo/internal/tasks"
	"github.com/mmcdole/kivo/internal/transcode"
)

// preparingAtOnce is how many downloads are prepared at once.
func (s *Service) preparingAtOnce(config.Settings) int {
	if s.deps.Planner.HasAccelerator() {
		return 2
	}
	return 1
}

// prepare registers cancellation before reading the queue. Delete either
// removes the row before we see it or can stop this worker and wait for it.
// SQLite keeps unfinished work queued, so a restart needs no recovery write.
func (s *Service) prepare(ctx context.Context, download id.ID) (err error) {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	p := &preparation{cancel: cancel, done: make(chan struct{})}
	s.mu.Lock()
	if s.preparing[download] != nil {
		s.mu.Unlock()
		return nil
	}
	s.preparing[download] = p
	s.mu.Unlock()

	var user id.ID
	defer func() {
		s.mu.Lock()
		delete(s.preparing, download)
		removed := p.removed
		if removed {
			delete(s.attempts, download)
		}
		s.mu.Unlock()
		close(p.done)
		if removed {
			err = nil
		} else if !user.IsZero() {
			// Clear live progress before announcing a retry as queued.
			s.changed(user)
		}
	}()

	d, err := s.q.GetDownload(ctx, download)
	if errors.Is(err, sql.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	if state := State(d.State); state != Queued && state != Preparing {
		return nil
	}
	user = d.UserID
	return s.prepareQueued(ctx, d, p)
}

// prepareQueued keeps the queued selection but checks the files again.
// A missing version or track fails immediately. An unreadable source gets
// another pass, and cancellation leaves the download open for a restart.
func (s *Service) prepareQueued(ctx context.Context, d dbq.Download, p *preparation) error {
	plan, err := s.replan(ctx, d)
	if _, refused := errors.AsType[*mediaplan.RefusedError](err); refused || errors.Is(err, mediaplan.ErrNotFound) || errors.Is(err, catalog.ErrNotFound) {
		return s.fail(ctx, d, delivery.RefuseSourceUnreadable, err)
	}
	if err != nil {
		return err
	}

	s.mu.Lock()
	p.user, p.total = d.UserID, mediaplan.Duration(plan.Files)
	s.mu.Unlock()
	s.changed(d.UserID)
	file, why, err := s.prepareFiles(ctx, d.ID, plan, p)
	if err == nil {
		return s.publish(ctx, d, plan, file)
	}
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if errors.Is(err, media.ErrSourceUnreadable) && s.attempt(d.ID) < downloadAttempts {
		slog.WarnContext(ctx, "downloads: download's file unreadable; trying again later", "work", d.WorkID, "err", err)
		return err
	}
	return s.fail(context.WithoutCancel(ctx), d, why, err)
}

// StepConvert is the step a download's preparation reports while its
// conversion is made.
const StepConvert = "convert"

// attempt counts one more attempt at a download whose file couldn't be
// read, and returns how many there have been.
func (s *Service) attempt(download id.ID) int {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.attempts[download]++
	return s.attempts[download]
}

// prepareFiles extracts a download's subtitles when it needs them, then
// converts it if its decision says so. It returns the converted file, or
// why it failed.
func (s *Service) prepareFiles(ctx context.Context, download id.ID, c *mediaplan.Plan, p *preparation) (*transcode.ConvertedFile, delivery.Refusal, error) {
	if s.subtitlesToExtract(ctx, c) {
		if err := s.extractSubtitles(ctx, c); err != nil {
			return nil, delivery.RefuseSubtitlesUnavailable, err
		}
	}
	if c.Decision.Delivery != delivery.Conversion {
		return nil, "", nil
	}
	s.mu.Lock()
	p.started = time.Now()
	s.mu.Unlock()
	tasks.Progress(ctx, StepConvert, 0, 0)
	reached := func(at time.Duration) {
		s.mu.Lock()
		p.reached = at
		tell := time.Since(p.notified) >= progressEvery
		if tell {
			p.notified = time.Now()
		}
		s.mu.Unlock()
		if tell {
			s.changed(p.user)
		}
	}
	file, err := s.deps.Planner.ConvertDownload(ctx, c, download.String(), reached)
	switch {
	case errors.Is(err, transcode.ErrStorageFull):
		return nil, delivery.RefuseStorageFull, err
	case errors.Is(err, media.ErrSourceUnreadable):
		return nil, delivery.RefuseSourceUnreadable, err
	case err != nil:
		return nil, delivery.RefuseTranscodeFailed, err
	}
	return &file, "", nil
}

// StepExtractSubtitles is the step a download's preparation reports while
// its file's subtitles are extracted.
const StepExtractSubtitles = "extractSubtitles"

// errSubtitleUnprepared means the extraction of a download's file didn't
// make the download's subtitle.
var errSubtitleUnprepared = errors.New("subtitle wasn't prepared")

// extractSubtitles has the subtitles package prepare a download's file,
// then reads its styled subtitles again. If the download's own subtitle
// still isn't prepared, the download fails. Other tracks it delivers as
// separate files are left out if they're missing.
func (s *Service) extractSubtitles(ctx context.Context, c *mediaplan.Plan) error {
	tasks.Progress(ctx, StepExtractSubtitles, 0, 0)
	f := c.Files[0]
	err := s.deps.Subtitles.Prepare(ctx, f.ID)
	if ctx.Err() != nil {
		return ctx.Err()
	}
	s.deps.Planner.RefreshSubtitles(ctx, c)
	missing := s.deps.Planner.SubtitleToExtract(ctx, c)
	switch {
	case missing && err != nil:
		return err
	case missing:
		return fmt.Errorf("%w: track %d of %s", errSubtitleUnprepared, c.Input.Source.Subtitle.Index, f.ID)
	case err != nil:
		slog.WarnContext(ctx, "downloads: download's subtitles weren't extracted; going without them", "file", f.ID, "err", err)
	}
	return nil
}

// publish keeps a conversion only once its ready row commits. The app
// may have removed the row, or the server stopped as conversion finished.
func (s *Service) publish(ctx context.Context, d dbq.Download, plan *mediaplan.Plan, file *transcode.ConvertedFile) (err error) {
	var saved bool
	if file != nil {
		defer func() {
			if !saved {
				err = errors.Join(err, s.deps.Transcoder.DeleteDownload(d.ID.String()))
			}
		}()
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	ctx = context.WithoutCancel(ctx)
	made, err := s.encodeDelivery(ctx, plan, file)
	if err != nil {
		return err
	}
	saved, err = s.settle(ctx, dbq.SettleDownloadParams{
		ID: d.ID, State: string(Ready), Delivered: sql.NullString{String: made, Valid: true},
	})
	if saved && file != nil {
		slog.InfoContext(ctx, "downloads: download ready", "work", d.WorkID, "took", time.Since(time.UnixMilli(d.QueuedAt)).Round(time.Second))
	}
	return err
}

func (s *Service) fail(ctx context.Context, d dbq.Download, why delivery.Refusal, cause error) error {
	slog.WarnContext(ctx, "downloads: download failed", "work", d.WorkID, "reason", why, "err", cause)
	_, err := s.settle(ctx, dbq.SettleDownloadParams{
		ID: d.ID, State: string(Failed), Reason: sql.NullString{String: string(why), Valid: true},
	})
	return err
}

// settle reports whether the download was still open and the result committed.
func (s *Service) settle(ctx context.Context, result dbq.SettleDownloadParams) (bool, error) {
	result.SettledAt = sql.NullInt64{Int64: time.Now().UnixMilli(), Valid: true}
	var n int64
	err := s.db.Write(ctx, func(ctx context.Context, tx *store.Tx) error {
		var err error
		n, err = dbq.New(tx).SettleDownload(ctx, result)
		return err
	})
	if err != nil {
		return false, err
	}
	s.mu.Lock()
	delete(s.attempts, result.ID)
	s.mu.Unlock()
	return n > 0, nil
}
