package api

import (
	"slices"
	"strconv"

	"github.com/mmcdole/kivo/internal/api/internal/gen"
	"github.com/mmcdole/kivo/internal/delivery"
	"github.com/mmcdole/kivo/internal/id"
	"github.com/mmcdole/kivo/internal/media"
	"github.com/mmcdole/kivo/internal/mediaplan"
	"github.com/mmcdole/kivo/internal/playback"
	"github.com/mmcdole/kivo/internal/query"
	"github.com/mmcdole/kivo/internal/transcode"
)

// playInfo describes a play for an admin. w is the zero WorkSummary when
// the admin may not see the work.
func playInfo(pl playback.Play, w query.WorkSummary) gen.ActivePlay {
	info := gen.ActivePlay{
		ID: pl.ID, WorkID: pl.Work, VersionID: opt(pl.Version), UserID: pl.User, Username: pl.Username, ClientName: opt(pl.Client),
		StartedAt: pl.Started.UTC(), State: gen.PlayState(pl.State), Local: pl.Local, Device: clientDevice(pl.Device),
		Delivery: gen.PlayDelivery(pl.Decision.Delivery), Tracks: playTracks(pl.Decision, nil, "", id.ID{}),
		PositionMs: ms(pl.Position), DurationMs: opt(ms(pl.Duration)), BitrateBps: opt(int64(pl.Bitrate)),
		BandwidthBps: opt(int64(pl.Bandwidth)), Title: w.Title, SourceTracks: &[]gen.Track{},
		VideoProcessing: videoProcessing(pl.Decision),
	}
	if !w.ID.IsZero() {
		info.Work = ptr(summary(w))
	}
	if pl.Address.IsValid() {
		info.Address = ptr(pl.Address.Unmap().String())
	}
	for _, t := range pl.Tracks {
		*info.SourceTracks = append(*info.SourceTracks, catalogTrack(t))
	}
	for _, t := range pl.Subtitles {
		*info.SourceTracks = append(*info.SourceTracks, subtitleFileTrack(t))
	}
	named(*info.SourceTracks)
	if j := pl.Transcode; j.State != "" || j.Diagnostics.Command != "" {
		info.Transcode = &gen.TranscodeInfo{
			State: optAs[gen.TranscodeState](j.State), Command: opt(j.Diagnostics.Command), Stderr: opt(j.Diagnostics.Stderr),
			EncodedMs: opt(ms(j.Encoded)), Speed: opt(j.Speed),
		}
		if j.State == transcode.JobFailed {
			info.Transcode.ExitCode = ptr(j.Diagnostics.ExitCode)
		}
	}
	if len(pl.Seeks) > 0 {
		info.SeekToFirstFrameMs = ptr(each(pl.Seeks, ms))
	}
	return info
}

// videoProcessing is where a play's video is transcoded: on the
// accelerator encoding it, or on the CPU. It's nil when the video isn't
// transcoded.
func videoProcessing(d delivery.Decision) *gen.ProcessedOn {
	v, ok := d.Selected(media.Video)
	switch {
	case !ok || !v.Transcoded():
		return nil
	case v.Accelerator != "":
		return ptr(gen.ProcessedOnAccelerator)
	}
	return ptr(gen.ProcessedOnCPU)
}

