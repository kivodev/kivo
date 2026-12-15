package mediaplan_test

import (
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/mmcdole/kivo/internal/catalog"
	"github.com/mmcdole/kivo/internal/fault"
	"github.com/mmcdole/kivo/internal/id"
	"github.com/mmcdole/kivo/internal/mediaplan"
	"github.com/mmcdole/kivo/internal/mediaplan/plantest"
	"github.com/mmcdole/kivo/internal/users"
)

func TestPreferredUsesTheTracksOnThePage(t *testing.T) {
	f := plantest.New(t, 0)
	m := f.Movie("Akira", "mkv", 8_000_000)
	f.Anime(m.File)
	viewer, err := f.Users.Viewer(t.Context(), f.Caller.User)
	if err != nil {
		t.Fatal(err)
	}
	detail := f.Detail(viewer, m.Work)
	want := mediaplan.Tracks{Audio: f.Stream(m.File, 1), Subtitle: f.Stream(m.File, 4)}

	// A scan between Detail and Preferred must not put IDs on the page
	// that aren't in its track list.
	f.ProbeWith(m.File, "mkv", time.Hour, 8_000_000)
	p, err := f.Planner().Preferred(t.Context(), viewer, detail)
	if err != nil {
		t.Fatal(err)
	}
	if p.Versions[m.Version] != want || p.RememberSeriesTracks || len(p.SavedSeriesTracks) != 0 {
		t.Fatalf("preferred tracks %+v, want %+v", p, want)
	}
}

func TestChooseTracksSetsTheSeriesChoice(t *testing.T) {
	ctx := t.Context()
	f := plantest.New(t, 0)
	planner := f.Planner()
	viewer, err := f.Users.Viewer(ctx, f.Caller.User)
	if err != nil {
		t.Fatal(err)
	}
	series, shows := f.Builder.Series("Cowboy Bebop"), f.FolderOf(catalog.Shows)
	e1, e2 := f.Builder.Episode(shows, series, 1, 1), f.Builder.Episode(shows, series, 1, 2)
	f.Anime(e1.File)
	f.Anime(e2.File)
	detail := f.Detail(viewer, e2.Work)
	choose := func(pick mediaplan.TrackPick) {
		t.Helper()
		if err := planner.ChooseTracks(ctx, viewer, e1.Work, pick); err != nil {
			t.Fatal(err)
		}
	}
	check := func(name string, audio, sub int, saved ...string) {
		t.Helper()
		p, err := planner.Preferred(ctx, viewer, detail)
		if err != nil {
			t.Fatal(err)
		}
		want := mediaplan.Tracks{Audio: f.Stream(e2.File, audio)}
		if sub >= 0 {
			want.Subtitle = f.Stream(e2.File, sub)
		}
		if p.Versions[e2.Version] != want || !p.RememberSeriesTracks || !slices.Equal(p.SavedSeriesTracks, saved) {
			t.Errorf("%s: got %+v, want %+v saved %v", name, p, want, saved)
		}
	}
	check("no choice", 1, 4)
	english, japanese, sdh, off := f.Stream(e1.File, 1), f.Stream(e1.File, 2), f.Stream(e1.File, 5), id.ID{}
	choose(mediaplan.TrackPick{Audio: &english})
	check("saved audio matches Automatic", 1, 4, "audio")
	// Playback starts with English before the episode page changes to Japanese.
	u, err := f.Users.User(ctx, viewer.User())
	if err != nil {
		t.Fatal(err)
	}
	prefs := planner.Preferences(ctx, u, e1.Work)
	file, err := f.Builder.Catalog.File(ctx, e1.File)
	if err != nil {
		t.Fatal(err)
	}
	plan := &mediaplan.Plan{Work: e1.Work, Files: []catalog.File{file}}
	choose(mediaplan.TrackPick{Audio: &japanese})
	check("audio also changes automatic subtitles", 2, -1, "audio")
	// The next episode lacks the saved audio. Its fallback is still automatic.
	tracks := detail.Versions[0].Tracks
	japaneseID := f.Stream(e2.File, 2)
	for i, track := range tracks {
		if track.ID == japaneseID {
			detail.Versions[0].Tracks = slices.Delete(slices.Clone(tracks), i, i+1)
			break
		}
	}
	check("unavailable saved audio falls back", 1, 4, "audio")
	detail.Versions[0].Tracks = tracks
	planner.RememberTracks(ctx, plan, prefs, mediaplan.TrackPick{Subtitle: &sdh})
	check("saving SDH from an older play preserves Japanese", 2, 5, "audio", "subtitle")
	choose(mediaplan.TrackPick{Subtitle: &off})
	check("off", 2, -1, "audio", "subtitle")
	choose(mediaplan.TrackPick{ForgetAudio: true})
	check("audio forgotten", 1, -1, "subtitle")
	choose(mediaplan.TrackPick{ForgetSubtitle: true})
	check("both forgotten", 1, 4)

	m := f.Builder.Movie(f.Folder, "Akira", 1988)
	f.Anime(m.File)
	other := f.Stream(m.File, 2)
	if err := planner.ChooseTracks(ctx, viewer, e1.Work, mediaplan.TrackPick{Audio: &other}); err == nil || !isKind(err, fault.Invalid) {
		t.Errorf("another file's track: %v", err)
	}
	if err := planner.ChooseTracks(ctx, viewer, m.Work, mediaplan.TrackPick{Audio: &other}); !errors.Is(err, mediaplan.ErrNotFound) {
		t.Errorf("a movie: %v", err)
	}
	if err := f.Users.EditPreferences(ctx, viewer, users.PreferencesChange{Playback: &users.PlaybackChange{RememberTracks: new(false)}}); err != nil {
		t.Fatal(err)
	}
	if err := planner.ChooseTracks(ctx, viewer, e1.Work, mediaplan.TrackPick{Audio: &japanese}); !errors.Is(err, mediaplan.ErrNotRemembered) {
		t.Errorf("not remembering: %v", err)
	}
}

// isKind reports whether err's first fault is of kind k.
func isKind(err error, k fault.Kind) bool {
	f, ok := fault.Of(err)
	return ok && f.Kind() == k
}
