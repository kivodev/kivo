package mediaplan

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"strings"

	"github.com/mmcdole/kivo/internal/activity"
	"github.com/mmcdole/kivo/internal/catalog"
	"github.com/mmcdole/kivo/internal/config"
	"github.com/mmcdole/kivo/internal/delivery"
	"github.com/mmcdole/kivo/internal/id"
	"github.com/mmcdole/kivo/internal/media"
	"github.com/mmcdole/kivo/internal/subtitles"
	"github.com/mmcdole/kivo/internal/transcode"
	"github.com/mmcdole/kivo/internal/users"
	"github.com/mmcdole/kivo/internal/userstate"
)

// Deps provides the catalog, user preferences and media capabilities used during planning.
type Deps struct {
	Catalog      *catalog.Catalog
	Users        *users.Service
	Userstate    *userstate.Service
	Settings     *config.Store
	Subtitles    *subtitles.Service
	Transcoder   *transcode.Transcoder
	Accelerators Accelerators
	Problems     activity.ProblemSink
}

// Planner selects media and runs the transcodes a plan requires.
type Planner struct{ deps Deps }

// New returns a planner shared by live plays and offline downloads.
func New(d Deps) *Planner { return &Planner{deps: d} }

// Selection identifies the requested media. A zero Version lets the planner
// choose a version that contains the tracks. An omitted track follows
// preferences. A non-nil zero subtitle ID explicitly turns subtitles off.
type Selection struct {
	Work, Version             id.ID
	AudioTrack, SubtitleTrack *id.ID
}

// Request combines a media selection with the constraints of one play or download.
type Request struct {
	User      id.ID
	Selection Selection
	Prefs     Preferences
	Input     delivery.Input // delivery constraints, before loading the source and encoders
	CPU       bool           // the previous play failed on an accelerator
}

// Plan binds a version and its files to a delivery decision. Keep the
// input so the decision can be recalculated if an encoder fails.
type Plan struct {
	Work     id.ID
	Version  catalog.Version
	Files    []catalog.File
	Input    delivery.Input
	Decision delivery.Decision
	styled   styled // the first part's styled subtitles, as last looked up
	// CPU means the video transcode runs on the CPU, because an
	// accelerator failed it or failed the play it replaces.
	CPU bool
	// keyframes holds the file's keyframes, where a remux cuts it, read
	// when the plan was made. It's nil when the file can't be remuxed
	// or the plan wasn't made for a stream.
	keyframes []media.Keyframe
}

// Plan chooses a playable version before preparing its selected subtitle.
func (s *Planner) Plan(ctx context.Context, req Request) (*Plan, error) {
	req.Input.Encoders = s.encoders(req.CPU)
	r := req.Selection
	versions, err := s.deps.Catalog.VersionsOf(ctx, r.Work)
	if err != nil {
		return nil, err
	}
	var resume id.ID
	if r.Version.IsZero() && r.AudioTrack == nil && (r.SubtitleTrack == nil || r.SubtitleTrack.IsZero()) {
		last, resumable, err := s.deps.Userstate.LastVersion(ctx, req.User, r.Work)
		if err != nil {
			return nil, err
		}
		if resumable {
			resume = last
		}
		versions = editionVersions(versions, last)
	}
	c, err := s.selectVersion(ctx, req, versions, resume)
	if err != nil {
		return nil, err
	}
	if req.Input.Target == delivery.TargetStream && s.selectedSubtitleMissing(ctx, c) {
		if err := s.PrepareSubtitles(ctx, c); err != nil {
			if ctx.Err() != nil {
				return nil, ctx.Err()
			}
			return nil, &RefusedError{Err: ErrNotPlayable, Reason: delivery.RefuseSubtitleUnplayable}
		}
	}
	return c, nil
}

