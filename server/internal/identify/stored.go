package identify

import (
	"context"
	"database/sql"
	"errors"
	"slices"

	"github.com/mmcdole/kivo/internal/catalog"
	"github.com/mmcdole/kivo/internal/id"
	"github.com/mmcdole/kivo/internal/identify/dbq"
	"github.com/mmcdole/kivo/internal/metadata"
)

// storedUnit is what the database holds about a unit once its files are placed:
// the match row recording its last decision, where its files are, and what
// its root work is matched as. A decision is made from it, and written only
// if it differs.
type storedUnit struct {
	previous         decision // zero if no decision has been recorded
	previousOrdering string
	ps               placements             // where the unit's files are
	root             id.ID                  // the root work
	rootProvisional  bool                   // no match describes the root yet
	rootIDs          []dbq.ExternalIDsOfRow // the root's external IDs
	ordering         string                 // a series' ordering
}

// readStored combines the current placements with the last decision and
// the root's identity. Read failures must never look like a missing match.
func (i *Identifier) readStored(ctx context.Context, s *snapshot, root id.ID, ps placements) (storedUnit, error) {
	stored := storedUnit{ps: ps, root: root}
	row, err := i.q.GetMatch(ctx, dbq.GetMatchParams{LibraryID: s.lib.ID, Subject: s.unit.subject})
	switch {
	case errors.Is(err, sql.ErrNoRows): // no decision yet
	case err != nil:
		return storedUnit{}, err
	default:
		stored.previous, stored.previousOrdering = fromRow(row), row.Ordering.String
	}
	w, err := i.q.WorkState(ctx, root)
	if err != nil {
		return storedUnit{}, err
	}
	stored.rootProvisional = w.Provisional
	if stored.rootIDs, err = i.q.ExternalIDsOf(ctx, root); err != nil {
		return storedUnit{}, err
	}
	stored.ordering = w.Ordering.String
	return stored, nil
}

// A different root identity or episode ordering requires placing all versions
// again, even when the folder's search still gives the same answer.
func (stored storedUnit) samePlacement(d decision) bool {
	return !stored.rootProvisional && stored.previousOrdering == stored.ordering &&
		slices.Contains(stored.rootIDs, idRow(d.match.ID))
}

func (stored storedUnit) needsPlacement(e *entry) bool {
	p := stored.ps.of(e)
	return p == nil || !p.finalUnder(stored.root)
}

// upToDate checks the decision itself and, for a match, all its placements.
func (stored storedUnit) upToDate(u *unit, d decision) bool {
	if !stored.previous.same(d) {
		return false
	}
	if d.match == nil {
		return stored.previousOrdering == ""
	}
	return stored.samePlacement(d) && !slices.ContainsFunc(u.entries(), stored.needsPlacement)
}

func fromRow(r dbq.Match) decision {
	d := decision{source: r.Source, query: r.Query, score: int(r.Score.Int64)}
	if r.Status == statusMatched {
		d.match = &metadata.Match{
			ID:    catalog.ExternalID{Provider: r.Provider.String, Kind: r.Kind.String, ID: r.ExtID.String},
			Title: r.Title.String, Year: int(r.Year.Int64),
		}
	}
	return d
}

// pendingVersions returns every version when the match or ordering changed.
// Otherwise only new or provisional placements need an episode lookup.
func (stored storedUnit) pendingVersions(u *unit, d decision) []*entry {
	if !stored.samePlacement(d) {
		return u.versions
	}
	var pending []*entry
	for _, e := range u.versions {
		if stored.needsPlacement(e) {
			pending = append(pending, e)
		}
	}
	return pending
}
