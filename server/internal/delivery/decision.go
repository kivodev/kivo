package delivery

import (
	"slices"

	"github.com/mmcdole/kivo/internal/id"
	"github.com/mmcdole/kivo/internal/media"
)

// Decide picks a delivery for each track, choosing the first rung that
// works: direct play, then direct stream (a remux, or copied video with
// transcoded audio), then transcode. A source with no video, such as a
// book, can only be played directly. For a download, direct stream and
// transcode produce a conversion to MP4 rather than HLS. It then says how
// each other choice would show during the play. For a play that can boost
// its dialogue, the decision says whether it does. Decide is a pure
// function, with no I/O and no clock.
func Decide(in Input) Decision {
	if in.Target == TargetFile {
		in.Caps = downloadCaps(in.Caps, in.stereo())
	}
	src := in.Source
	if src.Video == nil && src.Audio == nil {
		return Decision{Refusal: RefuseNoTracks}
	}

	names := containerNames(src)
	file, target := in.judgeTracks(names)
	direct := in.directPlayable(file, names)
	// Boost is optional. Never give up direct video just to enhance audio.
	var encoded *media.AudioRendition
	if src.Audio != nil && src.Video != nil && in.hasTarget() {
		encoded = in.audioTarget(src.Audio.Track)
	}
	canBoost := in.Target == TargetStream && encoded != nil && (!direct.ok || in.canCopyVideo(target.video))
	in.DialogueBoost = in.DialogueBoost && canBoost
	if in.DialogueBoost {
		encoded.DialogueBoost = true
		direct.refuse(ReasonDialogueBoost)
		target.audio.refuse(ReasonDialogueBoost)
	}
	var d Decision
	if direct.ok {
		d = in.directPlay(file.subtitle)
	} else {
		d = in.decideTarget(target, direct, encoded)
	}
	if canBoost && d.Playable {
		d.DialogueBoost = &DialogueBoost{Enabled: in.DialogueBoost}
	}
	return d
}

func (in Input) directPlay(sub TrackDecision) Decision {
	src := in.Source
	d := Decision{Delivery: File, Playable: true}
	if src.Video != nil {
		d.Tracks = append(d.Tracks, TrackDecision{Type: media.Video, Track: src.Video.ID, Index: src.Video.Index, Selected: true,
			Delivery: File, Codec: src.Video.Codec, HDR: in.deliveredHDR(src.Video.Track, File, nil)})
	}
	if src.Audio != nil {
		d.Tracks = append(d.Tracks, TrackDecision{Type: media.Audio, Track: src.Audio.ID, Index: src.Audio.Index, Selected: true,
			Delivery: File, Codec: src.Audio.Codec})
	}
	return in.withOthers(d, sub)
}

// decideTarget plans an HLS stream or an MP4 conversion.
func (in Input) decideTarget(target trackChecks, direct verdict, encoded *media.AudioRendition) Decision {
	src := in.Source
	// The transcoder only makes video streams and files, so audio alone
	// (a book) plays directly or not at all. A stream is HLS, and a
	// download's conversion is MP4.
	if src.Video == nil || !in.hasTarget() {
		return Decision{Refusal: RefuseFileUnplayable, Unmet: direct.unmet}
	}
	// The encoder can draw embedded images or text files, but not
	// a separate image file. Refuse before queuing a conversion.
	if target.subtitle.Delivery == Burn && src.Subtitle.OwnFile {
		format, _ := src.Subtitle.Codec.SubtitleFormat()
		if !format.Text() {
			return Decision{Refusal: RefuseSubtitleUnplayable}
		}
	}
	d := Decision{Delivery: Stream, Playable: true}
	if in.Target == TargetFile {
		d.Delivery = Conversion
	}
	var audio TrackDecision
	if src.Audio != nil {
		audio = in.decideAudio(target.audio, direct, encoded)
		if audio.Audio == nil {
			return Decision{Refusal: RefuseFileUnplayable, Unmet: target.audio.unmet}
		}
		d.AudioBitrate = audio.Audio.Bitrate
		if !audio.Transcoded() {
			d.AudioBitrate = sourceAudioBitrate(src.Audio)
		}
	}
	video := in.decideVideo(target.video, direct, target.subtitle.Delivery == Burn, d.AudioBitrate)
	if video.Video == nil {
		return Decision{Refusal: RefuseFileUnplayable, Unmet: direct.unmet}
	}
	d.Tracks = append(d.Tracks, video)
	if src.Audio != nil {
		d.Tracks = append(d.Tracks, audio)
	}
	return in.withOthers(d, target.subtitle)
}

