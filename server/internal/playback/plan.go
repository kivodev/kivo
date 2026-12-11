// The planner, which chooses a play's version and tracks and plans its delivery.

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
	"github.com/mmcdole/kivo/internal/delivery"
	"github.com/mmcdole/kivo/internal/id"
	"github.com/mmcdole/kivo/internal/media"
	"github.com/mmcdole/kivo/internal/transcode"
	"github.com/mmcdole/kivo/internal/users"
)

// planner plans a play and a download the same way. It chooses a work's
// version and tracks, decides how each is delivered, chooses the encoder,
// builds the transcode, and reads which subtitles are prepared. It holds
// no play and no download. Service and Downloads share one.
type planner struct {
	deps Deps
}

// visible reports whether a viewer may see a work.
func (s *planner) visible(ctx context.Context, v users.Viewer, work id.ID) (bool, error) {
	err := s.deps.Catalog.Visible(ctx, v, work)
	if errors.Is(err, catalog.ErrNotFound) {
		return false, nil
	}
	return err == nil, err
}

// choice is a version of a work that was chosen and decided, for a play
// or a download. It holds the files, the decision and the input it was
// decided from, and what the transcode needs.
type choice struct {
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
	// when the choice was decided. It's nil when the file can't be remuxed
	// or the choice wasn't decided for a stream.
	keyframes []media.Keyframe
}

// selectedSubtitle is the subtitle track the choice selected, or the zero
// ID for none.
func (c *choice) selectedSubtitle() id.ID {
	if sub := c.input.Source.Subtitle; sub != nil {
		return sub.Track
	}
	return id.ID{}
}

// selectedAudio is the audio track the choice selected, or the zero ID for
// none.
func (c *choice) selectedAudio() id.ID {
	if a := c.input.Source.Audio; a != nil {
		return a.ID
	}
	return id.ID{}
}

// accelerator is the accelerator encoding the choice's video. It's empty
// when the video isn't encoded on an accelerator.
func (c *choice) accelerator() media.Accelerator {
	if v, ok := c.decision.Selected(media.Video); ok && v.Transcoded() {
		return v.Accelerator
	}
	return ""
}

