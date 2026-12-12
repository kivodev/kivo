package identify_test

import (
	"testing"

	"github.com/mmcdole/kivo/internal/catalog"
)

func TestLookupSourceOrder(t *testing.T) {
	for _, tc := range []struct{ pathID, nfoID, title string }{
		{"78", "949", "Blade Runner"},
		{"999999", "949", "Heat"},
		{"999999", "999998", "The Matrix"},
	} {
		t.Run(tc.title, func(t *testing.T) {
			e := newEnv(t)
			lib := e.library(catalog.Movies)
			dir := "The Matrix (1999) {tmdb-" + tc.pathID + "}/"
			e.nfo(lib, dir+"movie.nfo", "<movie><tmdbid>"+tc.nfoID+"</tmdbid></movie>")
			f := e.add(lib, dir+"The Matrix.mkv")[0]
			e.run(f)
			if w := e.workOf(f)[0]; w.Provisional || w.Title != tc.title {
				t.Fatalf("got %+v, want %s", w, tc.title)
			}
		})
	}
}

func TestLookupReusesOnlyUnchangedNFO(t *testing.T) {
	e := newEnv(t)
	lib := e.library(catalog.Movies)
	f := e.add(lib, "Unknown/Unknown.mkv")[0]
	e.nfo(lib, "Unknown/movie.nfo", "<movie><tmdbid>949</tmdbid></movie>")
	e.run(f)

	e.video.down = true
	e.video.hook = func() { t.Error("unexpected title search for an NFO match") }
	e.again(f)
	if !e.identified(f) || e.workOf(f)[0].Title != "Heat" {
		t.Fatal("unchanged NFO should reuse the previous match during an outage")
	}

	e.nfo(lib, "Unknown/movie.nfo", "<movie><tmdbid>78</tmdbid></movie>")
	e.again(f)
	if e.identified(f) {
		t.Fatal("changed NFO should remain pending during an outage")
	}
	e.video.down = false
	e.run(f)
	if w := e.workOf(f)[0]; w.Title != "Blade Runner" {
		t.Fatalf("after recovery got %+v, want Blade Runner", w)
	}
}
