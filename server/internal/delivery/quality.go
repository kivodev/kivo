package delivery

import (
	"cmp"
	"slices"

	"github.com/mmcdole/kivo/internal/media"
)

// Limit is the lowest bitrate cap that applies, and which one it is.
type Limit struct {
	MaxBitrate int    // in bits per second; zero means no cap
	Reason     Reason // clientQualityLimit, remoteQualityLimit or bandwidthLimit
}

// Rung is one of the quality menu's fixed qualities: a bitrate cap, and
// the height of a transcode at that cap.
type Rung struct {
	Bitrate int
	Height  int
}

// Ladder is the quality menu's fixed ladder, highest first. Every client
// shows these rungs.
func Ladder() []Rung {
	var out []Rung
	for _, b := range []int{20_000_000, 12_000_000, 8_000_000, 4_000_000, 2_000_000, 1_500_000, 720_000} {
		out = append(out, Rung{Bitrate: b, Height: heightFor(b)})
	}
	return out
}

// heightFor is the tallest picture worth sending at a bitrate cap, as the
// quality menu shows it, by Plex's ladder: 8 Mbps and up gets 1080p, 2 to
// 4 Mbps gets 720p, and 1.5 Mbps gets 480p. A zero cap means no cap.
func heightFor(bitrate int) int {
	switch {
	case bitrate == 0 || bitrate >= 8_000_000:
		return 1080
	case bitrate >= 2_000_000:
		return 720
	case bitrate >= 1_500_000:
		return 480
	}
	return 360
}

// bitrateFor is an uncapped transcode's bitrate. It's the top quality for
// the picture's height, but no more than 1.5 times the source's bitrate,
// since a re-encode can't add detail.
func bitrateFor(height, source int) int {
	b := 4_000_000
	switch {
	case height > 720:
		b = 20_000_000
	case height > 480:
		b = 8_000_000
	}
	if source > 0 {
		b = min(b, max(source*3/2, 4_000_000))
	}
	return b
}

// DownloadQuality is a download's quality: the tallest picture a
// conversion sends, its video's bitrate cap and the quality it aims for,
// and whether its audio is stereo. The zero value is the
// original, which converts only what the client can't play, the same as
// streaming.
type DownloadQuality struct {
	Name     string // original, high, standard
	Height   int
	Bitrate  int // the video's cap, in bits per second
	Fidelity media.Fidelity
	// Stereo means the audio is stereo AAC at the most stereoBitrate. Other
	// downloads keep 5.1 (downloadChannels).
	Stereo bool
}

// DownloadQualities returns the qualities a video can be downloaded at, in the
// download menu's order. High is for any screen, and Standard for a phone.
func DownloadQualities() []DownloadQuality {
	return []DownloadQuality{
		{Name: "original"},
		{Name: "high", Height: 1080, Bitrate: 8_000_000},
		{Name: "standard", Height: 1080, Bitrate: 3_000_000, Fidelity: media.FidelityStandard, Stereo: true},
	}
}

// DefaultDownloadQuality is the quality of a download that names none.
const DefaultDownloadQuality = "high"

// stereoBitrate is the most bitrate a Standard download's audio keeps
// rather than encodes, the most Apple's HLS spec gives stereo AAC.
const stereoBitrate = 160_000

// Migration (downloads): remove after every client has updated past this release.

// legacyQualities are the download qualities an earlier release offered,
// each by the quality it is now. A download asked for at one, by an
// earlier app, keeps working: 1080p-high and 1080p were 1080p, which High
// is; 720p and 480p were for saving space, which Standard is.
var legacyQualities = map[string]string{"1080p-high": "high", "1080p": "high", "720p": "standard", "480p": "standard"}

// DownloadQualityNamed returns a download quality by its name.
func DownloadQualityNamed(name string) (DownloadQuality, bool) {
	// Migration (downloads): remove after every client has updated past this release.
	name = cmp.Or(legacyQualities[name], name)
	for _, q := range DownloadQualities() {
		if q.Name == name {
			return q, true
		}
	}
	return DownloadQuality{}, false
}

// downloadChannels is the fewest channels a download's audio may keep. The
// client mixes 5.1 down itself, and may later play the download on other
// speakers than the ones it reports now.
const downloadChannels = 6

// downloadCaps are a client's capabilities for a download. Unless the
// download's audio is stereo, every audio entry for a file is raised to at
// least downloadChannels.
func downloadCaps(caps Capabilities, stereo bool) Capabilities {
	if stereo {
		return caps
	}
	caps.Audio = slices.Clone(caps.Audio)
	for i, a := range caps.Audio {
		if slices.Contains(a.Delivery, File) {
			caps.Audio[i].MaxChannels = max(a.MaxChannels, downloadChannels)
		}
	}
	return caps
}
