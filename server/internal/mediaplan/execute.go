package mediaplan

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/mmcdole/kivo/internal/activity"
	"github.com/mmcdole/kivo/internal/transcode"
)

// OpenStream starts a planned stream. The caller owns the stream and closes it.
func (p *Planner) OpenStream(ctx context.Context, c *Plan, start time.Duration) (*transcode.Stream, error) {
	return runTranscode(ctx, p, c, func(spec transcode.Spec) (*transcode.Stream, error) {
		return p.deps.Transcoder.Open(ctx, spec, start)
	})
}

// ConvertDownload writes a planned download, reporting progress to its owner.
func (p *Planner) ConvertDownload(ctx context.Context, c *Plan, name string, reached func(time.Duration)) (transcode.ConvertedFile, error) {
	return runTranscode(ctx, p, c, func(spec transcode.Spec) (transcode.ConvertedFile, error) {
		return p.deps.Transcoder.Download(ctx, name, spec, reached)
	})
}

// runTranscode retries once on the CPU if the accelerator fails at startup.
func runTranscode[T any](ctx context.Context, p *Planner, c *Plan, run func(transcode.Spec) (T, error)) (T, error) {
	try := func() (T, error) {
		if !p.chooseAccelerator(c) {
			p.redecide(c) // the decided codec's accelerator is gone
			p.chooseAccelerator(c)
		}
		spec, err := p.spec(ctx, c)
		if err != nil {
			var zero T
			return zero, err
		}
		return run(spec)
	}
	result, err := try()
	if !errors.Is(err, transcode.ErrAcceleratorFailed) {
		return result, err
	}
	// Record the device before the CPU decision clears it.
	p.AcceleratorFailed(c, err)
	c.CPU = true
	p.redecide(c)
	return try()
}

// AcceleratorFailed reports both startup failures and failures during playback.
func (p *Planner) AcceleratorFailed(c *Plan, err error) {
	accelerator := c.Accelerator()
	slog.Warn("playback: accelerator failed; using the CPU", "work", c.Work, "accelerator", accelerator, "err", err)
	p.deps.Problems.Record(context.Background(), activity.Problem{
		Component: "playback", Code: "gpuFailed", Severity: activity.Warning,
		Message: fmt.Sprintf("A stream switched to the CPU after accelerator %s failed: %s", accelerator, err),
	})
}
