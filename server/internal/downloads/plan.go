package downloads

import (
	"cmp"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/mmcdole/kivo/internal/auth"
	"github.com/mmcdole/kivo/internal/catalog"
	"github.com/mmcdole/kivo/internal/delivery"
	"github.com/mmcdole/kivo/internal/downloads/dbq"
	"github.com/mmcdole/kivo/internal/id"
	"github.com/mmcdole/kivo/internal/media"
	"github.com/mmcdole/kivo/internal/mediaplan"
	"github.com/mmcdole/kivo/internal/transcode"
	"github.com/mmcdole/kivo/internal/users"
)

// delivered is a download as its device gets it: how it's delivered, its
// parts and its tracks. It's stored with the download as JSON, first as
// planned, then, once the download is ready, as it was made. Its fields
// are only ever added to, each under the JSON name it has, so a stored one
// always reads.
type delivered struct {
	Delivery delivery.Mode    `json:"delivery"`
	Quality  string           `json:"quality"`
	Size     int64            `json:"size"` // an estimate in bytes, shown until the download is ready
	Parts    []deliveredPart  `json:"parts"`
	Tracks   []deliveredTrack `json:"tracks"`
}

// deliveredPart is one of a download's files. A converted part has its
// path, size and hash once it's made.
type deliveredPart struct {
	File   id.ID  `json:"file"` // the version's file it's made from
	Path   string `json:"path,omitempty"`
	Size   int64  `json:"size,omitempty"`
	SHA256 string `json:"sha256,omitempty"`
}

// deliveredTrack records a track in a stored download. It points to a
// stream inside the file or to a separate file fetched with it.
type deliveredTrack struct {
	Type     media.TrackKind     `json:"type"`
	Track    id.ID               `json:"track,omitzero"`
	Index    int                 `json:"index"`
	Selected bool                `json:"selected,omitempty"`
	Delivery delivery.Mode       `json:"delivery,omitempty"`
	Codec    media.Codec         `json:"codec,omitempty"`
	HDR      string              `json:"hdr,omitempty"`
	Reason   delivery.Reason     `json:"reason,omitempty"`
	Unmet    *delivery.Unmet     `json:"unmet,omitempty"`
	Made     *deliveredRendition `json:"made,omitempty"`
	Encoder  string              `json:"encoder,omitempty"`
}

// deliveredRendition is what a conversion makes of a video or audio track:
// its codec, which is copy for a track kept as it is, and the size it's
// encoded at.
type deliveredRendition struct {
	Codec    media.Codec `json:"codec"`
	Width    int         `json:"width,omitempty"`
	Height   int         `json:"height,omitempty"`
	Channels int         `json:"channels,omitempty"`
	Bitrate  int         `json:"bitrate,omitempty"`
}

// plan chooses a download's version and decides its delivery the
// same way a play does, but for whole files.
func (s *Service) plan(ctx context.Context, req mediaplan.Request, quality string) (*mediaplan.Plan, error) {
	q, ok := delivery.DownloadQualityNamed(cmp.Or(quality, delivery.DefaultDownloadQuality))
	if !ok {
		return nil, fmt.Errorf("unknown download quality %q", quality)
	}
	req.Input.Target, req.Input.Quality = delivery.TargetFile, q
	c, err := s.deps.Planner.Plan(ctx, req)
	if err != nil {
		return nil, err
	}
	if c.Input.Source.Video == nil {
		c.Input.Quality = delivery.DownloadQuality{Name: "original"} // a book is always its original
	}
	return c, nil
}

// planRequest gives new requests and explicit retries the same starting
// state. Both use current preferences. A queued worker keeps that selection.
func (s *Service) planRequest(ctx context.Context, user users.User, r Request, d *dbq.Download) (*mediaplan.Plan, error) {
	c, err := s.plan(ctx, mediaplan.Request{
		User: user.ID, Prefs: s.deps.Planner.Preferences(ctx, user, r.Work),
		Selection: mediaplan.Selection{Work: r.Work, Version: r.Version, AudioTrack: r.AudioTrack, SubtitleTrack: r.SubtitleTrack},
		Input:     delivery.Input{Caps: r.Caps, Settings: r.Settings},
	}, r.Quality)
	if err != nil {
		return nil, err
	}
	planned, err := s.encodeDelivery(ctx, c, nil)
	if err != nil {
		return nil, err
	}
	d.VersionID, d.Delivered = c.Version.ID, planned
	d.QueuedAt = time.Now().UnixMilli()
	d.Reason = sql.NullString{}
	if s.needsPreparing(ctx, c) {
		d.State, d.SettledAt = string(Queued), sql.NullInt64{}
	} else {
		d.State, d.SettledAt = string(Ready), sql.NullInt64{Int64: d.QueuedAt, Valid: true}
	}
	return c, nil
}

