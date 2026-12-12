package identify

import (
	"context"
	"errors"
	"slices"
	"strconv"

	"github.com/mmcdole/kivo/internal/catalog"
	"github.com/mmcdole/kivo/internal/metadata"
	"github.com/mmcdole/kivo/internal/parse"
)

// The sources of a decision, in order of trust.
const (
	sourceManual = "manual"
	sourcePath   = "path"
	sourceNFO    = "nfo"
	sourceSearch = "search"
)

// decision records what a unit was decided to be. match is the accepted
// match, or nil when the unit is unmatched.
type decision struct {
	source, query string
	match         *metadata.Match
	score         int
}

// same reports whether two decisions came from the same lookup and chose
// the same match.
func (d decision) same(o decision) bool {
	if d.source != o.source || d.query != o.query || (d.match == nil) != (o.match == nil) {
		return false
	}
	return d.match == nil || d.match.ID == o.match.ID
}

// foundBy allows only successful automatic matches to skip a lookup.
func (d decision) foundBy(source, query string) bool {
	return d.match != nil && d.source == source && d.query == query
}

// decide walks the sources in order of trust and stops at the first one
// that decides. A stored match is reused when its source and query are
// unchanged, so a matched folder is searched once, not once per run or per
// file. An unmatched folder is looked up again each time. A manual decision,
// matched or not, always stands.
func decide(ctx context.Context, provider videoProvider, s *snapshot, prev decision) (decision, error) {
	u := s.unit
	if prev.source == sourceManual {
		return prev, nil
	}
	if d, err := exact(ctx, provider, s, sourcePath, u.ids, prev); err != nil || d.match != nil {
		return d, err
	}
	var nfo []parse.ExternalID
	for _, name := range u.nfos {
		if b, ok := s.nfos[name]; ok {
			nfo = append(nfo, parseNFO(b)...)
		}
	}
	if d, err := exact(ctx, provider, s, sourceNFO, nfo, prev); err != nil || d.match != nil {
		return d, err
	}
	if !u.search {
		return decision{}, nil // nothing to search by, so it stays provisional
	}
	query := parse.Key(u.title) + "|" + strconv.Itoa(u.year)
	if prev.foundBy(sourceSearch, query) {
		return prev, nil
	}
	w := want{kind: u.kind, title: u.title, year: u.year, country: u.country}
	match, score, err := searchTitles(ctx, provider, w, s.lib.MetadataLanguage, u.alts)
	return decision{source: sourceSearch, query: query, score: score, match: match}, err
}

// exact tries the IDs from one source, preferring TMDb's own. An ID the
// provider doesn't know is skipped.
func exact(ctx context.Context, provider videoProvider, s *snapshot, source string, ids []parse.ExternalID, prev decision) (decision, error) {
	kind, lang := s.unit.kind, s.lib.MetadataLanguage
	order := map[string]int{"tmdb": 0, "imdb": 1, "tvdb": 2}
	ids = slices.Clone(ids)
	slices.SortStableFunc(ids, func(a, b parse.ExternalID) int { return order[a.Provider] - order[b.Provider] })
	for _, x := range ids {
		d := decision{source: source, query: x.Provider + ":" + x.ID, score: 100}
		target := catalog.ExternalID{Provider: x.Provider, Kind: string(kind), ID: x.ID}
		if prev.foundBy(source, d.query) {
			return prev, nil
		}
		c, err := provider.Resolve(ctx, target, lang)
		switch {
		case errors.Is(err, metadata.ErrNotFound):
			continue
		case err != nil:
			return decision{}, err
		}
		d.match = &c
		return d, nil
	}
	return decision{}, nil
}
