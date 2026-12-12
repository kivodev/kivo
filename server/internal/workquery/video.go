package workquery

// Resolution classes a version's video by its width.
type Resolution string

// Resolutions.
const (
	Resolution4K    Resolution = "4k"    // 3200 pixels wide or more
	Resolution1080p Resolution = "1080p" // 1700 pixels wide or more
	Resolution720p  Resolution = "720p"  // 1200 pixels wide or more
	ResolutionSD    Resolution = "sd"
)

// ResolutionOf classes a video by its width, not its height, because a
// widescreen film is shorter than its class's height.
func ResolutionOf(width int) Resolution {
	switch {
	case width >= 3200:
		return Resolution4K
	case width >= 1700:
		return Resolution1080p
	case width >= 1200:
		return Resolution720p
	}
	return ResolutionSD
}

// Range is a video's dynamic range. Its values are the API's.
type Range string

// Ranges a rule can ask for.
const (
	HDR         Range = "hdr" // HDR10 or HLG
	DolbyVision Range = "dolbyVision"
)