// An explicit version or track pins the selection. Otherwise keep a
// resumable version, then prefer the first playable copy that needs no
// video encoding. Never substitute a different cut.
func (s *Planner) selectVersion(ctx context.Context, req Request, versions []catalog.Version, resume id.ID) (*Plan, error) {
	r := req.Selection
	var best *Plan
	for _, ver := range versions {
		if !r.Version.IsZero() && ver.ID != r.Version {
			continue
		}
		c, err := s.decideVersion(ctx, ver, req)
		if err != nil {
			return nil, err
		}
		if c == nil {
			continue
		}
		if best == nil || !best.Decision.Playable && c.Decision.Playable {
			best = c
		}
		v, _ := c.Decision.Selected(media.Video)
		if c.Decision.Playable && (ver.ID == resume || !v.Transcoded()) {
			return c, nil
		}
	}
	if best == nil {
		return nil, fmt.Errorf("%w: no matching version of work %s", ErrNotFound, r.Work)
	}
	if err := best.checkPlayable(); err != nil {
		return nil, err
	}
	return best, nil
}

// Visible reports whether a viewer may see a work.
func (s *Planner) Visible(ctx context.Context, v users.Viewer, work id.ID) (bool, error) {
	err := s.deps.Catalog.Visible(ctx, v, work)
	if errors.Is(err, catalog.ErrNotFound) {
		return false, nil
	}
	return err == nil, err
}

// SelectedSubtitle is the subtitle track the plan selected, or the zero
// ID for none.
func (c *Plan) SelectedSubtitle() id.ID {
	if sub := c.Input.Source.Subtitle; sub != nil {
		return sub.Track
	}
	return id.ID{}
}

// SelectedAudio is the audio track the plan selected, or the zero ID for
// none.
func (c *Plan) SelectedAudio() id.ID {
	if a := c.Input.Source.Audio; a != nil {
		return a.ID
	}
	return id.ID{}
}

// Accelerator is the accelerator encoding the plan's video. It's empty
// when the video isn't encoded on an accelerator.
func (c *Plan) Accelerator() media.Accelerator {
	if v, ok := c.Decision.Selected(media.Video); ok && v.Transcoded() {
		return v.Accelerator
	}
	return ""
}

// editionVersions keeps the last version first and alternatives in catalog
// order, restricted to its edition. Without history use the first edition.
func editionVersions(versions []catalog.Version, last id.ID) []catalog.Version {
	if len(versions) < 2 {
		return versions
	}
	if i := slices.IndexFunc(versions, func(v catalog.Version) bool { return v.ID == last }); i > 0 {
		v := versions[i]
		copy(versions[1:i+1], versions[:i])
		versions[0] = v
	}
	edition := versions[0].Edition
	return slices.DeleteFunc(versions, func(v catalog.Version) bool { return v.Edition != edition })
}

// decideVersion decides a version for the request: its files, the tracks
// it would play, and their deliveries. It returns nil for a version with a
// missing file, or without a track the request chooses. That way a chosen
// track's ID selects its version when the request names none.
func (s *Planner) decideVersion(ctx context.Context, v catalog.Version, req Request) (*Plan, error) {
	files, ok, err := s.loadVersionFiles(ctx, v)
	if err != nil || !ok {
		return nil, err
	}
	src, st, ok := s.buildSource(ctx, files[0], req)
	if !ok {
		return nil, nil
	}
	c := &Plan{Work: req.Selection.Work, Version: v, Files: files, styled: st, Input: req.Input, CPU: req.CPU}
	c.Input.Source = src
	// Choose the audio before boost turns a direct play into a stream.
	c.Input.DialogueBoost = false
	c.Decision = delivery.Decide(c.Input)
	if req.Selection.AudioTrack == nil && c.Decision.Delivery != delivery.File {
		c.playableAudio()
	}
	if req.Input.DialogueBoost {
		c.Input.DialogueBoost = true
		c.Decision = delivery.Decide(c.Input)
	}
	if c.copiesVideoStream() {
		f := c.Files[0]
		c.keyframes = s.deps.Transcoder.RemuxKeyframes(ctx, transcode.FileRef{ID: f.ID, Path: f.Path(), Duration: f.Probe.Duration})
		if c.keyframes == nil {
			c.Input.Source.Remuxable = false
			c.Decision = delivery.Decide(c.Input)
		}
	}
	return c, nil
}

