package playback

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"strings"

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

// planner resolves versions and tracks for plays and downloads. It reads
// the available media and encoder capabilities without starting a job.
type planner struct {
	catalog    *catalog.Catalog
	state      *userstate.Service
	settings   *config.Store
	subtitles  *subtitles.Service
	transcoder *transcode.Transcoder
	devices    Accelerators
}

// Selection identifies the requested media. A zero Version lets the planner
// choose a version that contains the tracks. An omitted track follows
// preferences. A non-nil zero subtitle ID explicitly turns subtitles off.
type Selection struct {
	Work, Version             id.ID
	AudioTrack, SubtitleTrack *id.ID
}

type planRequest struct {
	user      id.ID
	selection Selection
	prefs     trackPrefs
	input     delivery.Input // delivery constraints, before loading the source and encoders
	cpu       bool           // the previous play failed on an accelerator
}

// A plan binds a version and its files to a delivery decision. Keep the
// input so the decision can be recalculated if an encoder fails.
type plan struct {
	work     id.ID
	version  catalog.Version
	files    []catalog.File
	input    delivery.Input
	decision delivery.Decision
	styled   styled // the first part's styled subtitles, as last looked up
	// cpu means the video transcode runs on the CPU, because an
	// accelerator failed it or failed the play it replaces.
	cpu bool
	// keyframes holds the file's keyframes, where a remux cuts it, read
	// when the plan was made. It's nil when the file can't be remuxed
	// or the plan wasn't made for a stream.
	keyframes []media.Keyframe
}

// plan picks the version and decides it from the stored probe results.
// Starting a play never runs ffprobe, and a file replaced since its last
// probe is decided again. A version that doesn't belong to the work
// returns ErrNotFound. A request that names no version plays the version
// its chosen track belongs to, or with no track chosen, the work's default
// version (see defaultVersion).
func (s *planner) plan(ctx context.Context, req planRequest) (*plan, error) {
	req.input.Encoders = s.encoders(req.cpu)
	r := req.selection
	versions, err := s.catalog.VersionsOf(ctx, r.Work)
	if err != nil {
		return nil, err
	}
	switch {
	case !r.Version.IsZero():
		versions = slices.DeleteFunc(versions, func(ver catalog.Version) bool { return ver.ID != r.Version })
	case r.AudioTrack == nil && (r.SubtitleTrack == nil || r.SubtitleTrack.IsZero()):
		last, err := s.state.LastVersion(ctx, req.user, r.Work)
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
		if !c.decision.Playable {
			return nil, &RefusedError{Err: ErrNotPlayable, Reason: c.decision.Refusal, Unmet: c.decision.Unmet}
		}
		return c, nil
	}
	return nil, fmt.Errorf("%w: no version of work %s to play", ErrNotFound, r.Work) // no file is present, or no version has the chosen tracks
}

// visible reports whether a viewer may see a work.
func (s *planner) visible(ctx context.Context, v users.Viewer, work id.ID) (bool, error) {
	err := s.catalog.Visible(ctx, v, work)
	if errors.Is(err, catalog.ErrNotFound) {
		return false, nil
	}
	return err == nil, err
}

// selectedSubtitle is the subtitle track the plan selected, or the zero
// ID for none.
func (c *plan) selectedSubtitle() id.ID {
	if sub := c.input.Source.Subtitle; sub != nil {
		return sub.Track
	}
	return id.ID{}
}

// selectedAudio is the audio track the plan selected, or the zero ID for
// none.
func (c *plan) selectedAudio() id.ID {
	if a := c.input.Source.Audio; a != nil {
		return a.ID
	}
	return id.ID{}
}

