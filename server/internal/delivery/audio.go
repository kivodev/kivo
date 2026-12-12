package delivery

import (
	"slices"

	"github.com/mmcdole/kivo/internal/media"
)

func (in Input) decideAudio(judged, direct verdict) TrackDecision {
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
	t.Audio = in.audioTarget(a.Track)
	t.Codec = t.Audio.Codec
	return t
}

// audioTarget is the rendition an audio transcode makes. It's AAC, or
// Dolby Digital Plus, else Dolby Digital, when the client plays more of the
// source's channels in that, as a TV passing Dolby to a soundbar does, and
// as Plex sends it 5.1. It keeps no more than the source's channels, and
// at most 5.1. The media package mixes surround down to stereo in a way
// that keeps dialogue clear.
func (in Input) audioTarget(a media.Track) *media.AudioRendition {
	codec, ch := media.AAC, in.aacChannels(a)
	for _, dolby := range []media.Codec{media.EAC3, media.AC3} {
		if n := min(SourceChannels(a), 6, maxChannels(in.Caps.Audio, dolby, in.targetDelivery())); n > ch && !in.stereo() {
			codec, ch = dolby, n
			break
		}
	}
	return &media.AudioRendition{Codec: codec, Channels: ch, Bitrate: audioBitrateOf(codec, ch), SampleRate: 48_000,
		DialogueBoost: in.boosts()}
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

// AudioBitrate is the bitrate of the audio a stream or a conversion sends,
// which comes out of a cap and sizes a download. It's the track's own
// bitrate when the track is copied and the container records one.
// Otherwise it's the bitrate of its transcode.
func (in Input) AudioBitrate() int {
	a := in.Source.Audio
	if a == nil {
		return 0
	}
	if judgeAudio(in.Caps.Audio, a.Track, in.targetDelivery(), in.targetContainers()).ok && a.Bitrate > 0 && slices.Contains(hlsAudio, a.Codec) {
		return a.Bitrate
	}
	return in.audioTarget(a.Track).Bitrate
}

// aacChannels is how many channels a track transcoded to AAC keeps. It's
// never more than the source has, so mono and stereo stay as they are.
// It's at most 5.1, and no more than the client plays as AAC as the target
// delivers it. The client caps that number at what its audio output
// accepts.
func (in Input) aacChannels(a media.Track) int {
	n := min(SourceChannels(a), 6, maxChannels(in.Caps.Audio, media.AAC, in.targetDelivery()))
	if in.stereo() {
		return min(n, 2)
	}
	return n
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

// boostable reports whether a play can boost its dialogue. Only a stream
// of a video with audio qualifies, because the server encodes the audio
// and sends it with the video copied. A download keeps the original audio.
func (in Input) boostable() bool {
	return in.Target == TargetStream && in.Caps.streams() && in.Source.Video != nil && in.Source.Audio != nil
}

// boosts reports whether a play boosts its dialogue.
func (in Input) boosts() bool {
	return in.DialogueBoost && in.boostable()
}
