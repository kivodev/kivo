package playback

import (
	"context"
	"slices"
	"strings"

	"github.com/mmcdole/kivo/internal/activity"
	"github.com/mmcdole/kivo/internal/config"
	"github.com/mmcdole/kivo/internal/media"
)

// ReportAcceleratorProblems records startup accelerator warnings in the
// activity feed once the startup accelerator test finishes.
func (s *Service) ReportAcceleratorProblems(ctx context.Context) {
	if s.deps.Activity == nil {
		return
	}
	caps := s.deps.Accelerators.Capabilities()
	accelerated := len(caps.Accelerators) > 0
	if len(caps.Problems) > 0 && !accelerated {
		var lines []string
		for _, p := range caps.Problems {
			lines = append(lines, p.Name+": "+problemText(p))
		}
		s.deps.Activity.RecordProblem(ctx, activity.Problem{
			Component: "playback", Code: "gpuUnusable", Severity: activity.Warning, RaisedAt: s.created,
			Message: "Hardware acceleration is unavailable. " + strings.Join(lines, ". ") + ".",
		})
	}
	switch setting := s.deps.Settings.Get().Accelerator; {
	case setting == config.AcceleratorNone && (accelerated || len(caps.Problems) > 0):
		s.deps.Activity.RecordProblem(ctx, activity.Problem{
			Component: "playback", Code: "noAccelerator", Severity: activity.Info, RaisedAt: s.created,
			Message: "Hardware acceleration is off. Video is transcoded on the CPU.",
		})
	case setting != config.AcceleratorNone && setting != config.AcceleratorAuto && caps.Tested &&
		!slices.ContainsFunc(caps.Accelerators, func(a media.Caps) bool { return string(a.Accelerator) == setting }):
		s.deps.Activity.RecordProblem(ctx, activity.Problem{
			Component: "playback", Code: "acceleratorMissing", Severity: activity.Warning, RaisedAt: s.created,
			Message: "The accelerator " + setting + " isn't available. Video is transcoded on the CPU.",
		})
	}
	if caps.Tested && len(caps.CPU.Encoders) == 0 {
		s.deps.Activity.RecordProblem(ctx, activity.Problem{
			Component: "playback", Code: "cpuFailed", Severity: activity.Error, RaisedAt: s.created,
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
