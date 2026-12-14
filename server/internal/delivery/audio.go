package delivery

import (
	"slices"

	"github.com/mmcdole/kivo/internal/media"
)

func (in Input) decideAudio(judged, direct verdict, encoded *media.AudioRendition) TrackDecision {
	a := in.Source.Audio
	t := TrackDecision{Type: media.Audio, Track: a.ID, Index: a.Index, Selected: true, Delivery: Stream}
	if judged.ok && slices.Contains(hlsAudio, a.Codec) {
		t.Reason, t.Unmet, t.Codec = direct.why, direct.unmet, a.Codec
		t.Audio = &media.AudioRendition{Codec: media.Copy}
		return t
	}
	t.Reason, t.Unmet = judged.why, judged.unmet
	if judged.ok {
		t.Reason, t.Unmet = ReasonStreamCodecUnsupported, &Unmet{Field: "codec", Actual: string(a.Codec)} // the codec is playable, but not inside HLS
	}
	t.Audio = encoded
	if encoded != nil {
		t.Codec = encoded.Codec
	}
	return t
}

// Prefer the most channels, then AAC, E-AC-3 and AC-3 in that order.
// Each candidate must fit one complete decoder entry.
func (in Input) audioTarget(a media.Track) *media.AudioRendition {
	formats := []media.Track{
		{Codec: media.AAC, Profile: "LC", SampleRate: 48000, FrameSamples: 1024},
		{Codec: media.EAC3, SampleRate: 48000, FrameSamples: 1536},
		{Codec: media.AC3, SampleRate: 48000, FrameSamples: 1536},
	}
	channels := min(SourceChannels(a), 6)
	if in.stereo() {
		formats = formats[:1]
		channels = min(channels, 2)
	}
	var best *media.AudioRendition
	for _, out := range formats {
		for _, e := range in.Caps.Audio {
			out.Channels = min(channels, e.MaxChannels)
			if out.Channels <= 0 || best != nil && out.Channels <= best.Channels {
				continue
			}
			if judgeAudio([]AudioEntry{e}, out, in.targetMode().decoderMode(), in.targetContainers()).ok {
				best = &media.AudioRendition{Codec: out.Codec, Channels: out.Channels, SampleRate: out.SampleRate, Bitrate: audioBitrateOf(out.Codec, out.Channels)}
			}
		}
	}
	return best
}

// otherAudio says how an audio track other than the selected one shows. A
// client that selects tracks inside a file plays it there, during a play
// of the file, when it would play the track from the file. Anything else
// needs a new play.
func (in Input) otherAudio(play Mode, a SourceTrack) TrackDecision {
	t := TrackDecision{Type: media.Audio, Track: a.ID, Index: a.Index}
	if play != File || in.Target != TargetStream {
		return t
	}
	if !in.Caps.File.TrackSelection {
		t.Reason = ReasonTrackSelectionUnsupported
		return t
	}
	v := judgeAudio(in.Caps.Audio, a.Track, File, containerNames(in.Source))
	if in.DialogueBoost {
		v.refuse(ReasonDialogueBoost)
	}
	if !v.ok {
		t.Reason, t.Unmet = v.why, v.unmet
		return t
	}
	t.Delivery, t.Codec = File, a.Codec
	return t
}

// stereo reports whether the audio a download sends is stereo AAC.
func (in Input) stereo() bool {
	return in.Target == TargetFile && in.Quality.Stereo && in.Source.Video != nil
}

// stereoAAC reports whether a track is already the audio a stereo download
// sends: AAC, in no more than two channels, at no more than stereoBitrate.
func stereoAAC(a media.Track) bool {
	return a.Codec == media.AAC && SourceChannels(a) <= 2 && a.Bitrate <= stereoBitrate
}

// A copied track without a probed bitrate needs an estimate.
func sourceAudioBitrate(a *SourceTrack) int {
	if a == nil {
		return 0
	}
	if a.Bitrate > 0 {
		return a.Bitrate
	}
	return audioBitrateOf(a.Codec, min(SourceChannels(a.Track), 6))
}

// SourceChannels is a track's channels, taken as stereo when unknown.
func SourceChannels(a media.Track) int {
	if a.Channels == 0 {
		return 2
	}
	return a.Channels
}

// audioBitrateOf is the bitrate of an audio transcode: 64 kbps a channel
// for AAC, and Jellyfin's 384 kbps for stereo and 640 kbps for surround in
// Dolby Digital and Dolby Digital Plus.
func audioBitrateOf(codec media.Codec, channels int) int {
	switch {
	case codec == media.AAC:
		return 64_000 * channels
	case channels > 2:
		return 640_000
	}
	return 384_000
}
