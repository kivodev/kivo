package mediaplan

import (
	"context"
	"log/slog"

	"github.com/mmcdole/kivo/internal/catalog"
	"github.com/mmcdole/kivo/internal/fault"
	"github.com/mmcdole/kivo/internal/id"
	"github.com/mmcdole/kivo/internal/media"
	"github.com/mmcdole/kivo/internal/query"
	"github.com/mmcdole/kivo/internal/users"
	"github.com/mmcdole/kivo/internal/userstate"
)

// RememberSwitch reloads preferences because the viewer may have changed
// the other track or disabled remembering since the play started.
func (s *Planner) RememberSwitch(ctx context.Context, plan *Plan, user id.ID, pick TrackPick) {
	u, err := s.deps.Users.User(ctx, user)
	if err != nil {
		slog.WarnContext(ctx, "playback: remember track choice", "work", plan.Work, "err", err)
		return
	}
	s.RememberTracks(ctx, plan, s.Preferences(ctx, u, plan.Work), pick)
}

// RememberTracks saves a viewer's explicit choices from a play. A failed
// write must not interrupt the play.
func (s *Planner) RememberTracks(ctx context.Context, plan *Plan, prefs Preferences, pick TrackPick) {
	if prefs.series.IsZero() || pick == (TrackPick{}) {
		return
	}
	var c userstate.TrackChoice
	if prefs.choice != nil {
		c = *prefs.choice
	}
	c, err := picked(c, plan.Files[:1], pick)
	if err == nil {
		err = s.deps.Userstate.SetTrackChoice(ctx, prefs.user, prefs.series, c)
	}
	if err != nil {
		slog.WarnContext(ctx, "playback: remember track choice", "work", plan.Work, "err", err)
	}
}

// ErrNotRemembered means the user doesn't remember track choices, so a
// series has no choice to set.
var ErrNotRemembered = fault.New(fault.Conflict, "track choices aren't remembered")

var errUnknownTrack = fault.New(fault.Invalid, "not a track of the work's versions")

// TrackPick holds changes to a series' tracks. Nil leaves a track alone,
// a zero subtitle turns subtitles off, and Forget restores the user's defaults.
type TrackPick struct {
	Audio, Subtitle             *id.ID
	ForgetAudio, ForgetSubtitle bool
}

// ChooseTracks sets the viewer's choice for the series of an episode,
// which every episode's play then starts with. The tracks must be in one
// of the episode's versions. It's ErrNotFound for a work that isn't an
// episode the viewer can see, and ErrNotRemembered when the user doesn't
// remember choices.
func (s *Planner) ChooseTracks(ctx context.Context, v users.Viewer, work id.ID, pick TrackPick) error {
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
		return ErrNotFound
	}
	parts, err := s.firstParts(ctx, work)
	if err != nil {
		return err
	}
	if c, err = picked(c, parts, pick); err != nil {
		return err
	}
	return s.deps.Userstate.SetTrackChoice(ctx, u.ID, series, c)
}

// picked applies only the fields the viewer changed. Audio and subtitles
// can come from different versions of an episode.
func picked(c userstate.TrackChoice, parts []catalog.File, pick TrackPick) (userstate.TrackChoice, error) {
	if pick.ForgetAudio {
		c.AudioLanguage = ""
	}
	if pick.ForgetSubtitle {
		c.SubtitleLanguage, c.SubtitleKind = "", ""
	}
	if a := pick.Audio; a != nil {
		lang, ok := audioLanguage(parts, *a)
		if !ok {
			return c, fault.About(errUnknownTrack, fault.Field{Name: "/audioTrackId", Code: "invalid"})
		}
		c.AudioLanguage = lang
	}
	if sub := pick.Subtitle; sub != nil {
		lang, kind, ok := subtitleChoice(parts, *sub)
		if !ok {
			return c, fault.About(errUnknownTrack, fault.Field{Name: "/subtitleTrackId", Code: "invalid"})
		}
		c.SubtitleLanguage, c.SubtitleKind = lang, kind
	}
	return c, nil
}

func audioLanguage(parts []catalog.File, track id.ID) (string, bool) {
	for _, part := range parts {
		for _, t := range part.Tracks {
			if t.ID == track && media.TrackKind(t.Type) == media.Audio {
				return media.BaseLanguage(t.Language), true
			}
		}
	}
	return "", false
}

func subtitleChoice(parts []catalog.File, track id.ID) (language, kind string, ok bool) {
	if track.IsZero() {
		return "", "off", true
	}
	for _, part := range parts {
		if sub, ok := subtitleTrack(part, track); ok {
			return media.BaseLanguage(sub.lang), sub.kind(), true
		}
	}
	return "", "", false
}

// firstParts returns the first part's file of each of a work's versions,
// which hold the tracks its plays choose from.
func (s *Planner) firstParts(ctx context.Context, work id.ID) ([]catalog.File, error) {
	versions, err := s.deps.Catalog.VersionsOf(ctx, work)
	if err != nil {
		return nil, err
	}
	var out []catalog.File
	for _, ver := range versions {
		if len(ver.Parts) == 0 {
			continue
		}
		f, err := s.deps.Catalog.File(ctx, ver.Parts[0])
		if err != nil {
			return nil, err
		}
		out = append(out, f)
	}
	return out, nil
}

// Preferred is how a user's plays of a work start when their requests
// choose no tracks.
type Preferred struct {
	Versions            map[id.ID]Tracks
	CanSaveSeriesTracks bool
	SavedSeriesTracks   []string
}

// Preferred chooses the starting tracks for the versions visible on the
// viewer's work page, using the first-part tracks already loaded by Detail.
func (s *Planner) Preferred(ctx context.Context, v users.Viewer, detail *query.WorkDetail) (Preferred, error) {
	u, err := s.deps.Users.User(ctx, v.User())
	if err != nil {
		return Preferred{}, err
	}
	p := s.Preferences(ctx, u, detail.Summary.ID)
	out := Preferred{
		Versions:            make(map[id.ID]Tracks, len(detail.Versions)),
		CanSaveSeriesTracks: !p.series.IsZero(),
		SavedSeriesTracks:   []string{},
	}
	// A preference survives even when an episode lacks the matching track.
	if c := p.choice; c != nil {
		if c.AudioLanguage != "" {
			out.SavedSeriesTracks = append(out.SavedSeriesTracks, "audio")
		}
		if c.SubtitleKind != "" {
			out.SavedSeriesTracks = append(out.SavedSeriesTracks, "subtitle")
		}
	}
	for _, version := range detail.Versions {
		out.Versions[version.ID] = preferredTracks(version.Tracks, p)
	}
	return out, nil
}
