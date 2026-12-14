package mediaplan

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/mmcdole/kivo/internal/activity"
	"github.com/mmcdole/kivo/internal/delivery"
	"github.com/mmcdole/kivo/internal/media"
	"github.com/mmcdole/kivo/internal/transcode"
)

// OpenPlayback finalizes the plan before the session is published.
// Direct play returns no stream. The caller closes any stream returned.
func (p *Planner) OpenPlayback(ctx context.Context, c *Plan, start time.Duration) (*transcode.Stream, error) {
	if c.Decision.Delivery == delivery.File {
		return nil, nil
	}
	stream, err := runTranscode(ctx, p, c, func(spec transcode.Spec) (*transcode.Stream, error) {
		return p.deps.Transcoder.Open(ctx, spec, start)
	})
	// A file that needed streaming only for dialogue boost can still play.
	if err != nil && ctx.Err() == nil && c.Decision.DialogueBoost != nil && c.Decision.DialogueBoost.Enabled {
		plain := c.Input
		plain.DialogueBoost = false
		if d := delivery.Decide(plain); d.Delivery == delivery.File {
			d.DialogueBoost = nil
			c.Input, c.Decision = plain, d
			return nil, nil
		}
	}
	return stream, err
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
	p.recordAcceleratorFailure(c, err)
	c.cpuReason = delivery.ReasonAcceleratorFailed
	p.redecide(c)
	return try()
}

// Retry tells the planner how to replace a failed play. A nil retry
// means there is no other delivery to try.
type Retry struct {
	cpuReason delivery.Reason
}

// RecordFailure reports device faults and chooses the next delivery.
// After accelerated video, retry on the CPU even for a client-side failure.
// Once software already encodes every audio and video track, stop.
func (p *Planner) RecordFailure(c *Plan, err error) *Retry {
	if c.accelerator() != "" {
		if media.IsEncoderError(err) {
			p.recordAcceleratorFailure(c, err)
			return &Retry{cpuReason: delivery.ReasonAcceleratorFailed}
		}
		return &Retry{cpuReason: delivery.ReasonFallback}
	}
	for _, t := range c.Decision.Tracks {
		if t.Selected && (t.Type == media.Video || t.Type == media.Audio) && !t.Transcoded() {
			return &Retry{cpuReason: c.cpuReason}
		}
	}
	return nil
}

func (p *Planner) recordAcceleratorFailure(c *Plan, err error) {
	accelerator := c.accelerator()
	slog.Warn("mediaplan: accelerator failed", "work", c.Work, "accelerator", accelerator, "err", err)
	p.deps.Problems.Record(context.Background(), activity.Problem{
		Component: "playback", Code: "gpuFailed", Severity: activity.Warning,
		Message: fmt.Sprintf("Accelerator %s failed: %s", accelerator, err),
	})
}