// Input is everything Decide looks at.
type Input struct {
	Caps     Capabilities
	Settings Settings
	Limit    Limit
	Source   Source
	// Encoders are what a video transcode may be encoded on. H.264 is
	// always available, on the CPU if nothing else.
	Encoders []Encoder
	// Fallback means the play replaces one whose playback failed. Nothing
	// is played directly or copied. The video and audio are encoded, and a
	// selected subtitle is burned in rather than drawn by the client.
	Fallback bool
	Target   Target
	Quality  DownloadQuality // the quality of a download
	// DialogueBoost means the client asks for dialogue that's easier to
	// follow. The audio is encoded (media.AudioRendition's DialogueBoost)
	// without forcing video encoding. Downloads and audio-only plays ignore it.
	DialogueBoost bool
}

// Decision is the whole play's plan.
type Decision struct {
	AudioBitrate int  // encoded rate or estimated copied rate, in bits per second
	Delivery     Mode // file, stream, or for a download conversion
	// Tracks are every choice: the version's video, audio and subtitle
	// tracks in order, then subtitles off.
	Tracks   []TrackDecision
	Playable bool
	Refusal  Refusal // why the play isn't playable, when it isn't
	Unmet    *Unmet  // for RefuseFileUnplayable, the capability the file failed
	// DialogueBoost is the play's dialogue boost. It's nil when the play
	// can't boost its dialogue.
	DialogueBoost *DialogueBoost
}

// Selected returns the selected track of a kind, if there is one. The
// subtitle choice off isn't a selected subtitle.
func (d Decision) Selected(kind media.TrackKind) (TrackDecision, bool) {
	for _, t := range d.Tracks {
		if t.Type == kind && t.Selected && !t.Track.IsZero() {
			return t, true
		}
	}
	return TrackDecision{}, false
}

// Summary is the play's method as clients show it. It's the video's, so
// copied video with transcoded audio shows as Direct Stream. Without video,
// it's the audio's.
func (d Decision) Summary() Method {
	if v, ok := d.Selected(media.Video); ok {
		return v.Method()
	}
	if a, ok := d.Selected(media.Audio); ok {
		return a.Method()
	}
	return DirectPlay
}

// BurnedIn reports whether the play burns in its subtitle.
func (d Decision) BurnedIn() bool {
	s, ok := d.Selected(media.Subtitle)
	return ok && s.Delivery == Burn
}

// Target is what the client is sent: a stream it plays as it arrives, or
// whole files it keeps to play offline.
type Target int

const (
	// TargetStream sends the original file unchanged, or HLS. It's the zero
	// value.
	TargetStream Target = iota
	// TargetFile sends whole files and never HLS. It's used for downloads.
	// The client gets the original, or a conversion to one MP4 file when
	// the original won't play or is larger than Quality's estimate. The
	// conversion copies what it can.
	TargetFile
)

// Mode is how a play or one of its tracks reaches the client.
type Mode string

const (
	File Mode = "file" // the original, or a track inside it
	// Stream is HLS, or a track inside it. A subtitle in the stream
	// is a WebVTT rendition, which the play's job reads along with the
	// video or the stream reads from a file. For a download, it's a track
	// inside the conversion's file.
	Stream     Mode = "stream"
	External   Mode = "external"   // a subtitle sent to the client as its own file
	Burn       Mode = "burn"       // a subtitle rendered into the video
	None       Mode = "none"       // the subtitle choice off
	Conversion Mode = "conversion" // a download's MP4, once it's converted
)

// Method is how a play is shown: Direct Play, Direct Stream or Transcode.
// It's derived from the video, or without video from the audio.
type Method string

const (
	DirectPlay   Method = "directPlay"
	DirectStream Method = "directStream" // copied into a new container
	Transcode    Method = "transcode"
)

