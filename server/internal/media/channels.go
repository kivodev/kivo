package media

import (
	"regexp"
	"strings"
)

var layoutNumbers = regexp.MustCompile(`^\d+\.\d+(\.\d+)?$`)

// AudioProfile is the part of an audio track's profile that people choose a
// track by, beyond its codec.
type AudioProfile string

// Audio profiles.
const (
	AudioAtmos    AudioProfile = "atmos"
	AudioDTSX     AudioProfile = "dtsX"
	AudioDTSHDMA  AudioProfile = "dtsHdMa"
	AudioDTSHDHRA AudioProfile = "dtsHdHra"
)

// Layout returns the track's ffmpeg channel layout as its counts of main and
// LFE channels. It returns "5.1" for "5.1(side)", "4.0" for "quad", "2.0"
// for "stereo", and "7.1.4" unchanged. It returns "" for an unknown or empty
// layout.
func (t Track) Layout() string {
	name, _, _ := strings.Cut(strings.TrimSpace(t.ChannelLayout), "(")
	switch name {
	case "mono":
		return "1.0"
	case "stereo", "downmix":
		return "2.0"
	case "quad":
		return "4.0"
	case "hexagonal":
		return "6.0"
	case "octagonal":
		return "8.0"
	}
	if layoutNumbers.MatchString(name) {
		return name
	}
	return ""
}

// AudioProfile returns the track's notable audio profile, or empty for any
// other profile or none.
func (t Track) AudioProfile() AudioProfile {
	switch {
	case strings.Contains(t.Profile, "DTS:X"):
		return AudioDTSX
	case strings.Contains(t.Profile, "Atmos"):
		return AudioAtmos
	case strings.HasPrefix(t.Profile, "DTS-HD MA"):
		return AudioDTSHDMA
	case strings.HasPrefix(t.Profile, "DTS-HD HRA"):
		return AudioDTSHDHRA
	}
	return ""
}
