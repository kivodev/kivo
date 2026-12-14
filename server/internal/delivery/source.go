package delivery

import (
	"slices"
	"strings"

	"github.com/mmcdole/kivo/internal/id"
	"github.com/mmcdole/kivo/internal/media"
)

// SourceTrack is a video or audio track of the version, with the catalog
// ID clients choose it by.
type SourceTrack struct {
	ID id.ID
	media.Track
}

// Source is the version being decided: its container, its tracks, and
// the ones selected.
type Source struct {
	Container string // as probed, such as "matroska,webm" or "mov,mp4,m4a,3gp,3g2,mj2"
	Ext       string // the first part's extension, lowercase, such as ".mkv"
	Bitrate   int
	Video     *SourceTrack // the video played; nil for audio alone
	Audio     *SourceTrack // the audio track selected
	// DefaultAudio means the selected audio track is the one a plain file
	// plays.
	DefaultAudio bool
	Subtitle     *SubtitleSource // the subtitle track selected; nil means off
	// Tracks are the version's video and audio tracks in the file's order,
	// cover art left out. Subtitles are its subtitle tracks, embedded and
	// then its subtitle files.
	Tracks    []SourceTrack
	Subtitles []SubtitleSource
	Remuxable bool // the container indexes keyframes no more than 20 s apart
}

// SubtitleSource is a subtitle track of the version.
type SubtitleSource struct {
	Track   id.ID       // the catalog track
	Index   int         // an embedded track's stream index; -1 for a subtitle file
	Codec   media.Codec // subrip, ass, webvtt, mov_text, hdmv_pgs_subtitle, dvd_subtitle
	OwnFile bool        // the track is a file next to the video, or one downloaded for it
	// Prepared means an embedded track's extraction is made and, for ASS,
	// every font it uses is ready to serve (the subtitles package's
	// ExtractedAt). The client can then draw it from a file. Otherwise a play
	// carries a text track in the stream as plain WebVTT, and burns in a
	// PGS track.
	Prepared bool
}

// ready reports whether the track can be served as a file for the
// target. A download and its subtitles are prepared before the download is
// ready, so its tracks are decided as they will be once prepared.
func (s SubtitleSource) ready(t Target) bool { return s.OwnFile || s.Prepared || t == TargetFile }

// containerNames are the names a client lists the source's container by.
// ffprobe reports MKV and WebM the same way ("matroska,webm"), so a
// Matroska file counts as WebM only when its codecs are ones WebM allows.
// MP4, MOV and M4A are one family, which every MP4 player plays, and
// MPEG-TS is ts, or m2ts for a Blu-ray file.
func containerNames(src Source) []string {
	var names []string
	for _, n := range strings.Split(src.Container, ",") {
		switch n {
		case "matroska":
			names = append(names, "mkv")
		case "webm":
			if webmCodecs(src) {
				names = append(names, "webm")
			}
		case "mov":
			names = append(names, "mp4")
			if src.Ext == ".mov" {
				names = append(names, "mov")
			}
		case "m4a":
			if src.Ext == ".m4a" || src.Ext == ".m4b" {
				names = append(names, "m4a")
			}
		case "mpegts":
			if src.Ext == ".m2ts" || src.Ext == ".mts" {
				names = append(names, "m2ts")
			} else {
				names = append(names, "ts")
			}
		case "3gp", "3g2", "mj2":
		default:
			names = append(names, n)
		}
	}
	slices.Sort(names)
	return slices.Compact(names)
}

func webmCodecs(src Source) bool {
	if src.Video != nil && !slices.Contains([]string{"vp8", "vp9", "av1"}, string(src.Video.Codec)) {
		return false
	}
	return src.Audio == nil || slices.Contains([]string{"opus", "vorbis"}, string(src.Audio.Codec))
}
