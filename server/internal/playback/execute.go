package playback

import (
	"context"
	"errors"
	"fmt"
	"log/slog"

	"github.com/mmcdole/kivo/internal/activity"
	"github.com/mmcdole/kivo/internal/transcode"
)

// runTranscode runs a play's or a download's transcode. If the
// accelerator is busy or fails as the job starts, the failure is recorded,
// the plan is rebuilt for the CPU, and the job runs again. The
// reason goes on the decision's video track. A plan whose codec no
// accelerator encodes any more is decided again before it runs.
func runTranscode(ctx context.Context, p *planner, c *plan, problems *activity.Service, run func(transcode.Spec) error) error {
	// try chooses the encoder for the video, if it transcodes video, and
	// runs the transcode the decision describes.
	try := func() error {
		if !p.chooseAccelerator(c) {
			p.redecide(c) // the decided codec's accelerator is gone
			p.chooseAccelerator(c)
		}
		spec, err := p.spec(ctx, c)
		if err != nil {
			return err
		}
		return run(spec)
	}
	err := try()
	if !errors.Is(err, transcode.ErrAcceleratorFailed) {
		return err
	}
	// The retry's chooseAccelerator clears the accelerator, so it's read first.
	acceleratorFailed(problems, c, err)
	c.cpu = true
	p.redecide(c)
	return try()
}

// acceleratorFailed records an accelerator failing a play or a download,
// for the log and the activity feed.
func acceleratorFailed(problems *activity.Service, c *plan, err error) {
	accelerator := c.accelerator()
	slog.Warn("playback: accelerator failed; using the CPU", "work", c.work, "accelerator", accelerator, "err", err)
	if problems != nil {
		problems.RecordProblem(context.Background(), activity.Problem{
			Component: "playback", Code: "gpuFailed", Severity: activity.Warning,
			Message: fmt.Sprintf("A stream switched to the CPU after accelerator %s failed: %s", accelerator, err),
		})
	}
}
