package mediaplan

import (
	"slices"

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
// Accelerator setting, best first. When there are none, it also returns
// why the CPU is used.
func (s *Planner) accelerators(cpuReason delivery.Reason) ([]media.Caps, delivery.Reason) {
	caps := s.deps.Accelerators.Capabilities()
	accel := slices.Clone(caps.Accelerators)
	setting := s.deps.Settings.Get().Accelerator
	switch {
	case len(accel) == 0 && len(caps.Problems) == 0:
		return nil, "" // there's no accelerator, so the CPU is the only choice
	case setting == config.AcceleratorNone:
		return nil, delivery.ReasonNoAccelerator
	case cpuReason != "":
		return nil, cpuReason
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
func (s *Planner) encoders(cpu bool) []delivery.Encoder {
	out := []delivery.Encoder{{Codec: media.H264, ToneMap: true, BurnIn: true}}
	if cpu {
		return out
	}
	accel, _ := s.accelerators("")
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
func (s *Planner) chooseAccelerator(c *Plan) bool {
	i := slices.IndexFunc(c.Decision.Tracks, func(t delivery.TrackDecision) bool { return t.Type == media.Video && t.Selected && t.Transcoded() })
	if i < 0 {
		return true
	}
	t, v := &c.Decision.Tracks[i], c.Decision.Tracks[i].Video
	accel, why := s.accelerators(c.cpuReason)
	for _, a := range accel {
		if _, ok := a.Encoder(v.Codec); ok && encoderOn(a, v.Codec).Supports(v.Codec, v.HDR == media.ToneMap, c.Decision.BurnedIn()) {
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

// HasAccelerator reports whether hardware encoding is enabled and available.
func (s *Planner) HasAccelerator() bool {
	devices, _ := s.accelerators("")
	return len(devices) > 0
}
