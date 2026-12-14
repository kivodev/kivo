package mediaplan

import (
	"context"
	"slices"

	"github.com/mmcdole/kivo/internal/catalog"
	"github.com/mmcdole/kivo/internal/delivery"
	"github.com/mmcdole/kivo/internal/id"
	"github.com/mmcdole/kivo/internal/media"
	"github.com/mmcdole/kivo/internal/query"
	"github.com/mmcdole/kivo/internal/users"
	"github.com/mmcdole/kivo/internal/userstate"
)

// Preferences choose a play's tracks when the request doesn't. The series'
// last choice comes first, then the user's languages and subtitle mode,
// then the file's own default flags.
type Preferences struct {
	user     id.ID
	audio    string                 // the base of the preferred audio language; empty means the file's default track
	subtitle string                 // the base of the preferred subtitle language, or else of the metadata language
	mode     string                 // one of the users package's subtitle modes
	choice   *userstate.TrackChoice // the series' last choice, for an episode
	series   id.ID                  // zero unless the work is an episode and the user remembers choices
}

// Preferences returns a user's track preferences. For an episode, when the
// user remembers choices, it includes the series' last choice. Anything it
// can't read falls back to the file's defaults.
func (s *Planner) Preferences(ctx context.Context, user users.User, work id.ID) Preferences {
	p := Preferences{user: user.ID, subtitle: media.BaseLanguage(s.deps.Settings.Get().MetadataLanguage), mode: users.SubtitlesForced}
	pb := user.Playback
	p.audio, p.mode = media.BaseLanguage(pb.AudioLanguage), pb.SubtitleMode
	if pb.SubtitleLanguage != "" {
		p.subtitle = media.BaseLanguage(pb.SubtitleLanguage)
	}
	series, c, ok, err := s.deps.Userstate.SeriesChoice(ctx, user, work)
	p.series = series
	if err == nil && ok {
		p.choice = &c
	}
	return p
}

// showsFull reports whether the user's mode shows full subtitles in the
// subtitle language when the audio is in audioLang. The always mode does.
// The smart mode does when the audio is in a language other than the
// subtitle language.
func (p Preferences) showsFull(audioLang string) bool {
	switch p.mode {
	case users.SubtitlesAlways:
		return true
	case users.SubtitlesSmart:
		return audioLang != "" && audioLang != p.subtitle
	}
	return false
}

// Tracks are the audio and subtitle tracks a play starts with. A zero
// Audio means no audio, and a zero Subtitle means subtitles off.
type Tracks struct {
	Audio, Subtitle id.ID
}

// preferredTracks is the tracks a play of a file starts with when its
// request chooses none.
func preferredTracks(tracks []query.Track, p Preferences) Tracks {
	var audio []delivery.SourceTrack
	var subs []subTrack
	for _, t := range tracks {
		switch t.Media.Kind {
		case media.Audio:
			audio = append(audio, delivery.SourceTrack{ID: t.ID, Track: t.Media})
		case media.Subtitle:
			subs = append(subs, subTrack{id: t.ID, lang: t.Media.Language, forced: t.Media.Forced, hi: t.Media.HearingImpaired})
		}
	}
	var out Tracks
	a := pickAudio(audio, p)
	if a != nil {
		out.Audio = a.ID
	}
	out.Subtitle = pickSubtitle(subs, a, p)
	return out
}

// Prefer the series' last language, then the user's, then the file default.
func pickAudio(tracks []delivery.SourceTrack, p Preferences) *delivery.SourceTrack {
	if p.choice != nil && p.choice.AudioLanguage != "" {
		if a := audioIn(tracks, p.choice.AudioLanguage); a != nil {
			return a
		}
	}
	if p.audio != "" {
		if a := audioIn(tracks, p.audio); a != nil {
			return a
		}
	}
	return audioIn(tracks, "")
}

