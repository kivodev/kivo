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

// prepare prepares one download. It plans the download again for
// its files as they are now, extracts the subtitles it needs from its
// file, then converts it. If the accelerator fails before producing any
// output, the conversion runs again on the CPU. Finally it settles the
// download as ready, delivering what was made, or as failed with the
// reason. A file that can't be read is tried again on later passes before
// the download fails. A download that can't be planned any more, its
// version or a track gone, fails at once. After a server restart, the
// download waits in line and starts again.
func (s *Service) prepare(ctx context.Context, download id.ID) error {
	d, err := s.q.GetDownload(ctx, download)
	if errors.Is(err, sql.ErrNoRows) {
		return nil // the app removed the download
	}
	if err != nil {
		return err
	}
	if state := State(d.State); state != Queued && state != Preparing {
		return nil
	}
	c, err := s.replan(ctx, d)
	if _, refused := errors.AsType[*mediaplan.RefusedError](err); refused || errors.Is(err, mediaplan.ErrNotFound) || errors.Is(err, catalog.ErrNotFound) {
		return s.settle(ctx, d, nil, nil, delivery.RefuseSourceUnreadable, err)
	}
	if err != nil {
		return err
	}
	if err := s.db.Write(ctx, func(ctx context.Context, tx *store.Tx) error {
		_, err := dbq.New(tx).StartDownload(ctx, d.ID)
		return err
	}); err != nil {
		return err
	}
	pctx, cancel := context.WithCancel(ctx)
	defer cancel()
	p := &preparation{user: d.UserID, cancel: cancel, total: mediaplan.Duration(c.Files), done: make(chan struct{})}
	s.mu.Lock()
	s.preparing[d.ID] = p
	s.mu.Unlock()
	// A download put back in line is told of once it's out of preparing,
	// so its status reads queued.
	requeued := false
	defer func() {
		s.mu.Lock()
		delete(s.preparing, d.ID)
		s.mu.Unlock()
		close(p.done)
		if requeued {
			s.changed(d.UserID)
		}
	}()
	s.changed(d.UserID)

	file, why, err := s.prepareFiles(pctx, d, c, p)
	s.mu.Lock()
	removed := p.removed
	s.mu.Unlock()
	switch {
	case removed:
		return nil
	case errors.Is(ctx.Err(), context.Canceled):
		// The server is stopping. The download is prepared again after a
		// restart.
		s.requeue(context.WithoutCancel(ctx), d.ID)
		requeued = true
		return ctx.Err()
	case errors.Is(err, media.ErrSourceUnreadable) && s.attempt(d.ID) < downloadAttempts:
		slog.WarnContext(ctx, "playback: download's file unreadable; trying again later", "work", d.WorkID, "err", err)
		s.requeue(ctx, d.ID)
		requeued = true
		return err
	}
	s.mu.Lock()
	delete(s.attempts, d.ID)
	s.mu.Unlock()
	return s.settle(context.WithoutCancel(ctx), d, c, file, why, err)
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
func (s *Service) prepareFiles(ctx context.Context, d dbq.Download, c *mediaplan.Plan, p *preparation) (*transcode.ConvertedFile, delivery.Refusal, error) {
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
	var file transcode.ConvertedFile
	err := mediaplan.RunTranscode(ctx, s.deps.Planner, c, s.deps.Activity, func(spec transcode.Spec) error {
		var err error
		file, err = s.deps.Transcoder.Download(ctx, d.ID.String(), spec, reached)
		return err
	})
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
		slog.WarnContext(ctx, "playback: download's subtitles weren't extracted; going without them", "file", f.ID, "err", err)
	}
	return nil
}

// requeue puts a download that stopped partway back in line.
func (s *Service) requeue(ctx context.Context, download id.ID) {
	err := s.db.Write(ctx, func(ctx context.Context, tx *store.Tx) error { return dbq.New(tx).RequeueDownload(ctx, download) })
	if err != nil {
		slog.WarnContext(ctx, "playback: requeue download", "err", err)
	}
}

// settle records a download as ready, delivering what c made with its
// converted file, or as failed with the reason. If the app removed the
// download in the meantime, the converted file is deleted instead.
func (s *Service) settle(ctx context.Context, d dbq.Download, c *mediaplan.Plan, file *transcode.ConvertedFile, why delivery.Refusal, cause error) error {
	state, reason, made := Ready, sql.NullString{}, sql.NullString{}
	if cause != nil {
		state, reason = Failed, sql.NullString{String: string(why), Valid: true}
		slog.WarnContext(ctx, "playback: download failed", "work", d.WorkID, "reason", why, "err", cause)
	} else {
		b, err := s.deliveredBy(ctx, c, file)
		if err != nil {
			return err
		}
		made = sql.NullString{String: b, Valid: true}
		if file != nil {
			slog.InfoContext(ctx, "playback: download ready", "work", d.WorkID, "took", time.Since(time.UnixMilli(d.QueuedAt)).Round(time.Second))
		}
	}
	var n int64
	err := s.db.Write(ctx, func(ctx context.Context, tx *store.Tx) error {
		var err error
		n, err = dbq.New(tx).SettleDownload(ctx, dbq.SettleDownloadParams{
			ID: d.ID, State: string(state), Reason: reason, Delivered: made, SettledAt: sql.NullInt64{Int64: time.Now().UnixMilli(), Valid: true},
		})
		return err
	})
	if err != nil {
		return err
	}
	if n == 0 && file != nil {
		return s.deps.Transcoder.DeleteDownload(d.ID.String())
	}
	s.changed(d.UserID)
	return nil
}
