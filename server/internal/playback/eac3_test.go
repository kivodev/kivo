package playback

import (
	"slices"
	"testing"

	"github.com/mmcdole/kivo/internal/media"
)

// shortFrameTV is androidTV passing E-AC-3 through with a player that
// miscounts short frames packed into MP4 samples: it plays them from a
// Matroska or MPEG-TS file, and otherwise only full-length frames.
var shortFrameTV = shortFrames(androidTV)

// stereoShortFrameTV outputs only stereo PCM, so it gets surround as E-AC-3.
var stereoShortFrameTV = shortFrames(withAudio(withoutAudio(androidTV, media.AAC), media.AAC, 2))

func shortFrames(c Capabilities) Capabilities {
	c = withoutAudio(c, media.EAC3)
	c.Audio = append(c.Audio,
		AudioEntry{Codec: media.EAC3, Delivery: []Delivery{DeliverFile}, Containers: []string{"mkv", "ts", "m2ts"}, MaxChannels: 8},
		AudioEntry{Codec: media.EAC3, Delivery: []Delivery{DeliverFile, DeliverStream}, MaxChannels: 8, MinFrameSamples: 1536})
	return c
}

func withoutAudio(c Capabilities, codec media.Codec) Capabilities {
	c.Audio = slices.DeleteFunc(slices.Clone(c.Audio), func(e AudioEntry) bool { return e.Codec == codec })
	return c
}

// TestShortFrameEAC3 checks that E-AC-3 with short frames is copied only
// where the client plays it, and is encoded elsewhere, as E-AC-3 only at a
// bitrate ffmpeg writes full-length frames at.
func TestShortFrameEAC3(t *testing.T) {
	mkv, mp4 := "matroska,webm", "mov,mp4,m4a,3gp,3g2,mj2"
	eac3 := func(samples int) *SourceTrack {
		a := audio("eac3", 6)
		a.FrameSamples = samples
		return a
	}
	slow := Limit{MaxBitrate: 4_000_000, Reason: ReasonRemoteQualityLimit}
	for _, c := range []struct {
		name     string
		in       Input
		delivery Delivery
		reason   Reason      // the audio's, when it's encoded
		codec    media.Codec // what it's encoded as, when that matters
	}{
		{"short frames from mkv", Input{Caps: shortFrameTV, Source: Source{Container: mkv, Video: h264(), Audio: eac3(768)}}, DeliverFile, "", ""},
		{"short frames in a transcode", Input{Caps: shortFrameTV, Limit: slow, Source: Source{Container: mkv, Bitrate: 20_000_000, Video: h264(), Audio: eac3(768)}},
			DeliverStream, ReasonAudioFrameSizeUnsupported, ""},
		{"short frames in a remux", Input{Caps: shortFrameTV, Source: Source{Container: "avi", Video: h264(), Audio: eac3(512)}},
			DeliverStream, ReasonAudioFrameSizeUnsupported, ""},
		{"short frames from mp4", Input{Caps: shortFrameTV, Source: Source{Container: mp4, Video: h264(), Audio: eac3(768)}},
			DeliverStream, ReasonAudioFrameSizeUnsupported, ""},
		{"short frames to stereo PCM", Input{Caps: stereoShortFrameTV, Source: Source{Container: mp4, Video: h264(), Audio: eac3(768)}},
			DeliverStream, ReasonAudioFrameSizeUnsupported, media.EAC3},
		{"unknown frames from mp4", Input{Caps: shortFrameTV, Source: Source{Container: mp4, Video: h264(), Audio: eac3(0)}}, DeliverFile, "", ""},
		{"unknown frames in a remux", Input{Caps: shortFrameTV, Source: Source{Container: "avi", Video: h264(), Audio: eac3(0)}}, DeliverStream, "", ""},
		{"full frames in a remux", Input{Caps: shortFrameTV, Source: Source{Container: "avi", Video: h264(), Audio: eac3(1536)}}, DeliverStream, "", ""},
		{"no floor", Input{Caps: androidTV, Source: Source{Container: mp4, Video: h264(), Audio: eac3(768)}}, DeliverFile, "", ""},
		{"no floor in a remux", Input{Caps: safari, Source: Source{Container: "avi", Video: h264(), Audio: eac3(768)}}, DeliverStream, "", ""},
	} {
		c.in.Source.DefaultAudio, c.in.Source.Remuxable = true, true
		d := decided(c.in)
		a, _ := d.Selected(media.Audio)
		switch {
		case d.Delivery != c.delivery:
			t.Errorf("%s: delivered as %s, want %s", c.name, d.Delivery, c.delivery)
		case c.reason == "" && a.Transcoded():
			t.Errorf("%s: audio encoded for %s, want it unchanged", c.name, a.Reason)
		case c.reason != "" && (!a.Transcoded() || a.Reason != c.reason):
			t.Errorf("%s: audio %+v for %s, want it encoded for %s", c.name, a.Audio, a.Reason, c.reason)
		case c.codec != "" && a.Audio.Codec != c.codec:
			t.Errorf("%s: audio encoded as %+v, want %s", c.name, a.Audio, c.codec)
		case c.reason != "" && a.Audio.Codec == media.EAC3 && a.Audio.Bitrate > 1_024_000:
			// ffmpeg writes full-length E-AC-3 frames at 1024 kb/s or less.
			t.Errorf("%s: audio encoded as %+v, want no more than 1024 kb/s", c.name, a.Audio)
		}
	}
}