// audioIn returns the default audio track in a language, or the first
// matching track. An empty language matches all audio.
func audioIn(tracks []delivery.SourceTrack, lang string) *delivery.SourceTrack {
	var first *delivery.SourceTrack
	for i := range tracks {
		t := &tracks[i]
		if t.Kind != media.Audio || lang != "" && media.BaseLanguage(t.Language) != lang {
			continue
		}
		if t.Default {
			return t
		}
		if first == nil {
			first = t
		}
	}
	return first
}

// subTrack is one subtitle track a file offers, either embedded or a
// subtitle file of its own.
type subTrack struct {
	id         id.ID
	lang       string
	forced, hi bool
}

func (s subTrack) kind() string {
	switch {
	case s.forced:
		return "forced"
	case s.hi:
		return "sdh"
	}
	return "full"
}

func subtitlesOf(f catalog.File) []subTrack {
	var out []subTrack
	for _, t := range f.Tracks {
		if media.TrackKind(t.Type) == media.Subtitle {
			out = append(out, subTrack{id: t.ID, lang: t.Language, forced: t.Forced, hi: t.HearingImpaired})
		}
	}
	for _, x := range f.SubtitleFiles {
		out = append(out, subTrack{id: x.ID, lang: x.Language, forced: x.Forced, hi: x.HearingImpaired})
	}
	return out
}

func subtitleTrack(f catalog.File, track id.ID) (subTrack, bool) {
	subs := subtitlesOf(f)
	i := slices.IndexFunc(subs, func(s subTrack) bool { return s.id == track })
	if i < 0 {
		return subTrack{}, false
	}
	return subs[i], true
}

// pickSubtitle returns the subtitle track to show, or the zero ID for none.
// It follows the series' last choice, or the user's subtitle mode when
// the file has nothing in that choice's language.
// Every mode except none falls back to a forced track in the audio's
// language, for the parts spoken in another language. A file's default
// flag isn't trusted, because mkvmerge sets it on the first track of every
// kind.
func pickSubtitle(subs []subTrack, audio *delivery.SourceTrack, p Preferences) id.ID {
	audioLang := ""
	if audio != nil {
		audioLang = media.BaseLanguage(audio.Language)
	}
	if c := p.choice; c != nil && c.SubtitleKind != "" {
		if c.SubtitleKind == "off" {
			return id.ID{}
		}
		if track := findSubtitle(subs, c.SubtitleLanguage, c.SubtitleKind); !track.IsZero() {
			return track
		}
	}
	if p.mode == users.SubtitlesNone {
		return id.ID{}
	}
	if p.showsFull(audioLang) {
		if track := findSubtitle(subs, p.subtitle, "full"); !track.IsZero() {
			return track
		}
	}
	if audioLang == "" {
		audioLang = p.subtitle
	}
	return findSubtitle(subs, audioLang, "forced")
}

// A remembered SDH choice falls back to full subtitles in the same language.
func findSubtitle(subs []subTrack, lang, kind string) id.ID {
	var full id.ID
	for _, s := range subs {
		if media.BaseLanguage(s.lang) != lang {
			continue
		}
		switch {
		case kind == "forced":
			if s.forced {
				return s.id
			}
		case kind == "sdh" && s.hi:
			return s.id
		case !s.forced && full.IsZero():
			full = s.id
		}
	}
	return full
}

// OffersSubtitle accepts a subtitle from the planned version or zero for off.
func (c *Plan) OffersSubtitle(track id.ID) bool {
	return track.IsZero() || slices.ContainsFunc(c.input.Source.Subtitles, func(t delivery.SubtitleSource) bool { return t.Track == track })
}

// OffersAudio reports whether the planned version has this audio track.
func (c *Plan) OffersAudio(track id.ID) bool {
	return slices.ContainsFunc(c.Files[0].Tracks, func(t catalog.Track) bool {
		return t.ID == track && media.TrackKind(t.Type) == media.Audio
	})
}
