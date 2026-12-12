package plantest

import (
	"slices"

	"github.com/mmcdole/kivo/internal/delivery"
	"github.com/mmcdole/kivo/internal/media"
)

const WebVTT media.Codec = "webvtt"
const pgsCodec media.Codec = "hdmv_pgs_subtitle"

// The subtitle entries a client lists for its own files.
var (
	VTTFile = delivery.SubtitleEntry{Codec: WebVTT, Delivery: []delivery.Mode{delivery.External}}
	ASSFile = delivery.SubtitleEntry{Codec: "ass", Delivery: []delivery.Mode{delivery.External}}
	PGSFile = delivery.SubtitleEntry{Codec: pgsCodec, Delivery: []delivery.Mode{delivery.External}}
	// VTTStream is the WebVTT rendition every HLS player shows.
	VTTStream = delivery.SubtitleEntry{Codec: WebVTT, Delivery: []delivery.Mode{delivery.Stream}}
)

// Alike returns capabilities that play the same codecs from a file and in
// a stream, as a native player does. Without hls, there's no stream. A
// player with a stream shows its WebVTT renditions.
func Alike(containers []string, hls bool, video []delivery.VideoEntry, audio []delivery.AudioEntry, subtitles ...delivery.SubtitleEntry) delivery.Capabilities {
	d := []delivery.Mode{delivery.File}
	if hls {
		d = append(d, delivery.Stream)
		subtitles = append([]delivery.SubtitleEntry{VTTStream}, subtitles...)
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

// Browser is a typical desktop browser: MP4 and WebM, H.264 and VP9, AAC
// and Opus, HLS through MSE, WebVTT and ASS files.
var Browser = Alike([]string{"mp4", "webm"}, true,
	[]delivery.VideoEntry{{Codec: "h264", Profiles: []string{"High", "Main", "Constrained Baseline"}, MaxBitDepth: 8}, {Codec: "vp9", MaxBitDepth: 8}},
	[]delivery.AudioEntry{{Codec: "aac", MaxChannels: 6}, {Codec: "opus", MaxChannels: 2}, {Codec: "mp3", MaxChannels: 2}},
	VTTFile, ASSFile)

// allDolbyVision lists every Dolby Vision profile.
var allDolbyVision = []delivery.DolbyVisionEntry{{Profile: 5}, {Profile: 7}, {Profile: 8}, {Profile: 10}}

// Safari is AVPlayer: HLS, HEVC Main 10 with HDR and Dolby Vision, AC-3 and
// E-AC-3 but not DTS, and only WebVTT files.
var Safari = Alike([]string{"mp4"}, true,
	[]delivery.VideoEntry{{Codec: "h264", MaxBitDepth: 8}, {Codec: "hevc", MaxBitDepth: 10, HDR: []media.DynamicRange{media.HDR10, media.HLG},
		DolbyVision: allDolbyVision, DoviFallback: true}},
	[]delivery.AudioEntry{{Codec: "aac", MaxChannels: 6}, {Codec: "ac3", MaxChannels: 6}, {Codec: "eac3", MaxChannels: 6}},
	VTTFile)

// NoExternal takes away the subtitle files a client draws, leaving what it
// shows in a stream.
func NoExternal(c delivery.Capabilities) delivery.Capabilities {
	c.Subtitles = slices.DeleteFunc(slices.Clone(c.Subtitles), func(e delivery.SubtitleEntry) bool { return slices.Contains(e.Delivery, delivery.External) })
	return c
}
