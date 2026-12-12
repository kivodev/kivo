package delivery

import (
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
	t.Codec = t.Video.Codec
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

// videoTarget is the rendition a video transcode makes. It's 8-bit SDR
// H.264, or HEVC when the client plays HEVC and an encoder makes it with
// the tone mapping and subtitle drawing the job needs. The picture is
// scaled down to fit the client's decoder of that codec and the bitrate,
// and is at most 1080p.
func (in Input) videoTarget(v media.Track, burnIn bool) *media.VideoRendition {
	r := &media.VideoRendition{Codec: media.H264, Profile: "high", BitDepth: 8}
	if slices.ContainsFunc(in.Encoders, func(e Encoder) bool { return e.Supports(media.HEVC, v.HDR(), burnIn) }) && in.playsHEVC() {
		r.Codec, r.Profile = media.HEVC, "main"
	}
	w, h := v.Width, v.Height
	if w == 0 || h == 0 {
		w, h = 1920, 1080 // the size is unknown, so media keeps the source's size within this bound
	}
	maxW, maxH := in.sizeLimit(r.Codec)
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
	if mb := in.bitrateLimit(r.Codec); mb > 0 {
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

// bitrateLimit is the most bitrate the client decodes of a codec as the
// target delivers it: the largest any of its entries allows. Zero means no
// limit.
func (in Input) bitrateLimit(codec media.Codec) int {
	var bs []int
	for _, e := range in.Caps.Video {
		if isFor(e, codec, in.targetDelivery()) {
			bs = append(bs, e.MaxBitrate)
		}
	}
	return largest(bs)
}

// sizeLimit is the largest picture the client decodes of a codec as the
// target delivers it: the largest any of its entries allows. Zero means no
// limit.
func (in Input) sizeLimit(codec media.Codec) (w, h int) {
	var ws, hs []int
	for _, e := range in.Caps.Video {
		if isFor(e, codec, in.targetDelivery()) {
			ws, hs = append(ws, e.MaxWidth), append(hs, e.MaxHeight)
		}
	}
	return largest(ws), largest(hs)
}

// largest is the largest of limits, or zero, meaning none, when there are
// none or one of them is zero.
func largest(limits []int) int {
	if len(limits) == 0 || slices.Contains(limits, 0) {
		return 0
	}
	return slices.Max(limits)
}

// playsHEVC reports whether the client decodes 8-bit HEVC Main as the
// target delivers it.
func (in Input) playsHEVC() bool {
	return judgeVideo(in.Caps.Video, videoCase{
		track:    media.Track{Codec: media.HEVC, Profile: "Main", BitDepth: 8},
		delivery: in.targetDelivery(), containers: in.targetContainers(),
	}).ok
}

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