func playStarted(st playback.Started) gen.PlayStarted {
	out := gen.PlayStarted{
		ID: st.ID, WorkID: st.Work, VersionID: st.Version,
		StartMs: ms(st.Start), DurationMs: ms(st.Duration), Local: st.Local, BitrateBps: opt(int64(st.Bitrate)),
		Tracks: playTracks(st.Decision, st.ExternalSubtitles, playMedia, st.ID), Parts: []gen.PlayPart{},
		Previews: &gen.PreviewsDelivery{Ready: st.Previews},
	}
	if st.Cap.MaxBitrate > 0 {
		out.BitrateLimitBps = ptr(int64(st.Cap.MaxBitrate))
	}
	if st.Previews {
		out.Previews.URL = ptr(mediaURL(playMedia, st.ID, "previews", playback.PreviewManifest))
	}
	if st.Decision.Delivery == delivery.Stream {
		out.Delivery, out.URL = gen.PlayDeliveryStream, mediaURL(playMedia, st.ID, "hls", transcode.PlaylistName)
	} else {
		out.Delivery, out.URL = gen.PlayDeliveryFile, mediaURL(playMedia, st.ID, "files", "0")
	}
	for i, d := range st.Parts {
		p := gen.PlayPart{DurationMs: ms(d)}
		if out.Delivery == gen.PlayDeliveryFile {
			p.URL = ptr(mediaURL(playMedia, st.ID, "files", strconv.Itoa(i)))
		}
		out.Parts = append(out.Parts, p)
	}
	out.Chapters, out.Markers = chapters(st.Chapters), ptr(markerList(st.Markers))
	out.Quality = quality(st.Quality)
	if b := st.Decision.DialogueBoost; b != nil {
		out.DialogueBoost = &gen.DialogueBoost{Enabled: b.Enabled}
	}
	return out
}

// quality is the quality a play applies, on the wire. It is absent for
// auto.
func quality(q playback.Quality) *gen.QualityRequest {
	switch q.Mode {
	case playback.QualityOriginal:
		return &gen.QualityRequest{Mode: gen.QualityModeOriginal}
	case playback.QualityLimit:
		return &gen.QualityRequest{Mode: gen.QualityModeLimit, MaxBitrateBps: ptr(int64(q.MaxBitrate))}
	}
	return nil
}

// playTracks is every choice of a play or a download on the wire. A
// subtitle delivered external takes its URL and fonts from externals,
// which belong to the play or the download (owner). Without externals, as
// for "Now playing", it has neither.
func playTracks(d delivery.Decision, externals []mediaplan.ExternalSubtitle, owner string, of id.ID) []gen.PlayTrack {
	out := []gen.PlayTrack{}
	for _, t := range d.Tracks {
		pt := gen.PlayTrack{
			TrackID: offOr(t.Track), Type: gen.TrackType(t.Type), Delivery: optAs[gen.TrackDelivery](t.Delivery),
			Codec: optAs[string](t.Codec), Hdr: optAs[gen.HdrFormat](t.HDR), Reason: optAs[gen.TrackReason](t.Reason),
			Mismatch: capabilityMismatch(t.Unmet),
		}
		if t.Selected {
			pt.Selected = ptr(true)
		}
		if t.Delivery == delivery.File && t.Index >= 0 {
			pt.Index = ptr(t.Index)
		}
		pt.Transcode = trackTranscode(t)
		if i := slices.IndexFunc(externals, func(s mediaplan.ExternalSubtitle) bool { return s.Track == t.Track }); i >= 0 && t.Delivery == delivery.External {
			pt.URL = ptr(mediaURL(owner, of, "subtitles", externals[i].Name))
			if len(externals[i].Fonts) > 0 {
				pt.Fonts = ptr(each(externals[i].Fonts, fontURL))
			}
		}
		out = append(out, pt)
	}
	return out
}

// offOr is a track's ID on the wire, or off for the zero ID.
func offOr(track id.ID) string {
	if track.IsZero() {
		return "off"
	}
	return track.String()
}

// trackTranscode is what an encoded track becomes. It's nil for a track
// that isn't encoded.
func trackTranscode(t delivery.TrackDecision) *gen.TrackTranscode {
	switch {
	case !t.Transcoded():
		return nil
	case t.Video != nil:
		return &gen.TrackTranscode{
			Width: opt(t.Video.Width), Height: opt(t.Video.Height), BitrateBps: opt(int64(t.Video.Bitrate)), Encoder: opt(t.Encoder),
		}
	}
	return &gen.TrackTranscode{Channels: opt(t.Audio.Channels), BitrateBps: opt(int64(t.Audio.Bitrate))}
}

// capabilityMismatch is a failed capability on the wire.
func capabilityMismatch(u *delivery.Unmet) *gen.CapabilityMismatch {
	if u == nil {
		return nil
	}
	return &gen.CapabilityMismatch{Field: u.Field, Declared: opt(u.Limit), Actual: u.Actual}
}