// replan decides a stored download again from what its device asked, for
// its files as they are now. It keeps the download's version and the audio
// and subtitle it chose, whatever the user has come to prefer since.
func (s *Service) replan(ctx context.Context, d dbq.Download) (*mediaplan.Plan, error) {
	var r Request
	if err := json.Unmarshal([]byte(d.Request), &r); err != nil {
		return nil, err
	}
	var dl delivered
	if err := json.Unmarshal([]byte(d.Delivered), &dl); err != nil {
		return nil, err
	}
	return s.plan(ctx, mediaplan.Request{
		User: d.UserID,
		Selection: mediaplan.Selection{Work: r.Work, Version: d.VersionID, AudioTrack: dl.selectedTrack(media.Audio),
			SubtitleTrack: cmp.Or(dl.selectedTrack(media.Subtitle), &id.ID{})},
		Input: delivery.Input{Caps: r.Caps, Settings: r.Settings},
	}, r.Quality)
}

// selectedTrack is the track of a kind a download selected, or nil for none. For
// subtitles, the zero ID is the choice off.
func (dl delivered) selectedTrack(kind media.TrackKind) *id.ID {
	for _, t := range dl.Tracks {
		if t.Type == kind && t.Selected {
			return &t.Track
		}
	}
	return nil
}

// encodeDelivery serializes the planned download or the finished conversion.
func (s *Service) encodeDelivery(ctx context.Context, c *mediaplan.Plan, converted *transcode.ConvertedFile) (string, error) {
	dl := delivered{Delivery: c.Decision.Delivery, Quality: c.Input.Quality.Name, Size: estimateBytes(c.Input, c.Decision, c.Files)}
	for i, f := range c.Files {
		p := deliveredPart{File: f.ID}
		if i == 0 && converted != nil {
			p.Path, p.Size, p.SHA256 = converted.Path, converted.Size, converted.SHA256
		}
		dl.Parts = append(dl.Parts, p)
	}
	for _, t := range s.offlineTracks(ctx, c) {
		dt := deliveredTrack{
			Type: t.Type, Track: t.Track, Index: t.Index, Selected: t.Selected, Delivery: t.Delivery, Codec: t.Codec, HDR: t.HDR,
			Reason: t.Reason, Unmet: t.Unmet, Encoder: t.Encoder,
		}
		if v := t.Video; v != nil {
			dt.Made = &deliveredRendition{Codec: v.Codec, Width: v.Width, Height: v.Height, Bitrate: v.Bitrate}
		} else if a := t.Audio; a != nil {
			dt.Made = &deliveredRendition{Codec: a.Codec, Channels: a.Channels, Bitrate: a.Bitrate}
		}
		dl.Tracks = append(dl.Tracks, dt)
	}
	b, err := json.Marshal(dl)
	return string(b), err
}

// decision is what a download delivers, as the decision its status shows.
func (dl delivered) decision() delivery.Decision {
	d := delivery.Decision{Delivery: dl.Delivery, Playable: true}
	for _, t := range dl.Tracks {
		td := delivery.TrackDecision{
			Type: t.Type, Track: t.Track, Index: t.Index, Selected: t.Selected, Delivery: t.Delivery, Codec: t.Codec, HDR: t.HDR,
			Reason: t.Reason, Unmet: t.Unmet, Encoder: t.Encoder,
		}
		switch m := t.Made; {
		case m == nil:
		case t.Type == media.Video:
			td.Video = &media.VideoRendition{Codec: m.Codec, Width: m.Width, Height: m.Height, Bitrate: m.Bitrate}
		default:
			td.Audio = &media.AudioRendition{Codec: m.Codec, Channels: m.Channels, Bitrate: m.Bitrate}
		}
		d.Tracks = append(d.Tracks, td)
	}
	return d
}

// loadDelivery reads what a stored download delivers, with its parts' files as the
// catalog has them now.
func (s *Service) loadDelivery(ctx context.Context, d dbq.Download) (delivered, []catalog.File, error) {
	var dl delivered
	if err := json.Unmarshal([]byte(d.Delivered), &dl); err != nil {
		return dl, nil, err
	}
	if len(dl.Parts) == 0 {
		return dl, nil, fmt.Errorf("download %s has no files", d.ID)
	}
	files := make([]catalog.File, len(dl.Parts))
	for i, p := range dl.Parts {
		f, err := s.deps.Catalog.File(ctx, p.File)
		if err != nil {
			return dl, nil, err
		}
		files[i] = f
	}
	return dl, files, nil
}

// needsPreparing reports whether the server must work on a download
// before it's ready, either to convert it or to extract subtitles.
func (s *Service) needsPreparing(ctx context.Context, c *mediaplan.Plan) bool {
	return c.Decision.Delivery == delivery.Conversion || s.subtitlesToExtract(ctx, c)
}

// subtitlesToExtract reports whether a download needs its file's subtitles
// extracted before it's ready. That's either its chosen subtitle or the
// tracks it delivers as separate files.
func (s *Service) subtitlesToExtract(ctx context.Context, c *mediaplan.Plan) bool {
	return s.deps.Planner.SubtitleToExtract(ctx, c) || s.deps.Planner.ExternalSubtitlesToExtract(ctx, c)
}

