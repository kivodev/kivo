package delivery

import (
	"cmp"
	"math"
	"slices"

	"github.com/mmcdole/kivo/internal/media"
)

func (in Input) decideVideo(judged, direct verdict, burnIn bool) TrackDecision {
	v := in.Source.Video
	t := TrackDecision{Type: media.Video, Track: v.ID, Index: v.Index, Selected: true, Delivery: Stream}
	switch {
	case judged.ok && !in.Source.Remuxable && in.Target == TargetStream: // a conversion copies the whole file, so it needs no segments
		t.Reason = ReasonKeyframeIndexMissing
	case judged.ok && slices.Contains(hlsVideo, v.Codec):
		t.Reason, t.Unmet = direct.why, direct.unmet
		t.Video = &media.VideoRendition{Codec: media.Copy}
		if v.DolbyVisionProfile == 7 {
			t.Video.HDR = media.StripDolbyVision // falls back to HDR10, because profile 7 can't be rewritten to 8.1
		}
		t.Codec, t.HDR = v.Codec, in.deliveredHDR(v.Track, in.targetDelivery(), t.Video)
		return t
	case judged.ok:
		t.Reason, t.Unmet = ReasonStreamCodecUnsupported, &Unmet{Field: "codec", Actual: string(v.Codec)}
	default:
		t.Reason, t.Unmet = judged.why, judged.unmet
	}
	t.Video = in.videoTarget(v.Track, burnIn)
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
func (in Input) videoTarget(v media.Track, burnIn bool) *media.VideoRendition {
	if slices.ContainsFunc(in.Encoders, func(e Encoder) bool { return e.Supports(media.HEVC, v.HDR(), burnIn) }) {
		if r := in.bestRendition(v, media.HEVC); r != nil {
			return r
		}
	}
	return in.bestRendition(v, media.H264)
}

func (in Input) bestRendition(v media.Track, codec media.Codec) *media.VideoRendition {
	// Prefer an uncapped rendition if the source frame rate is unknown.
	sourceRate := cmp.Or(v.FrameRate, math.Inf(1))
	var best *media.VideoRendition
	for _, e := range in.Caps.Video {
		if !isFor(e, codec, in.targetDelivery()) {
			continue
		}
		r := in.compatibleRendition(v, e, codec)
		if r == nil {
			continue
		}
		if best == nil || cmp.Or(
			cmp.Compare(r.Height, best.Height),
			cmp.Compare(r.Bitrate, best.Bitrate),
			cmp.Compare(cmp.Or(r.FrameRate, sourceRate), cmp.Or(best.FrameRate, sourceRate)),
		) > 0 {
			best = r
		}
	}
	return best
}

// compatibleRendition tries the entry's picture limits first. A codec
// level can require a lower frame rate or a smaller picture as well.
func (in Input) compatibleRendition(v media.Track, e VideoEntry, codec media.Codec) *media.VideoRendition {
	profile := "main"
	if codec == media.H264 && (len(e.Profiles) == 0 || containsFold(e.Profiles, "high")) {
		profile = "high"
	}
	// With no source rate, a level estimate needs an enforced upper bound.
	if e.MaxLevel > 0 && v.FrameRate == 0 && e.MaxFramerate == 0 {
		e.MaxFramerate = 60
	}
	r := in.rendition(v, e, codec, profile)
	out := encodedTrack(v, r)
	if e.MaxLevel > 0 && out.SpecLevel() > e.MaxLevel {
		e.MaxFramerate = min(cmp.Or(e.MaxFramerate, 30), 30)
		r = in.rendition(v, e, codec, profile)
		out = encodedTrack(v, r)
		if out.SpecLevel() > e.MaxLevel {
			e.MaxWidth = min(cmp.Or(e.MaxWidth, 1280), 1280)
			e.MaxHeight = min(cmp.Or(e.MaxHeight, 720), 720)
			r = in.rendition(v, e, codec, profile)
			out = encodedTrack(v, r)
		}
	}
	vc := videoCase{track: out, delivery: in.targetDelivery(), containers: in.targetContainers(), bitrate: r.Bitrate}
	if r.Width == 0 || r.Height == 0 || !judgeVideo([]VideoEntry{e}, vc).ok {
		return nil
	}
	return r
}

// encodedTrack describes the MP4 video the decoder will receive.
func encodedTrack(src media.Track, r *media.VideoRendition) media.Track {
	tag := "avc1"
	if r.Codec == media.HEVC {
		tag = "hvc1"
	}
	rate := cmp.Or(r.FrameRate, src.FrameRate)
	return media.Track{Codec: r.Codec, Tag: tag, Profile: r.Profile, BitDepth: r.BitDepth,
		Width: r.Width, Height: r.Height, FrameRate: rate, Level: media.EncodedLevel(r.Codec, r.Width, r.Height, rate)}
}

func (in Input) rendition(v media.Track, e VideoEntry, codec media.Codec, profile string) *media.VideoRendition {
	r := &media.VideoRendition{Codec: codec, Profile: profile, BitDepth: 8}
	if e.MaxFramerate > 0 && (v.FrameRate == 0 || v.FrameRate > e.MaxFramerate) {
		r.FrameRate = e.MaxFramerate
	}
	w, h := v.Width, v.Height
	if w == 0 || h == 0 {
		w, h = 1920, 1080 // the size is unknown, so media keeps the source's size within this bound
	}
	maxW, maxH := e.MaxWidth, e.MaxHeight
	bound := min(maxTranscodeHeight, heightFor(in.Limit.MaxBitrate))
	if maxH > 0 {
		bound = min(bound, maxH)
	}
	if qh := in.Quality.Height; qh > 0 {
		bound = min(bound, qh)
	}
	if h > bound {
		w, h = w*bound/h, bound
	}
	if maxW > 0 && w > maxW {
		w, h = maxW, h*maxW/w
	}
	r.Width, r.Height = w&^1, h&^1
	r.Bitrate = bitrateFor(h, in.Source.Bitrate)
	if mb := e.MaxBitrate; mb > 0 {
		r.Bitrate = min(r.Bitrate, mb)
	}
	// A cap is for the whole stream, so the audio's share comes out of it
	// first, as Jellyfin budgets it. A download's quality is its video's.
	if cap := in.Limit.MaxBitrate; cap > 0 {
		r.Bitrate = min(r.Bitrate, max(cap-in.AudioBitrate(), minVideoBitrate))
	}
	if qb := in.Quality.Bitrate; qb > 0 {
		r.Bitrate = min(r.Bitrate, qb)
	}
	r.Fidelity = in.Quality.Fidelity
	if v.HDR() {
		r.HDR = media.ToneMap // the 8-bit output is SDR
	}
	return r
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
