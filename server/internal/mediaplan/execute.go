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
	boost := c.Decision.DialogueBoost != nil && c.Decision.DialogueBoost.Enabled
	stream, err := runTranscode(ctx, p, c, func(spec transcode.Spec) (*transcode.Stream, error) {
		spec.WaitForFirstSegment = c.TranscodesVideo() || boost
		return p.deps.Transcoder.Open(ctx, spec, start)
	})
	// A file that needed streaming only for dialogue boost can still play.
	if err != nil && ctx.Err() == nil && boost {
		plain := c.input
		plain.DialogueBoost = false
		if d := delivery.Decide(plain); d.Delivery == delivery.File {
			d.DialogueBoost = nil
			c.input, c.Decision = plain, d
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
		spec, err := p.spec(ctx, c)
		if err != nil {
			var zero T
			return zero, err
		}
		return run(spec)
	}
	result, err := try()
	if !errors.Is(err, transcode.ErrAcceleratedStart) {
		return result, err
	}
	// Record the device before the CPU decision clears it.
	c.cpuReason = p.softwareFallback(c, err)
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
		return &Retry{cpuReason: p.softwareFallback(c, err)}
	}
	for _, t := range c.Decision.Tracks {
		if t.Selected && (t.Type == media.Video || t.Type == media.Audio) && !t.Transcoded() {
			return &Retry{cpuReason: c.cpuReason}
		}
	}
	return nil
}

// Retry an unclassified failure in software without claiming a GPU fault.
func (p *Planner) softwareFallback(c *Plan, err error) delivery.Reason {
	if !media.IsEncoderError(err) {
		return delivery.ReasonFallback
	}
	accelerator := c.accelerator()
	slog.Warn("mediaplan: accelerator failed", "work", c.Work, "accelerator", accelerator, "err", err)
	component := "playback"
	if c.input.Target == delivery.TargetFile {
		component = "downloads"
	}
	p.deps.Problems.Record(context.Background(), activity.Problem{
		Component: component, Code: "gpuFailed", Severity: activity.Warning,
		Message: fmt.Sprintf("Accelerator %s failed: %s", accelerator, err),
	})
	return delivery.ReasonAcceleratorFailed
}
