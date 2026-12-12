package identify

import (
	"context"
	"errors"
	"slices"

	"github.com/mmcdole/kivo/internal/catalog"
	"github.com/mmcdole/kivo/internal/metadata"
	"github.com/mmcdole/kivo/internal/parse"
)

// videoProvider supplies candidates to automatic matching. It cannot
// schedule refreshes or change the catalog.
type videoProvider interface {
	SearchVideo(ctx context.Context, kind catalog.WorkKind, q metadata.Query) ([]metadata.Match, error)
	Resolve(ctx context.Context, x catalog.ExternalID, lang string) (metadata.Match, error)
}

// searchTitles tries each title with and without the year. If no match
// qualifies, resolve one promising hit for alternate titles and release dates.
func searchTitles(ctx context.Context, provider videoProvider, w want, lang string, alts []string) (*metadata.Match, int, error) {
	var seen []metadata.Match
	inYear := map[catalog.ExternalID]bool{} // found by a search by year
	for _, q := range searchQueries(w, lang, alts) {
		matches, err := provider.SearchVideo(ctx, w.kind, q)
		if err != nil {
			return nil, 0, err
		}
		target := w
		target.title = q.Title
		if c, sc, ok := accept(target, matches); ok {
			return &c, sc, nil
		}
		for _, c := range matches {
			if _, exists := inYear[c.ID]; !exists {
				seen = append(seen, c)
			}
			inYear[c.ID] = inYear[c.ID] || q.Year != 0
		}
	}
	if len(seen) == 0 {
		return nil, 0, nil
	}
	best := bestLookup(w, seen, inYear)
	full, err := provider.Resolve(ctx, best.ID, lang)
	if err == nil {
		if match, sc, ok := accept(w, []metadata.Match{full}); ok {
			return &match, sc, nil
		}
		seen = append(seen, full)
	} else if !errors.Is(err, metadata.ErrNotFound) {
		return nil, 0, err
	}
	// Keep the best score even for an unmatched decision.
	bestScore := 0
	for _, c := range seen {
		bestScore = max(bestScore, score(w, c))
	}
	return nil, bestScore, nil
}

func searchQueries(w want, lang string, alts []string) []metadata.Query {
	var tries []metadata.Query
	key := parse.Key(w.title)
	for n, t := range append([]string{w.title}, alts...) {
		if n > 0 && parse.Key(t) == key {
			continue
		}
		if w.year != 0 {
			tries = append(tries, metadata.Query{Title: t, Year: w.year, Language: lang})
		}
		tries = append(tries, metadata.Query{Title: t, Language: lang})
	}
	return tries
}

// bestLookup picks the first highest-ranked hit for a full lookup. Prefer
// hits from a year-specific search, then title similarity. Cap the year
// penalty because a full lookup may reveal other release dates.
func bestLookup(w want, seen []metadata.Match, inYear map[catalog.ExternalID]bool) metadata.Match {
	near := func(c metadata.Match) int { return likeness(w.title, c) - min(3*yearDistance(w.year, c), 10) }
	return slices.MaxFunc(seen, func(a, b metadata.Match) int {
		if inYear[a.ID] != inYear[b.ID] {
			if inYear[a.ID] {
				return 1
			}
			return -1
		}
		return near(a) - near(b)
	})
}
