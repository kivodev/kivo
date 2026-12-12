package identify

import (
	"slices"
	"testing"

	"github.com/mmcdole/kivo/internal/catalog"
	"github.com/mmcdole/kivo/internal/metadata"
)

func TestSearchQueries(t *testing.T) {
	w := want{kind: catalog.KindMovie, title: "Ponyo", year: 2008}
	got := searchQueries(w, "ja", []string{"PONYO", "Gake no Ue no Ponyo"})
	expected := []metadata.Query{
		{Title: w.title, Year: w.year, Language: "ja"},
		{Title: w.title, Language: "ja"},
		{Title: "Gake no Ue no Ponyo", Year: w.year, Language: "ja"},
		{Title: "Gake no Ue no Ponyo", Language: "ja"},
	}
	if !slices.Equal(got, expected) {
		t.Errorf("queries %v, want %v", got, expected)
	}
}

func TestBestLookupPreservesProviderOrderForTies(t *testing.T) {
	w := want{kind: catalog.KindMovie, title: "Dune", year: 2021}
	first := match("movie", "1", "Dune", 2021)
	second := match("movie", "2", "Dune", 2021)
	older := match("movie", "3", "Dune", 1984)
	hits := []metadata.Match{older, first, second}
	if got := bestLookup(w, hits, nil); got.ID != first.ID {
		t.Errorf("best hit %v, want first tied hit", got.ID)
	}
	if got := bestLookup(w, hits, map[catalog.ExternalID]bool{older.ID: true}); got.ID != older.ID {
		t.Errorf("best hit %v, want year-specific hit", got.ID)
	}
}