// TrackDecision is how one choice of a play shows: a track of the
// version, or the subtitle choice off. A selected track has a delivery,
// and a reason whenever it isn't delivered unchanged in the file. Any
// other choice has a delivery when the client can show it without a new
// play.
type TrackDecision struct {
	Type     media.TrackKind
	Track    id.ID // the catalog track, which clients identify it by; zero for off
	Index    int   // an embedded track's stream index; -1 for a subtitle file and for off
	Selected bool
	Delivery Mode        // empty means choosing it starts a new play
	Codec    media.Codec // as delivered
	HDR      string      // a video's HDR as delivered: hdr10, hlg or dolbyVision; empty for SDR
	Reason   Reason
	Unmet    *Unmet // the capability that failed, when one did
	Video    *media.VideoRendition
	Audio    *media.AudioRendition
	// The next three fields apply to a video transcode. Accelerator is the
	// accelerator encoding it, empty for the CPU. Encoder is the encoder's
	// name. SoftwareReason says why the CPU is used when the server has an
	// accelerator. The service fills these in, because Decide doesn't
	// choose accelerators.
	Accelerator    media.Accelerator
	Encoder        string
	SoftwareReason Reason
}

// Transcoded reports whether a video or audio track is encoded rather
// than copied or played as it is.
func (t TrackDecision) Transcoded() bool {
	return t.Video != nil && t.Video.Codec != media.Copy || t.Audio != nil && t.Audio.Codec != media.Copy
}

// Method is the track's rung of the ladder: encoded, copied into a new
// container (a stream, or a download's conversion), or the file as it is.
func (t TrackDecision) Method() Method {
	switch {
	case t.Transcoded():
		return Transcode
	case t.Video != nil || t.Audio != nil:
		return DirectStream
	}
	return DirectPlay
}

// DialogueBoost describes a play's dialogue boost.
type DialogueBoost struct {
	Enabled bool
}

type trackChecks struct {
	video, audio verdict
	subtitle     TrackDecision
}

// judgeTracks evaluates video, audio, and subtitle tracks twice: once as the
// original file plays them, and once as the play's target (its stream, or a
// download's conversion) carries them.
func (in Input) judgeTracks(names []string) (file, target trackChecks) {
	src := in.Source
	file.subtitle, target.subtitle = in.decideSubtitle()
	file.video, target.video = holds, holds
	if src.Video != nil {
		file.video = in.judgeVideo(File, names)
		target.video = in.judgeVideo(in.targetDelivery(), in.targetContainers())
		if in.Limit.MaxBitrate > 0 && src.Bitrate > in.Limit.MaxBitrate {
			file.video.refuse(in.Limit.Reason)
			target.video.refuse(in.Limit.Reason)
		}
		// Don't waste space. The original is sent unchanged only when it's
		// no larger than the quality's conversion would be.
		if q := in.Quality; in.Target == TargetFile && q.Bitrate > 0 && src.Bitrate > q.Bitrate+sourceAudioBitrate(src.Audio) {
			file.video.refuse(ReasonDownloadQuality)
			target.video.refuse(ReasonDownloadQuality)
		}
	}
	file.audio, target.audio = holds, holds
	if src.Audio != nil {
		file.audio = judgeAudio(in.Caps.Audio, src.Audio.Track, File, names)
		target.audio = judgeAudio(in.Caps.Audio, src.Audio.Track, in.targetDelivery(), in.targetContainers())
		if in.stereo() && !stereoAAC(src.Audio.Track) {
			file.audio.refuse(ReasonDownloadQuality)
			target.audio.refuse(ReasonDownloadQuality)
		}
	}
	if file.subtitle.Delivery == Burn {
		file.video = verdict{why: file.subtitle.Reason, unmet: file.subtitle.Unmet}
	}
	if target.subtitle.Delivery == Burn {
		target.video = verdict{why: target.subtitle.Reason}
	}
	if in.Fallback {
		// A track that would have played unchanged, from the file or
		// copied, gets the fallback's reason. A track that wouldn't have
		// keeps its own reason.
		fallback := verdict{why: ReasonFallback}
		if file.video.ok || target.video.ok {
			file.video, target.video = fallback, fallback
		}
		if file.audio.ok || target.audio.ok {
			file.audio, target.audio = fallback, fallback
		}
	}
	return file, target
}