func (s *Planner) loadVersionFiles(ctx context.Context, v catalog.Version) ([]catalog.File, bool, error) {
	files := make([]catalog.File, 0, len(v.Parts))
	for _, part := range v.Parts {
		f, err := s.deps.Catalog.File(ctx, part)
		if err != nil {
			return nil, false, err
		}
		if !f.Present {
			return nil, false, nil
		}
		files = append(files, f)
	}
	return files, true, nil
}

func (s *Planner) buildSource(ctx context.Context, first catalog.File, req Request) (delivery.Source, styled, bool) {
	r := req.Selection
	src := delivery.Source{Container: first.Probe.Container, Ext: strings.ToLower(filepath.Ext(first.RelPath)), Bitrate: first.Probe.Bitrate}

	for _, t := range first.Tracks {
		mt := probed(t)
		if mt.Kind == media.Video && !mt.AttachedPicture || mt.Kind == media.Audio {
			src.Tracks = append(src.Tracks, delivery.SourceTrack{ID: t.ID, Track: mt})
		}
	}
	if i := slices.IndexFunc(src.Tracks, func(t delivery.SourceTrack) bool { return t.Kind == media.Video }); i >= 0 {
		src.Video = &src.Tracks[i]
	}
	if r.AudioTrack != nil {
		i := slices.IndexFunc(src.Tracks, func(t delivery.SourceTrack) bool { return t.Kind == media.Audio && t.ID == *r.AudioTrack })
		if i < 0 {
			return delivery.Source{}, styled{}, false
		}
		src.Audio = &src.Tracks[i]
	} else {
		src.Audio = pickAudio(src.Tracks, req.Prefs)
	}
	src.DefaultAudio = src.Audio != nil && src.Audio == audioIn(src.Tracks, "")
	var subID id.ID
	if r.SubtitleTrack != nil {
		subID = *r.SubtitleTrack
	} else {
		subID = pickSubtitle(subtitlesOf(first), src.Audio, req.Prefs)
	}
	src.Subtitles = subtitleSources(first)
	if !subID.IsZero() {
		i := slices.IndexFunc(src.Subtitles, func(sub delivery.SubtitleSource) bool { return sub.Track == subID })
		if i < 0 {
			return delivery.Source{}, styled{}, false
		}
		src.Subtitle = &src.Subtitles[i]
	}
	st := s.styledOf(ctx, first)
	for i, sub := range src.Subtitles {
		src.Subtitles[i].Prepared = s.prepared(ctx, first, sub, st)
	}
	// Check the keyframe index only if the decision copies video.
	src.Remuxable = src.Video != nil && req.Input.Target == delivery.TargetStream
	return src, st, true
}

// copiesVideoStream reports whether the decision streams HLS with copied
// video, which is the only path that needs container keyframes to cut
// segments.
func (c *Plan) copiesVideoStream() bool {
	if c.Decision.Delivery != delivery.Stream {
		return false
	}
	v, ok := c.Decision.Selected(media.Video)
	return ok && v.Video != nil && v.Video.Codec == media.Copy
}