// offlineTracks is a plan's tracks as an app plays its download offline. A
// conversion's tracks are inside its file, the video first, then the
// audio, then each text track it carries, so each has its stream index
// there.
func (s *Service) offlineTracks(ctx context.Context, c *mediaplan.Plan) []delivery.TrackDecision {
	tracks := slices.Clone(c.Decision.Tracks)
	if c.Decision.Delivery != delivery.Conversion {
		return tracks
	}
	next := 0
	inFile := func(t *delivery.TrackDecision) {
		t.Delivery, t.Index = delivery.File, next
		next++
	}
	for _, kind := range []media.TrackKind{media.Video, media.Audio} {
		if i := slices.IndexFunc(tracks, func(t delivery.TrackDecision) bool { return t.Type == kind && t.Selected }); i >= 0 {
			inFile(&tracks[i])
		}
	}
	for _, text := range s.deps.Planner.TextTracks(ctx, c) {
		if i := slices.IndexFunc(tracks, func(t delivery.TrackDecision) bool { return t.Track.String() == text.ID }); i >= 0 {
			inFile(&tracks[i])
			tracks[i].Codec = "mov_text"
		}
	}
	return tracks
}

// Estimate is what a work's download would be at each quality, before it's
// asked for, so a client can show the sizes and check they fit.
type Estimate struct {
	Work, Version id.ID
	// Playable is false for a work that can't be downloaded. That's a work
	// the user can't see, a work with no file present, or a work refused
	// with Reason.
	Playable bool
	Reason   delivery.Refusal
	Options  []EstimateOption // one per quality, in the download menu's order; a book has only its original
}

// EstimateOption is a download at one quality.
type EstimateOption struct {
	Quality  string
	Size     int64 // in bytes; exact when AsIs, otherwise an estimate from the quality's cap
	AsIs     bool  // the original file is sent unchanged
	Delivery delivery.Mode
}

// Estimate says what downloading each work would produce at each quality,
// on a client with the given capabilities. It decides the same way
// Request does.
func (s *Service) Estimate(ctx context.Context, p auth.Caller, v users.Viewer, caps delivery.Capabilities, settings delivery.Settings, items []mediaplan.Selection) ([]Estimate, error) {
	user, err := s.deps.Users.User(ctx, p.User)
	if err != nil {
		return nil, err
	}
	out := make([]Estimate, len(items))
	for i, it := range items {
		out[i] = Estimate{Work: it.Work, Version: it.Version}
		if ok, err := s.deps.Planner.Visible(ctx, v, it.Work); err != nil || !ok {
			if err != nil {
				return nil, fmt.Errorf("estimate work %s: %w", it.Work, err)
			}
			continue
		}
		c, err := s.plan(ctx, mediaplan.Request{
			User: user.ID, Prefs: s.deps.Planner.Preferences(ctx, user, it.Work),
			Selection: it, Input: delivery.Input{Caps: caps, Settings: settings},
		}, delivery.DefaultDownloadQuality)
		if refused, ok := errors.AsType[*mediaplan.RefusedError](err); ok {
			out[i].Reason = refused.Reason
			continue
		}
		if errors.Is(err, mediaplan.ErrNotFound) {
			continue
		}
		if err != nil {
			return nil, fmt.Errorf("estimate work %s: %w", it.Work, err)
		}
		out[i].Version, out[i].Playable = c.Version.ID, true
		qualities := delivery.DownloadQualities()
		if c.Input.Source.Video == nil {
			qualities = []delivery.DownloadQuality{{Name: "original"}}
		}
		for _, q := range qualities {
			in := c.Input
			in.Quality = q
			d := delivery.Decide(in)
			out[i].Options = append(out[i].Options, EstimateOption{
				Quality: q.Name, Size: estimateBytes(in, d, c.Files), AsIs: d.Delivery == delivery.File, Delivery: d.Delivery,
			})
		}
	}
	return out, nil
}

// estimateBytes is a download's size before it's prepared. It's the
// original's size when the file is sent unchanged or its video is copied.
// Otherwise it's the length times the conversion's bitrates: the video's
// cap and the audio's bitrate. A conversion that aims at its quality
// usually comes in under that, and a hard title on an encoder whose
// quality mode has no cap can come in over it.
func estimateBytes(in delivery.Input, d delivery.Decision, files []catalog.File) int64 {
	var original int64
	for _, f := range files {
		original += f.Size
	}
	length := mediaplan.Duration(files)
	v, ok := d.Selected(media.Video)
	if d.Delivery == delivery.File || !ok || !v.Transcoded() {
		return original
	}
	bitrate := v.Video.Bitrate
	if a, ok := d.Selected(media.Audio); ok {
		if a.Transcoded() {
			bitrate += a.Audio.Bitrate
		} else {
			bitrate += in.AudioBitrate()
		}
	}
	return int64(length.Seconds() * float64(bitrate) / 8)
}
