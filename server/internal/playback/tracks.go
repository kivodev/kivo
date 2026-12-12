package playback

import (
	"context"
	"log/slog"
	"slices"

	"github.com/mmcdole/kivo/internal/catalog"
	"github.com/mmcdole/kivo/internal/fault"
	"github.com/mmcdole/kivo/internal/id"
	"github.com/mmcdole/kivo/internal/media"
	"github.com/mmcdole/kivo/internal/mediaplan"
	"github.com/mmcdole/kivo/internal/users"
	"github.com/mmcdole/kivo/internal/userstate"
)

// chosen holds the tracks a client chose for a play. A field is nil when
// the client chose no track, and a zero subtitle means subtitles off.
type chosen struct {
	audio, subtitle *id.ID
}

// remember records an episode's chosen tracks as its series' last
// choice, so the next episode starts with the same languages.
func (s *Service) remember(ctx context.Context, pl *play, p mediaplan.Preferences, ch chosen) {
	if p.Series.IsZero() || ch.audio == nil && ch.subtitle == nil {
		return
	}
	var c userstate.TrackChoice
	if p.Choice != nil {
		c = *p.Choice
	}
	c = choiceWith(c, pl.Files[0], ch)
	if err := s.deps.Userstate.SetTrackChoice(ctx, pl.user, p.Series, c); err != nil {
		slog.WarnContext(ctx, "playback: remember track choice", "work", pl.Work, "err", err)
	}
}

// choiceWith returns c with the tracks chosen in ch, which are file f's,
// by language and kind. A part ch doesn't choose stays as c has it, and
// the zero subtitle turns subtitles off.
func choiceWith(c userstate.TrackChoice, f catalog.File, ch chosen) userstate.TrackChoice {
	if ch.audio != nil {
		if i := slices.IndexFunc(f.Tracks, func(t catalog.Track) bool { return t.ID == *ch.audio }); i >= 0 {
			c.AudioLanguage = media.BaseLanguage(f.Tracks[i].Language)
		}
	}
	if ch.subtitle != nil {
		c.SubtitleLanguage, c.SubtitleKind = "", "off"
		if lang, kind, ok := mediaplan.SubtitleChoice(f, *ch.subtitle); ok {
			c.SubtitleLanguage, c.SubtitleKind = lang, kind
		}
	}
	return c
}

// ErrNotRemembered means the user doesn't remember track choices, so a
// series has no choice to set.
var ErrNotRemembered = fault.New(fault.Conflict, "track choices aren't remembered")

var errUnknownTrack = fault.New(fault.Invalid, "not a track of the work's versions")

// TrackPick is the tracks a user picks on an episode's page for its
// series. A nil track leaves that part of the series' choice as it is,
// and the zero subtitle is off. Forget clears a part, so plays go back to
// the user's preferences for it.
type TrackPick struct {
	Audio, Subtitle             *id.ID
	ForgetAudio, ForgetSubtitle bool
}

// ChooseTracks sets the viewer's choice for the series of an episode,
// which every episode's play then starts with. The tracks must be in one
// of the episode's versions. It's mediaplan.ErrNotFound for a work that isn't an
// episode the viewer can see, and ErrNotRemembered when the user doesn't
// remember choices.
func (s *Service) ChooseTracks(ctx context.Context, v users.Viewer, work id.ID, pick TrackPick) error {
	if err := s.deps.Catalog.Visible(ctx, v, work); err != nil {
		return err
	}
	u, err := s.deps.Users.User(ctx, v.User())
	if err != nil {
		return err
	}
	if !u.Playback.RememberTracks {
		return ErrNotRemembered
	}
	series, c, _, err := s.deps.Userstate.SeriesChoice(ctx, u, work)
	if err != nil {
		return err
	}
	if series.IsZero() {
		return mediaplan.ErrNotFound
	}
	parts, err := s.firstParts(ctx, work)
	if err != nil {
		return err
	}
	files := make([]catalog.File, len(parts))
	for i, p := range parts {
		files[i] = p.file
	}
	if c, err = picked(c, files, pick); err != nil {
		return err
	}
	return s.deps.Userstate.SetTrackChoice(ctx, u.ID, series, c)
}

