package identify

import (
	"context"
	"slices"
	"time"

	"github.com/mmcdole/kivo/internal/catalog"
	"github.com/mmcdole/kivo/internal/id"
	"github.com/mmcdole/kivo/internal/metadata"
	"github.com/mmcdole/kivo/internal/parse"
)

// plan holds the inputs to a decision write. Provider calls finish before
// apply opens a catalog batch.
type plan struct {
	snapshot   *snapshot
	root       id.ID
	placements placements
	decision   decision
	ordering   string
	episodes   map[*entry][]metadata.Episode
}

// planMatch resolves only versions that still need episodes. Automatic
// identification and manual fixes use the same placement rules.
func (i *Identifier) planMatch(ctx context.Context, s *snapshot, stored storedUnit, d decision) (plan, error) {
	p := plan{snapshot: s, root: stored.root, placements: stored.ps, decision: d, ordering: stored.ordering}
	if d.match == nil || s.unit.kind != catalog.KindSeries {
		return p, nil
	}
	pending := stored.pendingVersions(s.unit, d)
	if len(pending) == 0 {
		return p, nil
	}
	episodes, err := i.episodes(ctx, d.match.ID, metadata.Ordering(p.ordering), s.lib.MetadataLanguage, pending)
	if err != nil {
		return plan{}, err
	}
	p.episodes = episodes
	return p, nil
}

// refetchAge is the age past which an episode list that is missing a number
// is fetched again, once.
const refetchAge = time.Minute

// episodes finds the provider episodes each version covers. Episodes are
// looked up, never searched for. A name is looked up by season and number
// in the series' ordering. A dated name is looked up by air date only, never
// by number. An absolute number goes through the absolute order.
//
// A number missing from the list triggers one refetch. A version still
// unplaced after that is left out of the result and stays unmatched.
func (i *Identifier) episodes(ctx context.Context, series catalog.ExternalID, o metadata.Ordering, lang string, es []*entry) (map[*entry][]metadata.Episode, error) {
	out := map[*entry][]metadata.Episode{}
	var list, abs []metadata.Episode
	needAbs := o != metadata.Absolute && slices.ContainsFunc(es, func(e *entry) bool {
		return len(e.guess.Absolute) > 0 && len(e.guess.Episodes) == 0
	})
	fetch := func(maxAge time.Duration) error {
		var err error
		if list, err = i.deps.Metadata.Episodes(ctx, series, o, lang, maxAge); err != nil {
			return err
		}
		if needAbs {
			abs, err = i.deps.Metadata.Episodes(ctx, series, metadata.Absolute, lang, maxAge)
		}
		return err
	}
	if err := fetch(0); err != nil {
		return nil, err
	}
	var missing []*entry
	for _, e := range es {
		if eps := lookup(e.guess, list, abs, o); eps != nil {
			out[e] = eps
		} else if lookable(e.guess) {
			missing = append(missing, e)
		}
	}
	if len(missing) == 0 {
		return out, nil
	}
	if err := fetch(refetchAge); err != nil {
		return nil, err
	}
	for _, e := range missing {
		if eps := lookup(e.guess, list, abs, o); eps != nil {
			out[e] = eps
		}
	}
	return out, nil
}

// lookable reports whether a name says which episode it is.
func lookable(g parse.Guess) bool {
	return !g.Special && (len(g.Episodes) > 0 || len(g.Absolute) > 0 || !g.AirDate.IsZero())
}

// lookup finds a name's episodes in an episode list, or returns nil. Every
// episode the name covers must be found exactly once.
func lookup(g parse.Guess, list, abs []metadata.Episode, o metadata.Ordering) []metadata.Episode {
	switch {
	case g.Special:
		return nil
	case !g.AirDate.IsZero():
		var on []metadata.Episode
		for _, e := range list {
			if e.AirDate == g.AirDate.String() {
				on = append(on, e)
			}
		}
		if len(on) != 1 {
			return nil
		}
		return on
	case len(g.Episodes) > 0:
		return numbered(list, g.Season, g.Episodes)
	case len(g.Absolute) > 0 && o == metadata.Absolute:
		return numbered(list, 1, g.Absolute)
	case len(g.Absolute) > 0:
		// Map through the absolute order to the provider's episode ID, then
		// find the same episode in the series' ordering.
		in := numbered(abs, 1, g.Absolute)
		var out []metadata.Episode
		for _, a := range in {
			k := slices.IndexFunc(list, func(e metadata.Episode) bool { return e.ID == a.ID })
			if k < 0 {
				return nil
			}
			out = append(out, list[k])
		}
		return out
	}
	return nil
}

func numbered(list []metadata.Episode, season int, numbers []int) []metadata.Episode {
	if len(numbers) == 0 {
		return nil
	}
	var out []metadata.Episode
	for _, n := range numbers {
		var found []metadata.Episode
		for _, e := range list {
			if e.Season == season && e.Number == n {
				found = append(found, e)
			}
		}
		if len(found) != 1 {
			return nil // missing, or two episodes share the number
		}
		out = append(out, found[0])
	}
	return out
}