// playableAudio switches a play that can't play its file directly to
// another audio track when that track lets it: the file's only obstacle
// was its audio, as a TV that decodes Dolby Digital but not TrueHD or DTS
// meets in a Blu-ray rip that carries both. The track is in the same
// language, isn't a commentary or an audio description, and keeps as many
// channels, up to the 5.1 a transcode would make anyway. Of several, the
// one with the most channels wins, then E-AC-3 over AC-3, then the first
// in the file.
func (c *Plan) playableAudio() {
	in := c.Input
	a := in.Source.Audio
	if a == nil || a.IsCommentary() || a.IsDescription() {
		return
	}
	lang, channels := media.BaseLanguage(a.Language), min(delivery.SourceChannels(a.Track), 6)
	tracks := in.Source.Tracks
	def := audioIn(tracks, "")
	var candidates []int
	for i, t := range tracks {
		if t.Kind == media.Audio && t.ID != a.ID && !t.IsCommentary() && !t.IsDescription() && media.BaseLanguage(t.Language) == lang &&
			delivery.SourceChannels(t.Track) >= channels {
			candidates = append(candidates, i)
		}
	}
	slices.SortStableFunc(candidates, func(x, y int) int {
		return cmp.Or(delivery.SourceChannels(tracks[y].Track)-delivery.SourceChannels(tracks[x].Track), dolbyRank(tracks[x].Codec)-dolbyRank(tracks[y].Codec))
	})
	for _, i := range candidates {
		try := in
		try.Source.Audio, try.Source.DefaultAudio = &tracks[i], &tracks[i] == def
		if d := delivery.Decide(try); d.Delivery == delivery.File {
			c.Input, c.Decision = try, d
			return
		}
	}
}

// dolbyRank orders codecs for playableAudio: E-AC-3, then AC-3, then the rest.
func dolbyRank(codec media.Codec) int {
	switch codec {
	case media.EAC3:
		return 0
	case media.AC3:
		return 1
	}
	return 2
}

func (c *Plan) checkPlayable() error {
	if !c.Decision.Playable {
		return &RefusedError{Err: ErrNotPlayable, Reason: c.Decision.Refusal, Unmet: c.Decision.Unmet}
	}
	return nil
}

// redecide updates a plan for the encoders available now.
func (s *Planner) redecide(c *Plan) {
	c.Input.Encoders = s.encoders(c.CPU)
	c.Decision = delivery.Decide(c.Input)
}

// spec builds a play's or a download's transcode from its decision. The
// spec has the file, the video (copied or encoded on the chosen
// accelerator), and the audio. It may also have a subtitle to burn in, or
// one to carry in the stream or, for a download, in the file. A download
// also carries its other text tracks in the file.
func (s *Planner) spec(ctx context.Context, c *Plan) (transcode.Spec, error) {
	if err := c.checkPlayable(); err != nil {
		return transcode.Spec{}, err
	}
	f := c.Files[0]
	spec := transcode.Spec{
		File: transcode.FileRef{ID: f.ID, Path: f.Path(), Duration: f.Probe.Duration, Start: f.Probe.Start, Bitrate: f.Probe.Bitrate, Keyframes: c.keyframes},
	}
	if t, ok := c.Decision.Selected(media.Subtitle); ok && t.Delivery == delivery.Burn {
		ref, fonts, err := s.burnIn(ctx, c, t)
		if err != nil {
			return spec, err
		}
		spec.BurnIn, spec.Fonts = ref, fonts
	}
	spec.Text = s.TextTracks(ctx, c)
	if t, ok := c.Decision.Selected(media.Video); ok {
		if t.Transcoded() {
			spec.Accelerator = t.Accelerator
		}
		spec.Source, spec.VideoTrack, spec.Video = c.Input.Source.Video.Track, t.Index, *t.Video
	}
	if audio, ok := c.Decision.Selected(media.Audio); ok {
		out := media.AudioOut{Track: audio.Index, Out: *audio.Audio}
		if src := c.Input.Source.Audio; src != nil {
			out.Source, out.SourceChannels, out.Language = src.Codec, src.Channels, src.Language
			spec.AudioTitle = cmp.Or(src.Title, src.Language)
		}
		spec.Audio = []media.AudioOut{out}
	}
	spec.MuxedAudio = c.Input.Caps.Stream.MuxedAudio
	return spec, nil
}

// probed returns a stored track as the probe described it.
func probed(t catalog.Track) media.Track {
	var mt media.Track
	if err := json.Unmarshal(t.Info, &mt); err != nil {
		mt = media.Track{Kind: media.TrackKind(t.Type), Codec: media.Codec(t.Codec)}
	}
	mt.Index = t.Index
	return mt
}