// choose picks the version and decides it from the stored probe results.
// Starting a play never runs ffprobe, and a file replaced since its last
// probe is decided again. A version that doesn't belong to the work
// returns ErrNotFound. A request that names no version plays the version
// its chosen track belongs to, or with no track chosen, the work's default
// version (see defaultVersion).
func (s *planner) choose(ctx context.Context, user id.ID, r StartRequest, prefs trackPrefs, base delivery.Input) (choice, error) {
	versions, err := s.deps.Catalog.VersionsOf(ctx, r.Work)
	if err != nil {
		return choice{}, err
	}
	switch {
	case !r.Version.IsZero():
		versions = slices.DeleteFunc(versions, func(ver catalog.Version) bool { return ver.ID != r.Version })
	case r.AudioTrack == nil && (r.SubtitleTrack == nil || r.SubtitleTrack.IsZero()):
		last, err := s.deps.Userstate.LastVersion(ctx, user, r.Work)
		if err != nil {
			return choice{}, err
		}
		versions = defaultVersion(versions, last)
	}
	for _, ver := range versions {
		c, err := s.decideVersion(ctx, ver, r, prefs, base)
		if err != nil {
			return choice{}, err
		}
		if c == nil {
			continue
		}
		if !c.decision.Playable {
			return choice{}, &RefusedError{Err: ErrNotPlayable, Reason: c.decision.Refusal, Unmet: c.decision.Unmet}
		}
		return *c, nil
	}
	return choice{}, fmt.Errorf("%w: no version of work %s to play", ErrNotFound, r.Work) // no file is present, or no version has the chosen tracks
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
func (s *planner) decideVersion(ctx context.Context, v catalog.Version, r StartRequest, prefs trackPrefs, base delivery.Input) (*choice, error) {
	files, ok, err := s.loadVersionFiles(ctx, v)
	if err != nil || !ok {
		return nil, err
	}
	src, audio, st, ok := s.buildSource(ctx, files[0], r, prefs, base.Target)
	if !ok {
		return nil, nil
	}
	c := &choice{work: r.Work, version: v, files: files, styled: st, input: base}
	c.input.Source = src
	c.decision = delivery.Decide(c.input)
	if r.AudioTrack == nil && c.decision.Delivery != delivery.File {
		c.playableAudio(audio)
	}
	if c.copiesVideoStream() {
		f := c.files[0]
		c.keyframes = s.deps.Transcoder.RemuxKeyframes(ctx, transcode.FileRef{ID: f.ID, Path: f.Path(), Duration: f.Probe.Duration})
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

func (s *planner) buildSource(ctx context.Context, first catalog.File, r StartRequest, prefs trackPrefs, target delivery.Target) (delivery.Source, []delivery.SourceTrack, styled, bool) {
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
	if r.AudioTrack != nil && !slices.ContainsFunc(audio, func(t delivery.SourceTrack) bool { return t.ID == *r.AudioTrack }) {
		return delivery.Source{}, nil, styled{}, false
	}
	if len(audio) > 0 {
		tracks := make([]media.Track, len(audio))
		for i, a := range audio {
			tracks[i] = a.Track
		}
		pick := pickAudio(tracks, prefs)
		if r.AudioTrack != nil {
			pick = slices.IndexFunc(audio, func(t delivery.SourceTrack) bool { return t.ID == *r.AudioTrack })
		}
		src.Audio = &audio[pick]
		def := slices.IndexFunc(tracks, func(t media.Track) bool { return t.Default })
		src.DefaultAudio = pick == max(def, 0)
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
func (c *choice) copiesVideoStream() bool {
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
func (c *choice) playableAudio(audio []delivery.SourceTrack) {
	in := c.input
	a := in.Source.Audio
	if a == nil {
		return
	}
	lang, channels := media.BaseLanguage(a.Language), min(delivery.SourceChannels(a.Track), 6)
	def := max(slices.IndexFunc(audio, func(t delivery.SourceTrack) bool { return t.Default }), 0)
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

// transcodeWithFallback runs a play's or a download's transcode. If the
// accelerator is busy or fails as the job starts, the failure is recorded,
// the choice is decided again for the CPU, and the job runs again. The
// reason goes on the decision's video track. A choice whose codec no
// accelerator encodes any more is decided again before it runs.
func (s *planner) transcodeWithFallback(ctx context.Context, c *choice, run func(transcode.Spec) error) error {
	// try chooses the encoder for the video, if it transcodes video, and
	// runs the transcode the decision describes.
	try := func() error {
		if !s.chooseAccelerator(c) {
			s.redecide(c) // the decided codec's accelerator is gone
			s.chooseAccelerator(c)
		}
		spec, err := s.spec(ctx, c)
		if err != nil {
			return err
		}
		return run(spec)
	}
	err := try()
	if !errors.Is(err, transcode.ErrAcceleratorFailed) {
		return err
	}
	// The retry's chooseAccelerator clears the accelerator, so it's read first.
	s.acceleratorFailed(c, c.accelerator(), err)
	c.cpu = true
	s.redecide(c)
	return try()
}

// redecide decides a choice again for the encoders it may use now.
func (s *planner) redecide(c *choice) {
	c.input.Encoders = s.encoders(c.cpu)
	c.decision = delivery.Decide(c.input)
}

// spec builds a play's or a download's transcode from its decision. The
// spec has the file, the video (copied or encoded on the chosen
// accelerator), and the audio. It may also have a subtitle to burn in, or
// one to carry in the stream or, for a download, in the file. A download
// also carries its other text tracks in the file.
func (s *planner) spec(ctx context.Context, c *choice) (transcode.Spec, error) {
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
