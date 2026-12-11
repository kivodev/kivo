package playback

import (
	"slices"

	"github.com/mmcdole/kivo/internal/delivery"
	"github.com/mmcdole/kivo/internal/media"
)

const webVTT media.Codec = "webvtt"
const pgsCodec media.Codec = "hdmv_pgs_subtitle"

// The subtitle entries a client lists for its own files.
var (
	vttFile = delivery.SubtitleEntry{Codec: webVTT, Delivery: []delivery.Mode{delivery.External}}
	assFile = delivery.SubtitleEntry{Codec: "ass", Delivery: []delivery.Mode{delivery.External}}
	pgsFile = delivery.SubtitleEntry{Codec: pgsCodec, Delivery: []delivery.Mode{delivery.External}}
	// vttStream is the WebVTT rendition every HLS player shows.
	vttStream = delivery.SubtitleEntry{Codec: webVTT, Delivery: []delivery.Mode{delivery.Stream}}
)

// alike returns capabilities that play the same codecs from a file and in
// a stream, as a native player does. Without hls, there's no stream. A
// player with a stream shows its WebVTT renditions.
func alike(containers []string, hls bool, video []delivery.VideoEntry, audio []delivery.AudioEntry, subtitles ...delivery.SubtitleEntry) delivery.Capabilities {
	d := []delivery.Mode{delivery.File}
	if hls {
		d = append(d, delivery.Stream)
		subtitles = append([]delivery.SubtitleEntry{vttStream}, subtitles...)
	}
	c := delivery.Capabilities{File: &delivery.FileCaps{Containers: containers}, Subtitles: subtitles}
	for _, v := range video {
		v.Delivery = d
		c.Video = append(c.Video, v)
	}
	for _, a := range audio {
		a.Delivery = d
		c.Audio = append(c.Audio, a)
	}
	return c
}

// browser is a typical desktop browser: MP4 and WebM, H.264 and VP9, AAC
// and Opus, HLS through MSE, WebVTT and ASS files.
var browser = alike([]string{"mp4", "webm"}, true,
	[]delivery.VideoEntry{{Codec: "h264", Profiles: []string{"High", "Main", "Constrained Baseline"}, MaxBitDepth: 8}, {Codec: "vp9", MaxBitDepth: 8}},
	[]delivery.AudioEntry{{Codec: "aac", MaxChannels: 6}, {Codec: "opus", MaxChannels: 2}, {Codec: "mp3", MaxChannels: 2}},
	vttFile, assFile)

// allDolbyVision lists every Dolby Vision profile.
var allDolbyVision = []delivery.DolbyVisionEntry{{Profile: 5}, {Profile: 7}, {Profile: 8}, {Profile: 10}}

// safari is AVPlayer: HLS, HEVC Main 10 with HDR and Dolby Vision, AC-3 and
// E-AC-3 but not DTS, and only WebVTT files.
var safari = alike([]string{"mp4"}, true,
	[]delivery.VideoEntry{{Codec: "h264", MaxBitDepth: 8}, {Codec: "hevc", MaxBitDepth: 10, HDR: []media.DynamicRange{media.HDR10, media.HLG},
		DolbyVision: allDolbyVision, DoviFallback: true}},
	[]delivery.AudioEntry{{Codec: "aac", MaxChannels: 6}, {Codec: "ac3", MaxChannels: 6}, {Codec: "eac3", MaxChannels: 6}},
	vttFile)

// noExternal takes away the subtitle files a client draws, leaving what it
// shows in a stream.
func noExternal(c delivery.Capabilities) delivery.Capabilities {
	c.Subtitles = slices.DeleteFunc(slices.Clone(c.Subtitles), func(e delivery.SubtitleEntry) bool { return slices.Contains(e.Delivery, delivery.External) })
	return c
}
