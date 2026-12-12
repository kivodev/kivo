package mediaplan_test

import (
	"errors"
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
	if p.Versions[m.Version] != want || p.Defaults[m.Version] != want {
		t.Fatalf("preferred and default tracks %+v, want %+v", p, want)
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
	// next returns the second episode's preferred and default tracks as
	// stream indexes (-1 for none), and whether its series has a choice.
	next := func() (audio, sub, defAudio, defSub int, remembered bool) {
		t.Helper()
		p, err := planner.Preferred(ctx, viewer, detail)
		if err != nil {
			t.Fatal(err)
		}
		index := func(track id.ID) int {
			for i := range 6 {
				if f.Stream(e2.File, i) == track {
					return i
				}
			}
			return -1
		}
		v, d := p.Versions[e2.Version], p.Defaults[e2.Version]
		return index(v.Audio), index(v.Subtitle), index(d.Audio), index(d.Subtitle), p.Remembered
	}
	check := func(name string, audio, sub int, remembered bool) {
		t.Helper()
		a, s, da, ds, r := next()
		if a != audio || s != sub || da != 1 || ds != 4 || r != remembered {
			t.Errorf("%s: audio %d, subtitles %d, defaults %d %d, remembered %v", name, a, s, da, ds, r)
		}
	}
	check("no choice", 1, 4, false)

	japanese, sdh, off := f.Stream(e1.File, 2), f.Stream(e1.File, 5), id.ID{}
	choose(mediaplan.TrackPick{Audio: &japanese})
	check("Japanese", 2, -1, true) // forced mode has no forced Japanese track
	choose(mediaplan.TrackPick{Subtitle: &sdh})
	check("SDH", 2, 5, true)
	choose(mediaplan.TrackPick{Subtitle: &off})
	check("off", 2, -1, true)
	choose(mediaplan.TrackPick{ForgetAudio: true})
	check("audio forgotten", 1, -1, true)
	choose(mediaplan.TrackPick{ForgetSubtitle: true})
	check("both forgotten", 1, 4, false)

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
