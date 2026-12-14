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
	if cpuReason != "" {
		return nil, cpuReason
	}
	caps := s.deps.Accelerators.Capabilities()
	accel := slices.Clone(caps.Accelerators)
	setting := s.deps.Settings.Get().Accelerator
	switch {
	case len(accel) == 0 && len(caps.Problems) == 0:
		return nil, "" // there's no accelerator, so the CPU is the only choice
	case setting == config.AcceleratorNone:
		return nil, delivery.ReasonNoAccelerator
	case setting != config.AcceleratorAuto:
		accel = slices.DeleteFunc(accel, func(a media.Caps) bool { return string(a.Accelerator) != setting })
	}
	if len(accel) == 0 {
		return nil, delivery.ReasonAcceleratorUnsupported
	}
	return accel, ""
}

// H.264 is always available on the CPU. Only devices can add HEVC.
func encoders(accel []media.Caps) []delivery.Encoder {
	var out []delivery.Encoder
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

// chooseAccelerator uses one snapshot for both the rendition and device.
// Recheck only video encodes, since a device may have gone away since planning.
func (s *Planner) chooseAccelerator(c *Plan) error {
	if !c.TranscodesVideo() {
		return nil
	}
	accel, why := s.accelerators(c.cpuReason)
	if current := encoders(accel); !slices.Equal(current, c.input.Encoders) {
		c.input.Encoders = current
		c.Decision = delivery.Decide(c.input)
		if err := c.checkPlayable(); err != nil {
			return err
		}
	}
	i := slices.IndexFunc(c.Decision.Tracks, func(t delivery.TrackDecision) bool { return t.Type == media.Video && t.Selected })
	t, v := &c.Decision.Tracks[i], c.Decision.Tracks[i].Video
	for _, a := range accel {
		if _, ok := a.Encoder(v.Codec); ok && encoderOn(a, v.Codec).Supports(v.Codec, v.HDR == media.ToneMap, c.Decision.BurnedIn()) {
			t.Accelerator, t.Encoder, t.SoftwareReason = a.Accelerator, a.Name, ""
			return nil
		}
	}
	if why == "" && len(accel) > 0 {
		why = delivery.ReasonAcceleratorUnsupported
	}
	t.Accelerator, t.Encoder, t.SoftwareReason = "", "CPU", why
	return nil
}

// HasAccelerator reports whether hardware encoding is enabled and available.
func (s *Planner) HasAccelerator() bool {
	devices, _ := s.accelerators("")
	return len(devices) > 0
}
