package delivery

import (
	"cmp"
	"slices"

	"github.com/mmcdole/kivo/internal/media"
)

func (in Input) canCopyVideo(judged verdict) bool {
	return judged.ok && (in.Target == TargetFile || in.Source.Remuxable) && slices.Contains(hlsVideo, in.Source.Video.Codec)
}

func (in Input) decideVideo(judged, direct verdict, burnIn bool, audioBitrate int) TrackDecision {
	v := in.Source.Video
	t := TrackDecision{Type: media.Video, Track: v.ID, Index: v.Index, Selected: true, Delivery: Stream}
	switch {
	case judged.ok && !in.Source.Remuxable && in.Target == TargetStream: // a conversion copies the whole file, so it needs no segments
		t.Reason = ReasonKeyframeIndexMissing
	case in.canCopyVideo(judged):
		t.Reason, t.Unmet = direct.why, direct.unmet
		t.Video = &media.VideoRendition{Codec: media.Copy}
		if v.DolbyVisionProfile == 7 {
			t.Video.HDR = media.StripDolbyVision // falls back to HDR10, because profile 7 can't be rewritten to 8.1
		}
		t.Codec, t.HDR = v.Codec, in.deliveredHDR(v.Track, in.targetMode().decoderMode(), t.Video)
		return t
	case judged.ok:
		t.Reason, t.Unmet = ReasonStreamCodecUnsupported, &Unmet{Field: "codec", Actual: string(v.Codec)}
	default:
		t.Reason, t.Unmet = judged.why, judged.unmet
	}
	t.Video = in.videoTarget(burnIn, audioBitrate)
	if t.Video != nil {
		t.Codec = t.Video.Codec
	}
	return t
}

// deliveredHDR is how a video's HDR reaches the client: Dolby Vision when
// the client shows its profile, else its base layer's range. Profile 7
// copied into a stream loses its Dolby Vision, and an encoded video is SDR.
func (in Input) deliveredHDR(v media.Track, d Mode, r *media.VideoRendition) string {
	switch {
	case r != nil && r.Codec != media.Copy:
		return ""
	case v.DolbyVisionProfile > 0 && (r == nil || r.HDR != media.StripDolbyVision) && slices.ContainsFunc(in.Caps.Video, func(e VideoEntry) bool {
		return isFor(e, v.Codec, d) && slices.ContainsFunc(e.DolbyVision, func(dv DolbyVisionEntry) bool { return dv.shows(v) })
	}):
		return "dolbyVision"
	}
	base := v.Range
	if v.DolbyVisionProfile > 0 {
		base, _ = dolbyVisionBase(v)
	}
	if base == media.HDR10 || base == media.HLG {
		return string(base)
	}
	return ""
}

// maxTranscodeHeight bounds every video transcode. 4K encodes cost more
// than they're worth on household hardware, and a client that plays 4K
// usually plays the file directly.
const maxTranscodeHeight = 1080

// videoTarget prefers HEVC when the server can encode it, then H.264.
// Each decoder entry stands alone. Prefer the largest picture that fits
// one entry, then the highest bitrate and frame rate for that picture.
func (in Input) videoTarget(burnIn bool, audioBitrate int) *media.VideoRendition {
	if slices.ContainsFunc(in.Encoders, func(e Encoder) bool { return e.Supports(media.HEVC, in.Source.Video.HDR(), burnIn) }) {
		if r := in.bestRendition(media.HEVC, audioBitrate); r != nil {
			return r
		}
	}
	return in.bestRendition(media.H264, audioBitrate)
}

func (in Input) bestRendition(codec media.Codec, audioBitrate int) *media.VideoRendition {
	var best *media.VideoRendition
	for _, e := range in.Caps.Video {
		if !isFor(e, codec, in.targetMode().decoderMode()) {
			continue
		}
		r := in.rendition(e, codec, audioBitrate)
		if r != nil && (best == nil || betterVideo(r, best)) {
			best = r
		}
	}
	return best
}

func betterVideo(a, b *media.VideoRendition) bool {
	if a.Height != b.Height {
		return a.Height > b.Height
	}
	if a.Bitrate != b.Bitrate {
		return a.Bitrate > b.Bitrate
	}
	// Zero keeps the source frame rate, even when it wasn't probed.
	return b.FrameRate != 0 && (a.FrameRate == 0 || a.FrameRate > b.FrameRate)
}

