package playback

import (
	"cmp"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"strings"
	"time"

	"github.com/mmcdole/kivo/internal/auth"
	"github.com/mmcdole/kivo/internal/catalog"
	"github.com/mmcdole/kivo/internal/config"
	"github.com/mmcdole/kivo/internal/id"
	"github.com/mmcdole/kivo/internal/media"
	"github.com/mmcdole/kivo/internal/playback/dbq"
	"github.com/mmcdole/kivo/internal/store"
	"github.com/mmcdole/kivo/internal/tasks"
	"github.com/mmcdole/kivo/internal/transcode"
	"github.com/mmcdole/kivo/internal/users"
)

// delivered is a download as its device gets it: how it's delivered, its
// parts and its tracks. It's stored with the download as JSON, first as
// planned, then, once the download is ready, as it was made. Its fields
// are only ever added to, each under the JSON name it has, so a stored one
// always reads.
type delivered struct {
	Delivery Delivery         `json:"delivery"`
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

// deliveredTrack is one choice of a download, as a TrackDecision is of a
// play: a track inside its file, at its stream index there, or its own
// file fetched with it.
type deliveredTrack struct {
	Type     media.TrackKind     `json:"type"`
	Track    id.ID               `json:"track,omitzero"`
	Index    int                 `json:"index"`
	Selected bool                `json:"selected,omitempty"`
	Delivery Delivery            `json:"delivery,omitempty"`
	Codec    media.Codec         `json:"codec,omitempty"`
	HDR      string              `json:"hdr,omitempty"`
	Reason   Reason              `json:"reason,omitempty"`
	Unmet    *Unmet              `json:"unmet,omitempty"`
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
func (s *Downloads) plan(ctx context.Context, user id.ID, prefs trackPrefs, r DownloadRequest) (*choice, error) {
	q, ok := DownloadQualityNamed(cmp.Or(r.Quality, defaultDownloadQuality))
	if !ok {
		return nil, fmt.Errorf("unknown download quality %q", r.Quality)
	}
	sr := StartRequest{Work: r.Work, Version: r.Version, AudioTrack: r.AudioTrack, SubtitleTrack: r.SubtitleTrack, Caps: r.Caps, Settings: r.Settings}
	base := input{Caps: r.Caps, Settings: r.Settings, Encoders: s.encoders(false), Target: targetFile, Quality: q}
	c, err := s.choose(ctx, user, sr, prefs, base)
	if err != nil {
		return nil, err
	}
	if c.input.Source.Video == nil {
		c.input.Quality = DownloadQuality{Name: "original"} // a book is always its original
	}
	c.styled = s.styledOf(ctx, c.files[0])
	return &c, nil
}

// planAsked plans a download as its user asks for it now. It returns the
// choice, and what it delivers as planned, to store.
func (s *Downloads) planAsked(ctx context.Context, user users.User, r DownloadRequest) (*choice, string, error) {
	c, err := s.plan(ctx, user.ID, s.prefsFor(ctx, user, r.Work), r)
	if err != nil {
		return nil, "", err
	}
	planned, err := s.deliveredBy(ctx, c, nil)
	return c, planned, err
}

// replan decides a stored download again from what its device asked, for
// its files as they are now. It keeps the download's version and the audio
// and subtitle it chose, whatever the user has come to prefer since.
func (s *Downloads) replan(ctx context.Context, d dbq.Download) (*choice, error) {
	var r DownloadRequest
	if err := json.Unmarshal([]byte(d.Request), &r); err != nil {
		return nil, err
	}
	var dl delivered
	if err := json.Unmarshal([]byte(d.Delivered), &dl); err != nil {
		return nil, err
	}
	r.Version, r.AudioTrack, r.SubtitleTrack = d.VersionID, dl.chose(media.Audio), cmp.Or(dl.chose(media.Subtitle), &id.ID{})
	return s.plan(ctx, d.UserID, trackPrefs{}, r)
}

// chose is the track of a kind a download selected, or nil for none. For
// subtitles, the zero ID is the choice off.
func (dl delivered) chose(kind media.TrackKind) *id.ID {
	for _, t := range dl.Tracks {
		if t.Type == kind && t.Selected {
			return &t.Track
		}
	}
	return nil
}

// deliveredBy is what a choice delivers as a download, as JSON to store:
// as planned, or once converted is made, as made.
func (s *Downloads) deliveredBy(ctx context.Context, c *choice, converted []transcode.ConvertedFile) (string, error) {
	dl := delivered{Delivery: c.decision.Delivery, Quality: c.input.Quality.Name, Size: estimateBytes(c.input, c.decision, c.files)}
	for i, f := range c.files {
		p := deliveredPart{File: f.ID}
		if i < len(converted) {
			p.Path, p.Size, p.SHA256 = converted[i].Path, converted[i].Size, converted[i].SHA256
		}
		dl.Parts = append(dl.Parts, p)
	}
	for _, t := range s.downloaded(ctx, c) {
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
func (dl delivered) decision() Decision {
	d := Decision{Delivery: dl.Delivery, Playable: true}
	for _, t := range dl.Tracks {
		td := TrackDecision{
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

// kept reads what a stored download delivers, with its parts' files as the
// catalog has them now.
func (s *Downloads) kept(ctx context.Context, d dbq.Download) (delivered, []catalog.File, error) {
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
func (s *Downloads) needsPreparing(ctx context.Context, c *choice) bool {
	return c.decision.Delivery == DeliverConversion || s.subtitlesToExtract(ctx, c)
}

// subtitlesToExtract reports whether a download needs its file's subtitles
// extracted before it's ready. That's either its chosen subtitle or the
// tracks it delivers as separate files.
func (s *Downloads) subtitlesToExtract(ctx context.Context, c *choice) bool {
	return s.subtitleToExtract(ctx, c) || s.externalSubtitlesToExtract(ctx, c)
}

// externalSubtitlesToExtract reports whether a download delivers an
// embedded subtitle track external, as a file that isn't ready yet, while the file's
// subtitles aren't extracted. The download waits so every track comes
// down with it. A track still missing after extraction couldn't be
// extracted, and is left out.
func (s *Downloads) externalSubtitlesToExtract(ctx context.Context, c *choice) bool {
	f := c.files[0]
	waits := slices.ContainsFunc(s.externalSubtitles(ctx, f, c.styled, c.decision.Tracks), func(d ExternalSubtitle) bool {
		_, embedded := embeddedSubtitle(f, d.Track)
		return embedded && !d.Ready
	})
	return waits && !s.extractedAll(ctx, f)
}

// extractedAll reports whether a file's subtitle extraction has run and
// every font it lists is in the store. It uses Styled's answer, which
// covers the whole extraction.
func (s *Downloads) extractedAll(ctx context.Context, f catalog.File) bool {
	_, ok, err := s.deps.Subtitles.Styled(ctx, f.ID)
	if err != nil {
		slog.WarnContext(ctx, "playback: subtitle extraction", "file", f.ID, "err", err)
	}
	return ok
}

// subtitleToExtract reports whether a download's subtitle isn't prepared
// yet. That applies to an embedded text track kept as a file or burned in,
// and to a PGS track kept as a file. Subtitle files, a track the
// conversion carries in its file or the client reads from the original,
// and a burned-in PGS track are all read from the source, so they need
// nothing.
func (s *Downloads) subtitleToExtract(ctx context.Context, c *choice) bool {
	sub := c.input.Source.Subtitle
	t, ok := c.decision.Selected(media.Subtitle)
	if sub == nil || !ok || sub.OwnFile || t.Delivery == DeliverStream || t.Delivery == DeliverFile ||
		t.Delivery == DeliverBurn && !formatOf(sub.Codec).Text() {
		return false
	}
	return !s.prepared(ctx, c.files[0], *sub, s.styledOf(ctx, c.files[0]))
}

// downloaded is a choice's tracks as an app plays its download offline. A
// conversion's tracks are inside its file, the video first, then the
// audio, then each text track it carries, so each has its stream index
// there.
func (s *Downloads) downloaded(ctx context.Context, c *choice) []TrackDecision {
	tracks := slices.Clone(c.decision.Tracks)
	if c.decision.Delivery != DeliverConversion {
		return tracks
	}
	next := 0
	inFile := func(t *TrackDecision) {
		t.Delivery, t.Index = DeliverFile, next
		next++
	}
	for _, kind := range []media.TrackKind{media.Video, media.Audio} {
		if i := slices.IndexFunc(tracks, func(t TrackDecision) bool { return t.Type == kind && t.Selected }); i >= 0 {
			inFile(&tracks[i])
		}
	}
	for _, text := range s.textTracks(ctx, c) {
		if i := slices.IndexFunc(tracks, func(t TrackDecision) bool { return t.Track.String() == text.ID }); i >= 0 {
			inFile(&tracks[i])
			tracks[i].Codec = "mov_text"
		}
	}
	return tracks
}

// SubtitlesReplaced listens for the subtitles package replacing tracks.
// In tx, it moves every download that asked for or delivers a replaced
// track to the new track, so the download's status and a retry
// name a track that exists.
func (s *Downloads) SubtitlesReplaced(ctx context.Context, tx *store.Tx, replaced []id.ID, by id.ID) error {
	for _, old := range replaced {
		if _, err := dbq.New(tx).MoveDownloadSubtitle(ctx, dbq.MoveDownloadSubtitleParams{FromTrack: old.String(), ToTrack: by.String()}); err != nil {
			return fmt.Errorf("move downloads off subtitle %s: %w", old, err)
		}
	}
	return nil
}

// EstimateRequest asks for an estimate of a work's download, with the
// choices the download would be requested with.
type EstimateRequest struct {
	Work, Version             id.ID  // a zero Version means the version a play would pick
	AudioTrack, SubtitleTrack *id.ID // the same as in DownloadRequest
}

// Estimate is what a work's download would be at each quality, before it's
// asked for, so a client can show the sizes and check they fit.
type Estimate struct {
	Work, Version id.ID
	// Playable is false for a work that can't be downloaded. That's a work
	// the user can't see, a work with no file present, or a work refused
	// with Reason.
	Playable bool
	Reason   Refusal
	Options  []EstimateOption // one per quality, in the download menu's order; a book has only its original
}

// EstimateOption is a download at one quality.
type EstimateOption struct {
	Quality  string
	Size     int64 // in bytes; exact when AsIs, otherwise an estimate from the quality's cap
	AsIs     bool  // the original file is sent unchanged
	Delivery Delivery
}

// Estimate says what downloading each work would produce at each quality,
// on a client with the given capabilities. It decides the same way
// Request does.
func (s *Downloads) Estimate(ctx context.Context, p auth.Caller, v users.Viewer, caps Capabilities, settings Settings, items []EstimateRequest) ([]Estimate, error) {
	user, err := s.deps.Users.User(ctx, p.User)
	if err != nil {
		return nil, err
	}
	out := make([]Estimate, len(items))
	for i, it := range items {
		out[i] = Estimate{Work: it.Work, Version: it.Version}
		if !user.Downloads {
			out[i].Reason = RefuseDownloadsNotAllowed
			continue
		}
		if ok, err := s.visible(ctx, v, it.Work); err != nil || !ok {
			if err != nil {
				return nil, fmt.Errorf("estimate work %s: %w", it.Work, err)
			}
			continue
		}
		c, err := s.plan(ctx, user.ID, s.prefsFor(ctx, user, it.Work), DownloadRequest{
			Work: it.Work, Version: it.Version, AudioTrack: it.AudioTrack, SubtitleTrack: it.SubtitleTrack, Caps: caps, Settings: settings,
		})
		if refused, ok := errors.AsType[*RefusedError](err); ok {
			out[i].Reason = refused.Reason
			continue
		}
		if errors.Is(err, ErrNotFound) {
			continue
		}
		if err != nil {
			return nil, fmt.Errorf("estimate work %s: %w", it.Work, err)
		}
		out[i].Version, out[i].Playable = c.version.ID, true
		qualities := downloadQualities
		if c.input.Source.Video == nil {
			qualities = []DownloadQuality{{Name: "original"}}
		}
		for _, q := range qualities {
			in := c.input
			in.Quality = q
			d := decide(in)
			out[i].Options = append(out[i].Options, EstimateOption{
				Quality: q.Name, Size: estimateBytes(in, d, c.files), AsIs: d.Delivery == DeliverFile, Delivery: d.Delivery,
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
func estimateBytes(in input, d Decision, files []catalog.File) int64 {
	var original int64
	for _, f := range files {
		original += f.Size
	}
	length := duration(files)
	v, ok := d.Selected(media.Video)
	if d.Delivery == DeliverFile || !ok || !v.Transcoded() {
		return original
	}
	bitrate := v.Video.Bitrate
	if a, ok := d.Selected(media.Audio); ok {
		if a.Transcoded() {
			bitrate += a.Audio.Bitrate
		} else {
			bitrate += in.audioBitrate()
		}
	}
	return int64(length.Seconds() * float64(bitrate) / 8)
}

// preparingAtOnce is how many downloads are prepared at once.
func (s *Downloads) preparingAtOnce(config.Settings) int {
	if accel, _ := s.accelerators(false); len(accel) > 0 {
		return 2
	}
	return 1
}

// prepare prepares one download. It plans the download again for
// its files as they are now, extracts the subtitles it needs from its
// file, then converts it. If the accelerator fails before producing any
// output, the conversion runs again on the CPU. Finally it settles the
// download as ready, delivering what was made, or as failed with the
// reason. A file that can't be read is tried again on later passes before
// the download fails. A download that can't be planned any more, its
// version or a track gone, fails at once. After a server restart, the
// download waits in line and starts again.
func (s *Downloads) prepare(ctx context.Context, download id.ID) error {
	d, err := s.q.GetDownload(ctx, download)
	if errors.Is(err, sql.ErrNoRows) {
		return nil // the app removed the download
	}
	if err != nil {
		return err
	}
	if state := DownloadState(d.State); state != downloadQueued && state != DownloadPreparing {
		return nil
	}
	c, err := s.replan(ctx, d)
	if _, refused := errors.AsType[*RefusedError](err); refused || errors.Is(err, ErrNotFound) || errors.Is(err, catalog.ErrNotFound) {
		return s.settle(ctx, d, nil, nil, RefuseSourceUnreadable, err)
	}
	if err != nil {
		return err
	}
	if err := s.db.Write(ctx, func(ctx context.Context, tx *store.Tx) error {
		_, err := dbq.New(tx).StartDownload(ctx, d.ID)
		return err
	}); err != nil {
		return err
	}
	pctx, cancel := context.WithCancel(ctx)
	defer cancel()
	p := &preparation{user: d.UserID, cancel: cancel, total: duration(c.files), done: make(chan struct{})}
	s.mu.Lock()
	s.preparing[d.ID] = p
	s.mu.Unlock()
	// A download put back in line is told of once it's out of preparing,
	// so its status reads queued.
	requeued := false
	defer func() {
		s.mu.Lock()
		delete(s.preparing, d.ID)
		s.mu.Unlock()
		close(p.done)
		if requeued {
			s.changed(d.UserID)
		}
	}()
	s.changed(d.UserID)

	files, why, err := s.prepareFiles(pctx, d, c, p)
	s.mu.Lock()
	removed := p.removed
	s.mu.Unlock()
	switch {
	case removed:
		return nil
	case errors.Is(ctx.Err(), context.Canceled):
		// The server is stopping. The download is prepared again after a
		// restart.
		s.requeue(context.WithoutCancel(ctx), d.ID)
		requeued = true
		return ctx.Err()
	case errors.Is(err, media.ErrSourceUnreadable) && s.attempt(d.ID) < downloadAttempts:
		slog.WarnContext(ctx, "playback: download's file unreadable; trying again later", "work", d.WorkID, "err", err)
		s.requeue(ctx, d.ID)
		requeued = true
		return err
	}
	s.mu.Lock()
	delete(s.attempts, d.ID)
	s.mu.Unlock()
	return s.settle(context.WithoutCancel(ctx), d, c, files, why, err)
}

// stepConvert is the step a download's preparation reports while its
// conversion is made.
const stepConvert = "convert"

// attempt counts one more attempt at a download whose file couldn't be
// read, and returns how many there have been.
func (s *Downloads) attempt(download id.ID) int {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.attempts[download]++
	return s.attempts[download]
}

// prepareFiles extracts a download's subtitles when it needs them, then
// converts it if its decision says so. It returns the converted files, or
// why it failed.
func (s *Downloads) prepareFiles(ctx context.Context, d dbq.Download, c *choice, p *preparation) ([]transcode.ConvertedFile, Refusal, error) {
	if s.subtitlesToExtract(ctx, c) {
		if err := s.extractSubtitles(ctx, c); err != nil {
			return nil, RefuseSubtitlesUnavailable, err
		}
	}
	if c.decision.Delivery != DeliverConversion {
		return nil, "", nil
	}
	s.mu.Lock()
	p.started = time.Now()
	s.mu.Unlock()
	tasks.Progress(ctx, stepConvert, 0, 0)
	reached := func(at time.Duration) {
		s.mu.Lock()
		p.reached = at
		tell := time.Since(p.notified) >= progressEvery
		if tell {
			p.notified = time.Now()
		}
		s.mu.Unlock()
		if tell {
			s.changed(p.user)
		}
	}
	var files []transcode.ConvertedFile
	err := s.transcodeWithFallback(ctx, c, func(spec transcode.Spec) error {
		var err error
		files, err = s.deps.Transcoder.Download(ctx, d.ID.String(), spec, reached)
		return err
	})
	switch {
	case errors.Is(err, transcode.ErrStorageFull):
		return nil, RefuseStorageFull, err
	case errors.Is(err, media.ErrSourceUnreadable):
		return nil, RefuseSourceUnreadable, err
	case err != nil:
		return nil, RefuseTranscodeFailed, err
	}
	return files, "", nil
}

// stepExtractSubtitles is the step a download's preparation reports while
// its file's subtitles are extracted.
const stepExtractSubtitles = "extractSubtitles"

// errSubtitleUnprepared means the extraction of a download's file didn't
// make the download's subtitle.
var errSubtitleUnprepared = errors.New("subtitle wasn't prepared")

// extractSubtitles has the subtitles package prepare a download's file,
// then reads its styled subtitles again. If the download's own subtitle
// still isn't prepared, the download fails. Other tracks it delivers as
// separate files are left out if they're missing.
func (s *Downloads) extractSubtitles(ctx context.Context, c *choice) error {
	tasks.Progress(ctx, stepExtractSubtitles, 0, 0)
	f := c.files[0]
	err := s.deps.Subtitles.Prepare(ctx, f.ID)
	if ctx.Err() != nil {
		return ctx.Err()
	}
	c.styled = s.styledOf(ctx, f)
	missing := s.subtitleToExtract(ctx, c)
	switch {
	case missing && err != nil:
		return err
	case missing:
		return fmt.Errorf("%w: track %d of %s", errSubtitleUnprepared, c.input.Source.Subtitle.Index, f.ID)
	case err != nil:
		slog.WarnContext(ctx, "playback: download's subtitles weren't extracted; going without them", "file", f.ID, "err", err)
	}
	return nil
}

// requeue puts a download that stopped partway back in line.
func (s *Downloads) requeue(ctx context.Context, download id.ID) {
	err := s.db.Write(ctx, func(ctx context.Context, tx *store.Tx) error { return dbq.New(tx).RequeueDownload(ctx, download) })
	if err != nil {
		slog.WarnContext(ctx, "playback: requeue download", "err", err)
	}
}

// settle records a download as ready, delivering what c made with its
// converted files, or as failed with the reason. If the app removed the
// download in the meantime, the converted files are deleted instead.
func (s *Downloads) settle(ctx context.Context, d dbq.Download, c *choice, files []transcode.ConvertedFile, why Refusal, cause error) error {
	state, reason, made := downloadReady, sql.NullString{}, sql.NullString{}
	if cause != nil {
		state, reason = downloadFailed, sql.NullString{String: string(why), Valid: true}
		slog.WarnContext(ctx, "playback: download failed", "work", d.WorkID, "reason", why, "err", cause)
	} else {
		b, err := s.deliveredBy(ctx, c, files)
		if err != nil {
			return err
		}
		made = sql.NullString{String: b, Valid: true}
		if files != nil {
			slog.InfoContext(ctx, "playback: download ready", "work", d.WorkID, "took", time.Since(time.UnixMilli(d.QueuedAt)).Round(time.Second))
		}
	}
	var n int64
	err := s.db.Write(ctx, func(ctx context.Context, tx *store.Tx) error {
		q := dbq.New(tx)
		if now, err := q.GetDownload(ctx, d.ID); err == nil && made.Valid {
			made.String = moved(made.String, d.Delivered, now.Delivered)
		}
		var err error
		n, err = q.SettleDownload(ctx, dbq.SettleDownloadParams{
			ID: d.ID, State: string(state), Reason: reason, Delivered: made, SettledAt: sql.NullInt64{Int64: time.Now().UnixMilli(), Valid: true},
		})
		return err
	})
	if err != nil {
		return err
	}
	if n == 0 && files != nil {
		return s.deps.Transcoder.DeleteDownload(d.ID.String())
	}
	s.changed(d.UserID)
	return nil
}

// moved renames, in what a download delivers as made, each track that was
// replaced while it was made. was is what the download delivered when its
// preparation read it, and now what it delivers since, the same tracks in
// the same order.
func moved(made, was, now string) string {
	var a, b delivered
	if was == now || json.Unmarshal([]byte(was), &a) != nil || json.Unmarshal([]byte(now), &b) != nil {
		return made
	}
	for i := range min(len(a.Tracks), len(b.Tracks)) {
		if from, to := a.Tracks[i].Track, b.Tracks[i].Track; from != to {
			made = strings.ReplaceAll(made, from.String(), to.String())
		}
	}
	return made
}
