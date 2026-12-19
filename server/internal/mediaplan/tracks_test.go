package mediaplan

import (
	"testing"

	"github.com/mmcdole/kivo/internal/catalog"
	"github.com/mmcdole/kivo/internal/delivery"
	"github.com/mmcdole/kivo/internal/id"
	"github.com/mmcdole/kivo/internal/media"
	"github.com/mmcdole/kivo/internal/query"
	"github.com/mmcdole/kivo/internal/users"
	"github.com/mmcdole/kivo/internal/userstate"
)

// An undetermined tag isn't a language, so it's never English and never a
// match.
func TestUndeterminedLanguagesAreUnknown(t *testing.T) {
	for _, tag := range []string{"und", "mul", "zxx"} {
		tracks := []delivery.SourceTrack{
			{Track: media.Track{Kind: media.Video, Language: "eng", Default: true}},
			{Track: media.Track{Kind: media.Audio, Language: tag, Default: true}},
			{Track: media.Track{Kind: media.Audio, Language: "eng"}},
		}
		if got := pickAudio(tracks, Preferences{audio: "en"}); got != &tracks[2] {
			t.Errorf("%s: English audio picked %+v, want the eng track", tag, got)
		}

		// Smart mode with French subtitles. Audio in an unknown language
		// isn't known to be foreign, so only French forced subtitles show.
		full, forced := id.New(), id.New()
		f := catalog.File{Tracks: []catalog.Track{
			{ID: id.New(), Type: "subtitle", Language: "eng", Forced: true},
			{ID: full, Type: "subtitle", Language: "fra"},
			{ID: forced, Type: "subtitle", Language: "fra", Forced: true},
		}}
		p := Preferences{subtitle: "fr", mode: users.SubtitlesSmart}
		if got := pickSubtitle(subtitlesOf(f), &tracks[1], p); got != forced {
			t.Errorf("%s audio: subtitles %v, want the French forced track %v", tag, got, forced)
		}
	}
}

// dualAudio is an anime release with an English dub and the Japanese
// original, English signs as a forced track, and full English subtitles.
// The audio track named by def is flagged default.
func dualAudio(def string) (f []query.Track, eng, jpn, signs, full id.ID) {
	eng, jpn, signs, full = id.New(), id.New(), id.New(), id.New()
	f = []query.Track{
		{ID: id.New(), Media: media.Track{Kind: media.Video}},
		{ID: eng, Media: media.Track{Kind: media.Audio, Language: "eng", Default: def == "eng"}},
		{ID: jpn, Media: media.Track{Kind: media.Audio, Language: "jpn", Default: def == "jpn"}},
		{ID: signs, Media: media.Track{Kind: media.Subtitle, Language: "eng", Forced: true}},
		{ID: full, Source: "external", Media: media.Track{Kind: media.Subtitle, Language: "eng"}},
	}
	return f, eng, jpn, signs, full
}

// A user with no audio language hears the file's default track, whatever
// the work's original language. A preferred language that the file has
// wins.
func TestDualAudioWithNoPreferencePlaysTheDefaultTrack(t *testing.T) {
	dub, eng, jpn, signs, full := dualAudio("eng")
	orig, _, origJpn, _, origFull := dualAudio("jpn")
	tests := []struct {
		name                string
		f                   []query.Track
		p                   Preferences
		wantAudio, wantSubs id.ID
	}{
		{"dub default, forced mode", dub, Preferences{subtitle: "en", mode: users.SubtitlesForced}, eng, signs},
		{"series audio changes smart subtitles", dub, Preferences{subtitle: "en", mode: users.SubtitlesSmart, choice: &userstate.TrackChoice{AudioLanguage: "ja"}}, jpn, full},
		{"dub default, smart mode", dub, Preferences{subtitle: "en", mode: users.SubtitlesSmart}, eng, signs},
		{"dub default, always", dub, Preferences{subtitle: "en", mode: users.SubtitlesAlways}, eng, full},
		{"dub default, never subtitles", dub, Preferences{subtitle: "en", mode: users.SubtitlesNone}, eng, id.ID{}},
		{"dub default, Japanese preferred", dub, Preferences{audio: "ja", subtitle: "en", mode: users.SubtitlesSmart}, jpn, full},
		{"original default, smart mode", orig, Preferences{subtitle: "en", mode: users.SubtitlesSmart}, origJpn, origFull},
	}
	for _, tt := range tests {
		got := preferredTracks(tt.f, tt.p)
		if got.Audio != tt.wantAudio || got.Subtitle != tt.wantSubs {
			t.Errorf("%s: audio %v subtitle %v, want %v and %v", tt.name, got.Audio, got.Subtitle, tt.wantAudio, tt.wantSubs)
		}
	}
}

// A series' last subtitle choice in a language the episode lacks falls
// back to the user's subtitle mode, as the audio falls back to the
// preferred language. A choice of off stays off.
func TestASeriesChoiceTheEpisodeLacksFallsBackToTheMode(t *testing.T) {
	f, eng, _, _, full := dualAudio("eng")
	spanish := &userstate.TrackChoice{AudioLanguage: "es", SubtitleLanguage: "es", SubtitleKind: "full"}
	got := preferredTracks(f, Preferences{audio: "en", subtitle: "en", mode: users.SubtitlesAlways, choice: spanish})
	if got.Audio != eng || got.Subtitle != full {
		t.Errorf("audio %v subtitle %v, want the English %v and %v", got.Audio, got.Subtitle, eng, full)
	}
	off := &userstate.TrackChoice{SubtitleKind: "off"}
	if got := preferredTracks(f, Preferences{subtitle: "en", mode: users.SubtitlesAlways, choice: off}); !got.Subtitle.IsZero() {
		t.Errorf("a choice of off shows %v", got.Subtitle)
	}
}
