package playback

import (
	"context"
	"fmt"
	"log/slog"
	"slices"
	"strings"

	"github.com/mmcdole/kivo/internal/activity"
	"github.com/mmcdole/kivo/internal/config"
	"github.com/mmcdole/kivo/internal/delivery"
	"github.com/mmcdole/kivo/internal/media"
)

// Accelerators is what the startup accelerator test found. It's the media
// package's runner, wired in cmd/kivo. It's empty until the test finishes,
// and the CPU always works in the meantime.
type Accelerators interface {
	Capabilities() media.Capabilities
}

// accelerators returns the accelerators plays may use under the
// accelerator setting, best first. When there are none, it also returns
// why the CPU is used.
func (s *planner) accelerators(cpu bool) ([]media.Caps, delivery.Reason) {
	caps := s.deps.Accelerators.Capabilities()
	accel := slices.Clone(caps.Accelerators)
	setting := s.deps.Settings.Get().Accelerator
	switch {
	case len(accel) == 0 && len(caps.Problems) == 0:
		return nil, "" // there's no accelerator, so the CPU is the only choice
	case setting == config.AcceleratorNone:
		return nil, delivery.ReasonNoAccelerator
	case cpu:
		return nil, delivery.ReasonAcceleratorFailed
	case setting != config.AcceleratorAuto:
		accel = slices.DeleteFunc(accel, func(a media.Caps) bool { return string(a.Accelerator) != setting })
	}
	if len(accel) == 0 {
		return nil, delivery.ReasonAcceleratorUnsupported
	}
	return accel, ""
}

// encoders lists what a video transcode may be encoded on: the CPU's
// H.264, and each accelerator's codecs. The CPU's HEVC isn't listed,
// because it's too slow for playback.
func (s *planner) encoders(cpu bool) []delivery.Encoder {
	out := []delivery.Encoder{{Codec: media.H264, ToneMap: true, BurnIn: true}}
	accel, _ := s.accelerators(cpu)
	for _, a := range accel {
		for _, e := range a.Encoders {
			out = append(out, encoderOn(a, e.Codec))
		}
	}
	return out
}

// encoderOn is codec as accelerator a encodes it.
func encoderOn(a media.Caps, codec media.Codec) delivery.Encoder {
	return delivery.Encoder{Codec: codec, ToneMap: a.ToneMap != "", BurnIn: a.BurnIn != ""}
}

// chooseAccelerator names the device for a play's or a download's video
// transcode, if it has one, on the decision's video track. It's the best
// accelerator whose test passed the decided codec, plus tone mapping and
// subtitle drawing when the job needs them. Otherwise it's the CPU, with
// the reason when the server has an accelerator. It reports false when
// the CPU would have to encode a codec other than H.264.
func (s *planner) chooseAccelerator(c *choice) bool {
	i := slices.IndexFunc(c.decision.Tracks, func(t delivery.TrackDecision) bool { return t.Type == media.Video && t.Selected && t.Transcoded() })
	if i < 0 {
		return true
	}
	t, v := &c.decision.Tracks[i], c.decision.Tracks[i].Video
	accel, why := s.accelerators(c.cpu)
	for _, a := range accel {
		if _, ok := a.Encoder(v.Codec); ok && encoderOn(a, v.Codec).Supports(v.Codec, v.HDR == media.ToneMap, c.decision.BurnedIn()) {
			t.Accelerator, t.Encoder, t.SoftwareReason = a.Accelerator, a.Name, ""
			return true
		}
	}
	if why == "" && len(accel) > 0 {
		why = delivery.ReasonAcceleratorUnsupported
	}
	t.Accelerator, t.Encoder, t.SoftwareReason = "", "CPU", why
	return v.Codec == media.H264
}

// acceleratorFailed records an accelerator failing a play or a download,
// for the log and the activity feed.
func (s *planner) acceleratorFailed(c *choice, accelerator media.Accelerator, err error) {
	slog.Warn("playback: accelerator failed; using the CPU", "work", c.work, "accelerator", accelerator, "err", err)
	if s.deps.Activity != nil {
		s.deps.Activity.RecordProblem(context.Background(), activity.Problem{
			Component: "playback", Code: "gpuFailed", Severity: activity.Warning,
			Message: fmt.Sprintf("A stream switched to the CPU after accelerator %s failed: %s", accelerator, err),
		})
	}
}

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
