package metadata

import (
	"bytes"
	"context"
	"errors"
	"image"
	"image/color"
	"image/gif"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/mmcdole/kivo/internal/catalog"
	"github.com/mmcdole/kivo/internal/id"
	"github.com/mmcdole/kivo/internal/store"
)

// what summarizes a listing as "kind source language selected" strings, in
// order.
func what(artworks []Artwork) []string {
	var out []string
	for _, a := range artworks {
		parts := []string{a.Kind, a.Source}
		if a.Language != "" {
			parts = append(parts, a.Language)
		}
		if a.Selected {
			parts = append(parts, "selected")
		}
		out = append(out, strings.Join(parts, " "))
	}
	return out
}

func (e *env) artwork(work id.ID, kind string) []Artwork {
	e.t.Helper()
	artworks, err := e.s.Artwork(ctx, e.viewer(), work, kind)
	if err != nil {
		e.t.Fatal(err)
	}
	return artworks
}

// Choose artwork lists, for each kind, the current artwork, then TMDb's images
// ranked best first.
func TestListArtwork(t *testing.T) {
	e := newEnv(t)
	_, folder, dir := e.localLibrary(catalog.Movies)
	writeFile(t, filepath.Join(dir, "Dune (2021)", "folder.png"), pngBytes(200, 300))
	setMtime(t, filepath.Join(dir, "Dune (2021)", "folder.png"), time.Hour)
	w := e.movie(folder, duneRel)
	e.mustRefresh(w) // the local folder.png becomes the poster
	writeFile(t, filepath.Join(dir, "Dune (2021)", "poster.jpg"), pngBytes(200, 300))

	artworks := e.artwork(w, "")
	want := []string{
		"poster local selected", // folder.png
		"poster provider en",
		"poster provider en",
		"poster provider fr", // other languages last, despite the higher vote
		"backdrop provider selected",
		"backdrop provider en", // textless first, and the current one isn't listed twice
		"logo provider en selected",
	}
	if got := what(artworks); !slices.Equal(got, want) {
		t.Fatalf("listing:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
	if a := artworks[1]; a.Provider != provTMDb || a.Width != 2000 || a.Height != 3000 || a.URL == "" {
		t.Errorf("a TMDb poster's size, provider and URL: %+v", a)
	}
	if artworks[0].Blurhash == "" || artworks[0].ID != e.images(w)[artworkPoster].ID {
		t.Errorf("the current poster %+v", artworks[0])
	}

	again := e.artwork(w, artworkPoster)
	if len(again) != 4 || again[1].URL != artworks[1].URL {
		t.Errorf("listed again: %+v then %+v", artworks[1], again)
	}
	if _, err := e.s.Artwork(ctx, e.viewer(), w, artworkStill); !errors.Is(err, ErrNoSuchArtwork) {
		t.Errorf("a movie's stills: %v", err)
	}
}

// Offered TMDb artwork carries TMDb's URL of a small copy for the client to
// show, and listing never fetches the images.
func TestArtworkPreview(t *testing.T) {
	e := newEnv(t)
	tmdbPreviews := strings.TrimSuffix(tmdbImages, "original")
	_, folder := e.b.Library(catalog.Movies)
	w := e.movie(folder, duneRel)
	artworks := e.artwork(w, artworkPoster)
	if artworks[0].Preview != tmdbPreviews+"w342/dune-poster-en.jpg" {
		t.Errorf("preview %q", artworks[0].Preview)
	}
	if e.fx.count("/t/p/w342/dune-poster-en.jpg") != 0 || e.fx.count("/t/p/original/dune-poster-en.jpg") != 0 {
		t.Error("the server fetched the TMDb image")
	}
	if _, err := e.s.ImagePath(ctx, id.New(), 240); !errors.Is(err, ErrNotFound) {
		t.Errorf("an unknown ID: %v", err)
	}

	// Every kind's preview is TMDb's at that kind's size.
	_, shows := e.b.Library(catalog.Shows)
	series := e.b.Work(catalog.WorkInput{Kind: catalog.KindSeries, Title: "The Expanse",
		ExternalIDs: []catalog.ExternalID{catalogID("tmdb", "series", "63639")}})
	episode := e.b.Episode(shows, series, 1, 2).Work
	for _, tc := range []struct {
		work       id.ID
		kind, size string
	}{{w, artworkBackdrop, "w780"}, {w, artworkLogo, "w500"}, {episode, artworkStill, "w300"}} {
		a := e.artwork(tc.work, tc.kind)[0]
		if want := tmdbPreviews + tc.size + strings.TrimPrefix(a.URL, tmdbImages); a.Preview != want {
			t.Errorf("the %s preview is %q, want %q", tc.kind, a.Preview, want)
		}
	}
}

// Choosing offered artwork fetches it in full and marks it chosen, so a
// refresh keeps it. Non-provider URLs and invalid kinds are refused.
func TestSelectArtworkSurvivesRefresh(t *testing.T) {
	e := newEnv(t)
	_, folder := e.b.Library(catalog.Movies)
	w := e.movie(folder, duneRel)
	e.mustRefresh(w)
	artworks := e.artwork(w, artworkPoster)
	second := artworks[1] // dune-poster-en-2, after the refresh's pick
	got, err := e.s.SelectArtwork(ctx, e.viewer(), w, artworkPoster, second.URL)
	if err != nil {
		t.Fatal(err)
	}
	poster := e.images(w)[artworkPoster]
	if !got.Selected || got.ID != poster.ID || !poster.Chosen || poster.Origin != tmdbImages+"/dune-poster-en-2.jpg" {
		t.Fatalf("chosen %+v, stored %+v", got, poster)
	}
	if _, err := e.s.ImagePath(ctx, artworks[0].ID, 240); !errors.Is(err, ErrNotFound) {
		t.Errorf("the replaced poster is still served: %v", err)
	}

	e.mustRefresh(w)
	if after := e.images(w)[artworkPoster]; after.ID != poster.ID {
		t.Errorf("a refresh replaced the chosen poster: %+v", after)
	}

	if _, err := e.s.SelectArtwork(ctx, e.viewer(), w, artworkStill, second.URL); !errors.Is(err, ErrNoSuchArtwork) {
		t.Errorf("a movie's still: %v", err)
	}
	if _, err := e.s.SelectArtwork(ctx, e.viewer(), w, artworkPoster, "https://evil.example/x.jpg"); err == nil {
		t.Error("accepted non-provider URL")
	}
}

func TestUploadDuringRefresh(t *testing.T) {
	e := newEnv(t)
	_, folder := e.b.Library(catalog.Movies)
	w := e.movie(folder, duneRel)
	work, err := e.b.Catalog.Work(ctx, w)
	if err != nil {
		t.Fatal(err)
	}
	plan, err := e.s.planRefresh(ctx, work, refreshing)
	if err != nil {
		t.Fatal(err)
	}
	upload, err := e.s.UploadArtwork(ctx, e.viewer(), w, artworkPoster, pngBytes(400, 600))
	if err != nil {
		t.Fatal(err)
	}
	if err := e.s.commitRefresh(ctx, work, plan); err != nil {
		t.Fatal(err)
	}
	if e.images(w)[artworkPoster].ID != upload.ID || e.column(w, "overview") == "" {
		t.Fatal("expected the uploaded poster and the refreshed overview")
	}
}

func TestUploadArtwork(t *testing.T) {
	e := newEnv(t)
	_, folder := e.b.Library(catalog.Movies)
	w := e.movie(folder, duneRel)
	e.mustRefresh(w)
	got, err := e.s.UploadArtwork(ctx, e.viewer(), w, artworkPoster, pngBytes(400, 600))
	if err != nil {
		t.Fatal(err)
	}
	poster := e.images(w)[artworkPoster]
	if got.Source != sourceUpload || !got.Selected || poster.ID != got.ID || !poster.Chosen || got.Width != 400 {
		t.Fatalf("uploaded %+v, stored %+v", got, poster)
	}
	original := filepath.Join(e.uploads, poster.Origin)
	if _, err := os.Stat(original); err != nil {
		t.Fatalf("the original isn't kept: %v", err)
	}
	if artworks := e.artwork(w, artworkPoster); artworks[0].ID != got.ID || artworks[0].Source != sourceUpload {
		t.Errorf("listed after upload: %+v", artworks[0])
	}

	// The cache lost it, so a refresh rebuilds it from the original.
	e.s.deleteFiles(poster.ID, artworkPoster)
	e.mustRefresh(w)
	again := e.images(w)[artworkPoster]
	if again.Source != sourceUpload || !again.Chosen || again.Origin != poster.Origin {
		t.Fatalf("after the cache lost the upload: %+v", again)
	}
	if _, err := e.s.ImagePath(ctx, again.ID, 240); err != nil {
		t.Errorf("the upload wasn't made again: %v", err)
	}

	// Once it is replaced, its original is deleted.
	if _, err := e.s.UploadArtwork(ctx, e.viewer(), w, artworkPoster, pngBytes(300, 450)); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(original); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("the replaced upload's original is still kept: %v", err)
	}

	// Unmatching clears it, including the original.
	e.b.Write(func(ctx context.Context, tx *store.Tx) error { return e.s.ClearArtwork(ctx, tx, w) })
	if entries, _ := os.ReadDir(e.uploads); len(entries) != 0 {
		t.Errorf("originals kept after clearing: %v", entries)
	}
}

func TestUploadArtworkRejects(t *testing.T) {
	e := newEnv(t)
	_, folder := e.b.Library(catalog.Movies)
	w := e.movie(folder, duneRel)
	var g bytes.Buffer
	if err := gif.Encode(&g, image.NewPaletted(image.Rect(0, 0, 10, 10), color.Palette{color.Black, color.White}), nil); err != nil {
		t.Fatal(err)
	}
	for name, data := range map[string][]byte{
		"a GIF":       g.Bytes(),
		"an SVG":      []byte(`<svg xmlns="http://www.w3.org/2000/svg" width="10" height="10"/>`),
		"text":        []byte("not an image"),
		"over 25 MB":  append(pngBytes(10, 10), make([]byte, MaxUpload)...),
		"a truncated": pngBytes(10, 10)[:40],
	} {
		if _, err := e.s.UploadArtwork(ctx, e.viewer(), w, artworkPoster, data); !errors.Is(err, ErrBadImage) {
			t.Errorf("%s: %v", name, err)
		}
	}
	if _, err := e.s.UploadArtwork(ctx, e.viewer(), w, artworkStill, pngBytes(10, 10)); !errors.Is(err, ErrNoSuchArtwork) {
		t.Errorf("a movie's still: %v", err)
	}
	if len(e.images(w)) != 0 {
		t.Errorf("a refused upload was stored: %+v", e.images(w))
	}
	entries, _ := os.ReadDir(e.uploads)
	if len(entries) != 0 {
		t.Errorf("a refused upload was kept: %v", entries)
	}
}

// An episode's stills and a season's posters come from TMDb's images of
// that episode and season.
func TestEpisodeAndSeasonArtwork(t *testing.T) {
	e := newEnv(t)
	_, folder := e.b.Library(catalog.Shows)
	series := e.b.Work(catalog.WorkInput{Kind: catalog.KindSeries, Title: "The Expanse",
		ExternalIDs: []catalog.ExternalID{catalogID("tmdb", "series", "63639")}})
	ep, err := e.b.Catalog.Work(ctx, e.b.Episode(folder, series, 1, 2).Work)
	if err != nil {
		t.Fatal(err)
	}
	if got := what(e.artwork(ep.ID, "")); !slices.Equal(got, []string{"still provider", "still provider"}) {
		t.Errorf("episode %v", got)
	}
	// The episode is in the season it is numbered in, so no other season is
	// read.
	if n, m := e.fx.count("/3/tv/63639/season/0"), e.fx.count("/3/tv/63639/season/2"); n+m != 0 {
		t.Errorf("finding S01E02 read seasons 0 and 2: %d, %d requests", n, m)
	}
	if got := what(e.artwork(ep.Parent, "")); !slices.Equal(got, []string{"poster provider en", "poster provider de"}) {
		t.Errorf("season %v", got)
	}
}