// targetDelivery is how a play that isn't the original file carries its
// tracks: a stream, or a download's conversion, which is an MP4 file.
func (in Input) targetDelivery() Mode {
	if in.Target == TargetFile {
		return File
	}
	return Stream
}

// targetContainers are the containers of a play that isn't the original
// file: none for a stream, and MP4 for a download's conversion.
func (in Input) targetContainers() []string {
	if in.Target == TargetFile {
		return []string{"mp4"}
	}
	return nil
}

// hasTarget reports whether the client plays what a play that isn't the
// original file makes: a stream, or a download's MP4.
func (in Input) hasTarget() bool {
	if in.Target == TargetFile {
		return in.Caps.File != nil && slices.Contains(in.Caps.File.Containers, "mp4")
	}
	return in.Caps.streams()
}

// directPlayable decides whether the original file can be played
// unchanged and gives the first reason a stream or conversion is needed.
func (in Input) directPlayable(file trackChecks, names []string) verdict {
	switch {
	case in.Fallback:
		return verdict{why: ReasonFallback}
	case in.Settings.DisableDirectPlay:
		return verdict{why: ReasonDirectPlayDisabled}
	case !file.video.ok:
		return file.video
	case !file.audio.ok:
		return file.audio
	}
	if in.Caps.File == nil || !overlaps(in.Caps.File.Containers, names) {
		var declared []string
		if in.Caps.File != nil {
			declared = in.Caps.File.Containers
		}
		return failed(ReasonContainerUnsupported, "containers", list(declared), list(names))
	}
	switch {
	case in.Source.Audio != nil && !in.Source.DefaultAudio && !in.Caps.File.TrackSelection:
		return failed(ReasonTrackSelectionUnsupported, "trackSelection", "false", "true")
	case file.subtitle.Delivery == Burn, file.subtitle.Delivery == Stream:
		return verdict{why: file.subtitle.Reason, unmet: file.subtitle.Unmet} // an unprepared subtitle goes in the stream, so a remux carries it
	}
	return holds
}

// withOthers completes a decision with every choice of the version. The
// selected tracks are as decided, and sub is the selected subtitle as the
// play shows it. Any other choice shows without a new play when the play
// already carries it, or the client reads it from the file or as a ready
// file of its own. While a subtitle is burned in, every other subtitle choice,
// off included, needs a new play, and so does every other subtitle track
// while the burn subtitles setting or a fallback would burn it in.
func (in Input) withOthers(d Decision, sub TrackDecision) Decision {
	selected := d.Tracks
	d.Tracks = nil
	for _, t := range in.Source.Tracks {
		if i := slices.IndexFunc(selected, func(s TrackDecision) bool { return s.Track == t.ID }); i >= 0 {
			d.Tracks = append(d.Tracks, selected[i])
			continue
		}
		other := TrackDecision{Type: t.Kind, Track: t.ID, Index: t.Index}
		if t.Kind == media.Audio {
			other = in.otherAudio(d.Delivery, t)
		}
		d.Tracks = append(d.Tracks, other)
	}
	burned := sub.Delivery == Burn
	for _, s := range in.Source.Subtitles {
		if sub.Selected && s.Track == sub.Track {
			d.Tracks = append(d.Tracks, sub)
			continue
		}
		t := TrackDecision{Type: media.Subtitle, Track: s.Track, Index: s.Index}
		switch {
		case in.Settings.BurnSubtitles:
			t.Reason = ReasonBurnSubtitlesEnabled // a new play burns it in
		case in.Fallback:
			t.Reason = ReasonFallback
		case !burned:
			t = in.subtitle(d.Delivery, s, false)
		}
		d.Tracks = append(d.Tracks, t)
	}
	off := TrackDecision{Type: media.Subtitle, Index: -1, Selected: in.Source.Subtitle == nil}
	if !burned {
		off.Delivery = None
	}
	d.Tracks = append(d.Tracks, off)
	return d
}

// The codecs that HLS with fragmented MP4, and a download's MP4, can
// carry. DTS and TrueHD can't go into Apple HLS, and PGS and ASS can't go
// inside HLS at all, so those are delivered external or transcoded.
var (
	hlsVideo = []media.Codec{media.H264, media.HEVC, "av1", "vp9"}
	hlsAudio = []media.Codec{media.AAC, "ac3", "eac3", "mp3", "opus", "flac"}
)