// accelerator is the accelerator encoding the plan's video. It's empty
// when the video isn't encoded on an accelerator.
func (c *plan) accelerator() media.Accelerator {
	if v, ok := c.decision.Selected(media.Video); ok && v.Transcoded() {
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
func (s *planner) decideVersion(ctx context.Context, v catalog.Version, req planRequest) (*plan, error) {
	files, ok, err := s.loadVersionFiles(ctx, v)
	if err != nil || !ok {
		return nil, err
	}
	src, audio, st, ok := s.buildSource(ctx, files[0], req.selection, req.prefs, req.input.Target)
	if !ok {
		return nil, nil
	}
	c := &plan{work: req.selection.Work, version: v, files: files, styled: st, input: req.input, cpu: req.cpu}
	c.input.Source = src
	c.decision = delivery.Decide(c.input)
	if req.selection.AudioTrack == nil && c.decision.Delivery != delivery.File {
		c.playableAudio(audio)
	}
	if c.copiesVideoStream() {
		f := c.files[0]
		c.keyframes = s.transcoder.RemuxKeyframes(ctx, transcode.FileRef{ID: f.ID, Path: f.Path(), Duration: f.Probe.Duration})
		if c.keyframes == nil {
			c.input.Source.Remuxable = false
			c.decision = delivery.Decide(c.input)
		}
	}
	return c, nil
}

func (s *planner) loadVersionFiles(ctx context.Context, v catalog.Version) ([]catalog.File, bool, error) {
	files := make([]catalog.File, 0, len(v.Parts))
	for _, part := range v.Parts {
		f, err := s.catalog.File(ctx, part)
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

func (s *planner) buildSource(ctx context.Context, first catalog.File, r Selection, prefs trackPrefs, target delivery.Target) (delivery.Source, []delivery.SourceTrack, styled, bool) {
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
		subID = pickSubtitle(first, mediaTracks(src.Audio), prefs)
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
func (c *plan) copiesVideoStream() bool {
	if c.decision.Delivery != delivery.Stream {
		return false
	}
	v, ok := c.decision.Selected(media.Video)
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
func (c *plan) playableAudio(audio []delivery.SourceTrack) {
	in := c.input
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
			c.input, c.decision = try, d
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

// redecide updates a plan for the encoders available now.
func (s *planner) redecide(c *plan) {
	c.input.Encoders = s.encoders(c.cpu)
	c.decision = delivery.Decide(c.input)
}

// spec builds a play's or a download's transcode from its decision. The
// spec has the file, the video (copied or encoded on the chosen
// accelerator), and the audio. It may also have a subtitle to burn in, or
// one to carry in the stream or, for a download, in the file. A download
// also carries its other text tracks in the file.
func (s *planner) spec(ctx context.Context, c *plan) (transcode.Spec, error) {
	f := c.files[0]
	spec := transcode.Spec{
		File: transcode.FileRef{ID: f.ID, Path: f.Path(), Duration: f.Probe.Duration, Start: f.Probe.Start, Bitrate: f.Probe.Bitrate, Keyframes: c.keyframes},
	}
	if t, ok := c.decision.Selected(media.Subtitle); ok && t.Delivery == delivery.Burn {
		ref, fonts, err := s.burnIn(ctx, c, t)
		if err != nil {
			return spec, err
		}
		spec.BurnIn, spec.Fonts = ref, fonts
	}
	spec.Text = s.textTracks(ctx, c)
	if t, ok := c.decision.Selected(media.Video); ok {
		if t.Transcoded() {
			spec.Accelerator = t.Accelerator
		}
		spec.Source, spec.VideoTrack, spec.Video = c.input.Source.Video.Track, t.Index, *t.Video
	}
	if audio, ok := c.decision.Selected(media.Audio); ok {
		out := media.AudioOut{Track: audio.Index, Out: *audio.Audio}
		if src := c.input.Source.Audio; src != nil {
			out.Source, out.SourceChannels, out.Language = src.Codec, src.Channels, src.Language
			spec.AudioTitle = cmp.Or(src.Title, src.Language)
		}
		spec.Audio = []media.AudioOut{out}
	}
	spec.MuxedAudio = c.input.Caps.Stream.MuxedAudio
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
