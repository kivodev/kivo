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

// Plan picks the version and decides it from the stored probe results.
// Starting a play never runs ffprobe, and a file replaced since its last
// probe is decided again. A version that doesn't belong to the work
// returns ErrNotFound. A request that names no version plays the version
// its chosen track belongs to, or with no track chosen, the work's default
// version (see defaultVersion).
func (s *Planner) Plan(ctx context.Context, req Request) (*Plan, error) {
	req.Input.Encoders = s.encoders(req.CPU)
	r := req.Selection
	versions, err := s.deps.Catalog.VersionsOf(ctx, r.Work)
	if err != nil {
		return nil, err
	}
	switch {
	case !r.Version.IsZero():
		versions = slices.DeleteFunc(versions, func(ver catalog.Version) bool { return ver.ID != r.Version })
	case r.AudioTrack == nil && (r.SubtitleTrack == nil || r.SubtitleTrack.IsZero()):
		last, err := s.deps.Userstate.LastVersion(ctx, req.User, r.Work)
		if err != nil {
			return nil, err
		}
		versions = defaultVersion(versions, last)
	}
	for _, ver := range versions {
		c, err := s.decideVersion(ctx, ver, req)
		if err != nil {
			return nil, err
		}
		if c == nil {
			continue
		}
		if err := c.checkPlayable(); err != nil {
			return nil, err
		}
		return c, nil
	}
	return nil, fmt.Errorf("%w: no version of work %s to play", ErrNotFound, r.Work) // no file is present, or no version has the chosen tracks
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

// defaultVersion returns the version a play of a work plays when its
// request chooses neither a version nor a track: the version the user last
// played, while the work still has it, else the first in order. versions
// are the work's, in catalog.CompareVersions order.
func defaultVersion(versions []catalog.Version, last id.ID) []catalog.Version {
	if i := slices.IndexFunc(versions, func(v catalog.Version) bool { return v.ID == last }); i >= 0 {
		return versions[i : i+1]
	}
	return versions[:min(len(versions), 1)]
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
	src, audio, st, ok := s.buildSource(ctx, files[0], req.Selection, req.Prefs, req.Input.Target)
	if !ok {
		return nil, nil
	}
	c := &Plan{Work: req.Selection.Work, Version: v, Files: files, styled: st, Input: req.Input, CPU: req.CPU}
	c.Input.Source = src
	c.Decision = delivery.Decide(c.Input)
	if req.Selection.AudioTrack == nil && c.Decision.Delivery != delivery.File {
		c.playableAudio(audio)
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

func (s *Planner) buildSource(ctx context.Context, first catalog.File, r Selection, prefs Preferences, target delivery.Target) (delivery.Source, []delivery.SourceTrack, styled, bool) {
	src := delivery.Source{Container: first.Probe.Container, Ext: strings.ToLower(filepath.Ext(first.RelPath)), Bitrate: first.Probe.Bitrate}
	var audio []delivery.SourceTrack
	for _, t := range first.Tracks {
		mt := probed(t)
		switch {
		case mt.Kind == media.Video && !mt.AttachedPicture, mt.Kind == media.Audio:
			src.Tracks = append(src.Tracks, delivery.SourceTrack{ID: t.ID, Track: mt})
		}
		if mt.Kind == media.Audio {
			audio = append(audio, delivery.SourceTrack{ID: t.ID, Track: mt})
		}
	}
	if i := slices.IndexFunc(src.Tracks, func(t delivery.SourceTrack) bool { return t.Kind == media.Video }); i >= 0 {
		src.Video = &src.Tracks[i]
	}
	if r.AudioTrack != nil || len(audio) > 0 {
		var pick int
		if r.AudioTrack != nil {
			pick = slices.IndexFunc(audio, func(t delivery.SourceTrack) bool { return t.ID == *r.AudioTrack })
			if pick < 0 {
				return delivery.Source{}, nil, styled{}, false
			}
		} else {
			pick = pickAudio(audio, prefs)
		}
		src.Audio = &audio[pick]
		src.DefaultAudio = pick == defaultAudio(audio)
	}
	var subID id.ID
	if r.SubtitleTrack != nil {
		subID = *r.SubtitleTrack
	} else {
		subID = pickSubtitle(subtitlesOf(first), mediaTracks(src.Audio), prefs)
	}
	st := s.styledOf(ctx, first)
	for _, sub := range subtitleSources(first) {
		sub.Prepared = s.prepared(ctx, first, sub, st)
		src.Subtitles = append(src.Subtitles, sub)
	}
	if !subID.IsZero() {
		i := slices.IndexFunc(src.Subtitles, func(sub delivery.SubtitleSource) bool { return sub.Track == subID })
		if i < 0 {
			return delivery.Source{}, nil, styled{}, false
		}
		src.Subtitle = &src.Subtitles[i]
	}
	// Assume the container's keyframe index is usable until a stream
	// decision actually chooses to copy video. Remuxable is only consulted
	// in decideVideo for stream copies, so it cannot affect direct play or
	// an already-encoded decision; for those plays it stays true unchecked.
	if src.Video != nil && target == delivery.TargetStream {
		src.Remuxable = true
	}
	return src, audio, st, true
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
func (c *Plan) playableAudio(audio []delivery.SourceTrack) {
	in := c.Input
	a := in.Source.Audio
	if a == nil {
		return
	}
	lang, channels := media.BaseLanguage(a.Language), min(delivery.SourceChannels(a.Track), 6)
	def := defaultAudio(audio)
	var candidates []int
	for i, t := range audio {
		if t.ID != a.ID && !t.IsCommentary() && !t.IsDescription() && media.BaseLanguage(t.Language) == lang &&
			delivery.SourceChannels(t.Track) >= channels {
			candidates = append(candidates, i)
		}
	}
	slices.SortStableFunc(candidates, func(x, y int) int {
		return cmp.Or(delivery.SourceChannels(audio[y].Track)-delivery.SourceChannels(audio[x].Track), dolbyRank(audio[x].Codec)-dolbyRank(audio[y].Codec))
	})
	for _, i := range candidates {
		try := in
		try.Source.Audio, try.Source.DefaultAudio = &audio[i], i == def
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

// mediaTracks returns a selected track as probed, or nil for none.
func mediaTracks(t *delivery.SourceTrack) *media.Track {
	if t == nil {
		return nil
	}
	return &t.Track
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
	// A retry can lose the only encoder for a boosted stream.
	if c.Decision.Delivery == delivery.File {
		return transcode.Spec{}, &RefusedError{Err: ErrNotPlayable, Reason: delivery.RefuseTranscodeFailed}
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
