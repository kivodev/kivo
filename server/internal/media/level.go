package media

// codecLevel is a level an encoder may pick for a picture size and frame
// rate. The encoder picks the lowest level whose limits per frame and per
// second hold the picture.
type codecLevel struct {
	frame, second float64 // limits in macroblocks for H.264, or in luma samples for HEVC
	level         int
}

// avcLevels are H.264's levels from 3.1 up, as encoders pick them. An
// encode beyond 5.2 is labeled 5.2.
var avcLevels = []codecLevel{
	{3600, 108000, 31},
	{8192, 245760, 41},
	{8704, 522240, 42},
	{22080, 589824, 50},
	{36864, 983040, 51},
	{36864, 2073600, 52},
}

// hevcLevels are HEVC's levels from 3.1 up. An encode beyond 6.2 is
// labeled 6.2.
var hevcLevels = []codecLevel{
	{983040, 33177600, 93},
	{2228224, 66846720, 120},
	{2228224, 133693440, 123},
	{8912896, 267386880, 150},
	{8912896, 534773760, 153},
	{8912896, 1069547520, 156},
	{35651584, 1069547520, 180},
	{35651584, 2139095040, 183},
	{35651584, 4278190080, 186},
}

// EncodedLevel estimates the encoder's level in the same units as Track.Level.
func EncodedLevel(codec Codec, w, h int, rate float64) int {
	switch codec {
	case H264:
		mbs := float64(((w + 15) / 16) * ((h + 15) / 16))
		return pickLevel(avcLevels, mbs, mbs*rate)
	case HEVC:
		samples := float64(w * h)
		return pickLevel(hevcLevels, samples, samples*rate)
	}
	return 0
}

func pickLevel(levels []codecLevel, frame, second float64) int {
	for _, l := range levels {
		if frame <= l.frame && second <= l.second {
			return l.level
		}
	}
	return levels[len(levels)-1].level
}