// picked returns c with pick applied, its tracks being in one of files.
func picked(c userstate.TrackChoice, files []catalog.File, pick TrackPick) (userstate.TrackChoice, error) {
	if pick.ForgetAudio {
		c.AudioLanguage = ""
	}
	if pick.ForgetSubtitle {
		c.SubtitleLanguage, c.SubtitleKind = "", ""
	}
	if a := pick.Audio; a != nil {
		i := slices.IndexFunc(files, func(f catalog.File) bool {
			return slices.ContainsFunc(f.Tracks, func(t catalog.Track) bool { return t.ID == *a && media.TrackKind(t.Type) == media.Audio })
		})
		if i < 0 {
			return c, fault.About(errUnknownTrack, fault.Field{Name: "/audioTrackId", Code: "invalid"})
		}
		c = choiceWith(c, files[i], chosen{audio: a})
	}
	if sub := pick.Subtitle; sub != nil {
		var f catalog.File // off needs no file
		if !sub.IsZero() {
			i := slices.IndexFunc(files, func(f catalog.File) bool { _, _, ok := mediaplan.SubtitleChoice(f, *sub); return ok })
			if i < 0 {
				return c, fault.About(errUnknownTrack, fault.Field{Name: "/subtitleTrackId", Code: "invalid"})
			}
			f = files[i]
		}
		c = choiceWith(c, f, chosen{subtitle: sub})
	}
	return c, nil
}

type versionFile struct {
	version id.ID
	file    catalog.File
}

// firstParts returns the first part's file of each of a work's versions,
// which hold the tracks its plays choose from.
func (s *Service) firstParts(ctx context.Context, work id.ID) ([]versionFile, error) {
	versions, err := s.deps.Catalog.VersionsOf(ctx, work)
	if err != nil {
		return nil, err
	}
	var out []versionFile
	for _, ver := range versions {
		if len(ver.Parts) == 0 {
			continue
		}
		f, err := s.deps.Catalog.File(ctx, ver.Parts[0])
		if err != nil {
			return nil, err
		}
		out = append(out, versionFile{version: ver.ID, file: f})
	}
	return out, nil
}

// Preferred is how a user's plays of a work start when their requests
// choose no tracks.
type Preferred struct {
	Versions map[id.ID]mediaplan.Tracks // keyed by version
	// Defaults is what Versions would be without the series' choice: the
	// user's preferences and the file's own flags.
	Defaults map[id.ID]mediaplan.Tracks
	// Remembers reports whether choosing tracks for the work remembers
	// them for its series. That's true for an episode when the user
	// remembers choices.
	Remembers bool
	// Remembered reports whether the series has a choice now.
	Remembered bool
}

// Preferred returns the tracks that the viewer's play of each of a work's
// versions starts with when the request chooses none. They come from the
// user's preferences and, for an episode, the series' last choice.
func (s *Service) Preferred(ctx context.Context, v users.Viewer, work id.ID) (Preferred, error) {
	u, err := s.deps.Users.User(ctx, v.User())
	if err != nil {
		return Preferred{}, err
	}
	p := s.deps.Planner.Preferences(ctx, u, work)
	parts, err := s.firstParts(ctx, work)
	if err != nil {
		return Preferred{}, err
	}
	out := Preferred{Versions: map[id.ID]mediaplan.Tracks{}, Defaults: map[id.ID]mediaplan.Tracks{}, Remembers: !p.Series.IsZero(), Remembered: p.Choice != nil}
	defaults := p
	defaults.Choice = nil
	for _, vf := range parts {
		out.Versions[vf.version], out.Defaults[vf.version] = mediaplan.PreferredTracks(vf.file, p), mediaplan.PreferredTracks(vf.file, defaults)
	}
	return out, nil
}

// offersSubtitle reports whether a subtitle track is one the play's
// version offers, or the zero ID for off.
func (pl *play) offersSubtitle(track id.ID) bool {
	_, _, ok := mediaplan.SubtitleChoice(pl.Files[0], track)
	return ok || track.IsZero()
}

// offersAudio reports whether an audio track is one the play's version
// offers.
func (pl *play) offersAudio(track id.ID) bool {
	return slices.ContainsFunc(pl.Files[0].Tracks, func(t catalog.Track) bool {
		return t.ID == track && media.TrackKind(t.Type) == media.Audio
	})
}