// rendition builds one output and checks it against the same decoder entry.
func (in Input) rendition(e VideoEntry, codec media.Codec, audioBitrate int) *media.VideoRendition {
	v := in.Source.Video
	out := in.encodedPicture(e, codec)
	if out.Width == 0 || out.Height == 0 {
		return nil
	}
	bitrate := out.Bitrate
	// A stream cap includes audio. A download quality caps video alone.
	if cap := in.Limit.MaxBitrate; cap > 0 {
		bitrate = min(bitrate, max(cap-audioBitrate, minVideoBitrate))
	}
	bitrate = lowestLimit(bitrate, e.MaxBitrate, in.Quality.Bitrate)
	vc := videoCase{track: out, delivery: in.targetMode().decoderMode(), containers: in.targetContainers(), bitrate: bitrate}
	if !judgeVideo([]VideoEntry{e}, vc).ok {
		return nil
	}

	r := &media.VideoRendition{Codec: codec, Profile: out.Profile, BitDepth: out.BitDepth,
		Width: out.Width, Height: out.Height, Bitrate: bitrate, Fidelity: in.Quality.Fidelity}
	if out.FrameRate != v.FrameRate {
		r.FrameRate = out.FrameRate
	}
	if v.HDR() {
		r.HDR = media.ToneMap
	}
	return r
}

// encodedPicture describes the video the decoder will receive. Try the
// source rate first, then 30 fps, then 720p if the level still requires it.
func (in Input) encodedPicture(e VideoEntry, codec media.Codec) media.Track {
	out := media.Track{Codec: codec, Profile: "main", BitDepth: 8, Tag: "hvc1"}
	if codec == media.H264 {
		out.Tag = "avc1"
		if len(e.Profiles) == 0 || containsFold(e.Profiles, "high") {
			out.Profile = "high"
		}
	}
	height := lowestLimit(maxTranscodeHeight, heightFor(in.Limit.MaxBitrate), in.Quality.Height, e.MaxHeight)
	in.fitPicture(&out, e.MaxWidth, height)
	out.FrameRate = lowestLimit(in.Source.Video.FrameRate, e.MaxFramerate)
	if e.MaxLevel == 0 {
		return out
	}

	// A level needs a bounded frame rate even for an unprobed source.
	out.FrameRate = cmp.Or(out.FrameRate, 60)
	out.Level = media.EncodedLevel(codec, out.Width, out.Height, out.FrameRate)
	if out.SpecLevel() > e.MaxLevel && out.FrameRate > 30 {
		out.FrameRate = 30
		out.Level = media.EncodedLevel(codec, out.Width, out.Height, out.FrameRate)
	}
	if out.SpecLevel() > e.MaxLevel {
		in.fitPicture(&out, lowestLimit(e.MaxWidth, 1280), min(height, 720))
		out.Level = media.EncodedLevel(codec, out.Width, out.Height, out.FrameRate)
	}
	return out
}

// lowestLimit ignores unspecified limits. Zero means no limit.
func lowestLimit[T int | float64](limits ...T) T {
	var lowest T
	for _, limit := range limits {
		if limit > 0 && (lowest == 0 || limit < lowest) {
			lowest = limit
		}
	}
	return lowest
}

// fitPicture preserves the source aspect ratio and rounds down to even pixels.
func (in Input) fitPicture(out *media.Track, maxW, maxH int) {
	v := in.Source.Video
	w, h := v.Width, v.Height
	if w == 0 || h == 0 {
		w, h = 1920, 1080
	}
	if h > maxH {
		w, h = w*maxH/h, maxH
	}
	if maxW > 0 && w > maxW {
		w, h = maxW, h*maxW/w
	}
	// Pick the bitrate before encoder alignment can move us down a tier.
	out.Bitrate = bitrateFor(h, in.Source.Bitrate)
	out.Width, out.Height = w&^1, h&^1
}

// minVideoBitrate is the least a video transcode gets, however little of a
// cap the audio leaves.
const minVideoBitrate = 64_000

// judgeVideo judges the selected video delivered as d in containers.
func (in Input) judgeVideo(d Mode, containers []string) verdict {
	v := in.Source.Video
	rate := v.Bitrate
	if rate == 0 {
		rate = in.Source.Bitrate
	}
	return judgeVideo(in.Caps.Video, videoCase{track: v.Track, delivery: d, containers: containers, bitrate: rate})
}

// Encoder is a codec a device encodes, and whether that device also
// tone-maps HDR and draws subtitles.
type Encoder struct {
	Codec   media.Codec
	ToneMap bool
	BurnIn  bool
}

// Supports reports whether the encoder makes codec with the tone mapping and
// subtitle drawing a job needs.
func (e Encoder) Supports(codec media.Codec, toneMap, burnIn bool) bool {
	return e.Codec == codec && (e.ToneMap || !toneMap) && (e.BurnIn || !burnIn)
}
