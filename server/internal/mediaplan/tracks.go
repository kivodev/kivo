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
	var a *media.Track
	if len(audio) > 0 {
		i := pickAudio(audio, p)
		out.Audio, a = audio[i].ID, &audio[i].Track
	}
	out.Subtitle = pickSubtitle(subs, a, p)
	return out
}

// pickAudio returns the index in audio of the track to play. It looks for
// the language of the series' last choice, then the preferred language.
// Within a language, a default-flagged track wins. If neither language is
// present, it returns the file's default track.
func pickAudio(audio []delivery.SourceTrack, p Preferences) int {
	var langs []string
	if p.choice != nil && p.choice.AudioLanguage != "" {
		langs = append(langs, p.choice.AudioLanguage)
	}
	if p.audio != "" {
		langs = append(langs, p.audio)
	}
	for _, l := range langs {
		best := -1
		for i, t := range audio {
			if media.BaseLanguage(t.Language) == l && (best < 0 || t.Default && !audio[best].Default) {
				best = i
			}
		}
		if best >= 0 {
			return best
		}
	}
	return defaultAudio(audio)
}

func defaultAudio(audio []delivery.SourceTrack) int {
	return max(slices.IndexFunc(audio, func(t delivery.SourceTrack) bool { return t.Default }), 0)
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
func pickSubtitle(subs []subTrack, audio *media.Track, p Preferences) id.ID {
	audioLang := ""
	if audio != nil {
		audioLang = media.BaseLanguage(audio.Language)
	}
	// first returns the first track in lang that ok accepts.
	first := func(lang string, ok func(subTrack) bool) id.ID {
		if i := slices.IndexFunc(subs, func(s subTrack) bool { return media.BaseLanguage(s.lang) == lang && ok(s) }); i >= 0 {
			return subs[i].id
		}
		return id.ID{}
	}
	full := func(s subTrack) bool { return !s.forced }
	forced := func(s subTrack) bool { return s.forced }

	if c := p.choice; c != nil && c.SubtitleKind != "" {
		switch c.SubtitleKind {
		case "off":
			return id.ID{}
		case "forced":
			if i := first(c.SubtitleLanguage, forced); !i.IsZero() {
				return i
			}
		case "sdh":
			if i := first(c.SubtitleLanguage, func(s subTrack) bool { return s.hi }); !i.IsZero() {
				return i
			}
			fallthrough
		default:
			if i := first(c.SubtitleLanguage, full); !i.IsZero() {
				return i
			}
		}
	}
	if p.mode == users.SubtitlesNone {
		return id.ID{}
	}
	if p.showsFull(audioLang) {
		if i := first(p.subtitle, full); !i.IsZero() {
			return i
		}
	}
	if audioLang == "" {
		// The audio's language is unknown, so use a forced track in the
		// subtitle language.
		return first(p.subtitle, forced)
	}
	return first(audioLang, forced)
}

// OffersSubtitle accepts a subtitle from the planned version or zero for off.
func (c *Plan) OffersSubtitle(track id.ID) bool {
	_, ok := subtitleTrack(c.Files[0], track)
	return ok || track.IsZero()
}

// OffersAudio reports whether the planned version has this audio track.
func (c *Plan) OffersAudio(track id.ID) bool {
	return slices.ContainsFunc(c.Files[0].Tracks, func(t catalog.Track) bool {
		return t.ID == track && media.TrackKind(t.Type) == media.Audio
	})
}
