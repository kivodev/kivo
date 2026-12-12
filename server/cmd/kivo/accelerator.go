package main

import (
	"context"
	"slices"
	"strings"
	"time"

	"github.com/mmcdole/kivo/internal/activity"
	"github.com/mmcdole/kivo/internal/config"
	"github.com/mmcdole/kivo/internal/media"
)

// Report startup diagnostics at the time the server started, even though
// the hardware checks finish later. Clients group these under playback.
func reportAcceleratorProblems(ctx context.Context, caps media.Capabilities, setting string, started time.Time, problems activity.ProblemSink) {
	accelerated := len(caps.Accelerators) > 0
	if len(caps.Problems) > 0 && !accelerated {
		var lines []string
		for _, p := range caps.Problems {
			lines = append(lines, p.Name+": "+problemText(p))
		}
		problems.Record(ctx, activity.Problem{
			Component: "playback", Code: "gpuUnusable", Severity: activity.Warning, RaisedAt: started,
			Message: "Hardware acceleration is unavailable. " + strings.Join(lines, ". ") + ".",
		})
	}
	switch {
	case setting == config.AcceleratorNone && (accelerated || len(caps.Problems) > 0):
		problems.Record(ctx, activity.Problem{
			Component: "playback", Code: "noAccelerator", Severity: activity.Info, RaisedAt: started,
			Message: "Hardware acceleration is off. Video is transcoded on the CPU.",
		})
	case setting != config.AcceleratorNone && setting != config.AcceleratorAuto && caps.Tested &&
		!slices.ContainsFunc(caps.Accelerators, func(a media.Caps) bool { return string(a.Accelerator) == setting }):
		problems.Record(ctx, activity.Problem{
			Component: "playback", Code: "acceleratorMissing", Severity: activity.Warning, RaisedAt: started,
			Message: "The accelerator " + setting + " isn't available. Video is transcoded on the CPU.",
		})
	}
	if caps.Tested && len(caps.CPU.Encoders) == 0 {
		problems.Record(ctx, activity.Problem{
			Component: "playback", Code: "cpuFailed", Severity: activity.Error, RaisedAt: started,
			Message: "The CPU failed every test encode. Video that no accelerator can encode can't be transcoded.",
		})
	}
}

// problemText says why an accelerator can't be used, for an admin.
func problemText(p media.AcceleratorProblem) string {
	switch p.Reason {
	case media.NoDeviceNode:
		return "device not found"
	case media.NoPermission:
		if p.Group != "" {
			return "permission denied for the device, which belongs to group " + p.Group
		}
		return "permission denied for the device"
	case media.NoDriver:
		return "driver not found"
	case media.TestFailed:
		return "test encode failed"
	}
	return string(p.Reason)
}
