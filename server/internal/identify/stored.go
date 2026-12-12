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

// readStored reads what the database holds about the snapshot's unit, whose
// root work is root. It is read after place, which may write any of it.
func (i *Identifier) readStored(ctx context.Context, s *snapshot, root id.ID) (storedUnit, error) {
	ps, err := readPlacements(ctx, i.q, s.unit.fileIDs())
	if err != nil {
		return storedUnit{}, err
	}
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
	if s.unit.kind == catalog.KindSeries {
		o, err := i.q.Ordering(ctx, root)
		if err != nil {
			return storedUnit{}, err
		}
		stored.ordering = o.String
	}
	return stored, nil
}

// records reports whether the stored row already records d with the given
// ordering.
func (stored storedUnit) records(d decision, ordering string) bool {
	return stored.previous.same(d) && stored.previousOrdering == ordering
}

// describedAs reports whether the root work already is what match c
// describes, meaning it is matched and carries c's ID.
func (stored storedUnit) describedAs(c *metadata.Match) bool {
	return !stored.rootProvisional && slices.Contains(stored.rootIDs, idRow(c.ID))
}

// upToDate reports whether writing matched decision d for unit u would change
// nothing: the match row records d in the root's ordering, the root is what
// d describes, and every file of u is placed under it, none provisionally.
func (stored storedUnit) upToDate(u *unit, d decision) bool {
	if !stored.records(d, stored.ordering) || !stored.describedAs(d.match) {
		return false
	}
	return !slices.ContainsFunc(u.entries(), func(e *entry) bool {
		p := stored.ps.of(e)
		return p == nil || !p.finalUnder(stored.root)
	})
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
	if !stored.describedAs(d.match) || stored.previousOrdering != stored.ordering {
		return u.versions
	}
	var pending []*entry
	for _, e := range u.versions {
		if p := stored.ps.of(e); p == nil || !p.finalUnder(stored.root) {
			pending = append(pending, e)
		}
	}
	return pending
}
