package identify

import (
	"cmp"
	"context"
	"database/sql"
	"log/slog"
	"slices"
	"strconv"
	"time"

	"github.com/mmcdole/kivo/internal/catalog"
	"github.com/mmcdole/kivo/internal/id"
	"github.com/mmcdole/kivo/internal/identify/dbq"
	"github.com/mmcdole/kivo/internal/metadata"
	"github.com/mmcdole/kivo/internal/store"
)

// Match statuses.
const (
	statusMatched   = "matched"
	statusUnmatched = "unmatched"
)

// apply checks the placement before recording any lookup result.
// A match describes the root in place and assigns each version to works
// under that root. An automatic match queues a
// refresh only when it changes the root or moves a version.
// A manual fix queues one refresh after applying every folder.
//
// A root with a manual match accepts only a manual decision. fix means an
// admin's Fix match, which locks the root.
func (i *Identifier) apply(ctx context.Context, tx *store.Tx, p plan, fix bool) error {
	q := dbq.New(tx)
	if err := check(ctx, q, p.snapshot.unit, p.placements); err != nil {
		return err
	}
	if p.decision.match == nil {
		return putMatch(ctx, q, p.snapshot.lib.ID, p.snapshot.unit.subject, p.decision, "")
	}
	st, err := q.WorkState(ctx, p.root)
	if err != nil {
		return err
	}
	if st.Locked && !fix && p.decision.source != sourceManual {
		return nil
	}
	changed := false
	var episodes []id.ID // episodes in a season that got versions
	err = i.deps.Catalog.Batch(ctx, tx, func(b *catalog.Batch) error {
		var err error
		if changed, err = i.describe(ctx, tx, b, p.root, st, *p.decision.match, fix); err != nil {
			return err
		}
		for _, e := range p.snapshot.unit.entries() {
			pl := p.placements.of(e)
			if pl == nil {
				continue
			}
			works, err := i.decided(ctx, tx, b, p, e)
			if err != nil {
				return err
			}
			if slices.Equal(works, pl.workIDs()) {
				continue
			}
			if err := i.reassign(ctx, tx, b, pl.version, works); err != nil {
				return err
			}
			changed = true
			if len(p.episodes[e]) != 0 {
				episodes = append(episodes, works...)
			}
		}
		return nil
	})
	if err != nil {
		return err
	}
	if changed {
		slog.DebugContext(ctx, "identify: matched", "library", p.snapshot.lib.ID, "subject", p.snapshot.unit.subject, "source", p.decision.source,
			"provider", p.decision.match.ID.Provider, "id", p.decision.match.ID.ID, "score", p.decision.score)
	}
	if changed && !fix {
		if err := i.deps.Metadata.Refresh(ctx, tx, p.root); err != nil {
			return err
		}
	}
	if len(episodes) > 0 {
		if err := i.deps.Markers.Placed(ctx, tx, p.snapshot.lib, episodes); err != nil {
			return err
		}
	}
	return putMatch(ctx, q, p.snapshot.lib.ID, p.snapshot.unit.subject, p.decision, p.ordering)
}

// describe makes the root work what the match describes, unless it already
// is, and reports whether it changed. st is the root's state as tx reads it.
// A root that had a different match loses its artwork, since that artwork
// showed the old match.
func (i *Identifier) describe(ctx context.Context, tx *store.Tx, b *catalog.Batch, root id.ID, st dbq.WorkStateRow, c metadata.Match, lock bool) (bool, error) {
	xs, err := dbq.New(tx).ExternalIDsOf(ctx, root)
	if err != nil {
		return false, err
	}
	has := slices.Contains(xs, idRow(c.ID))
	if has && !st.Provisional && (st.Locked || !lock) {
		return false, nil
	}
	if err := b.Describe(ctx, root, c.ID, c.Title, c.Year, lock); err != nil {
		return false, err
	}
	if len(xs) > 0 && !has {
		if err := i.deps.Metadata.ClearArtwork(ctx, tx, root); err != nil {
			return false, err
		}
	}
	return true, nil
}

// idRow converts an external ID to the row type ExternalIDsOf returns.
func idRow(x catalog.ExternalID) dbq.ExternalIDsOfRow {
	return dbq.ExternalIDsOfRow{Provider: x.Provider, Kind: x.Kind, ExtID: x.ID}
}

// decided returns the works a version covers under a decision, all under its
// root work. In a series, a version whose episodes weren't found stays where
// it is if it is already under the series. Otherwise it gets provisional
// episodes there.
func (i *Identifier) decided(ctx context.Context, tx *store.Tx, b *catalog.Batch, p plan, e *entry) ([]id.ID, error) {
	u, root := p.snapshot.unit, p.root
	switch {
	case e.extra != "":
		w, err := i.extraWork(ctx, tx, u, root, e)
		return []id.ID{w}, err
	case u.kind == catalog.KindMovie:
		return []id.ID{root}, nil
	}
	found, ok := p.episodes[e]
	if !ok {
		pl := p.placements.of(e)
		if !pl.foreign(root) {
			return pl.workIDs(), nil // already settled, or unmatched under the series
		}
		return i.parsedEpisodes(ctx, tx, root, e)
	}
	var out []id.ID
	for _, ep := range found {
		season, err := i.season(ctx, tx, root, ep.Season)
		if err != nil {
			return nil, err
		}
		w, err := i.deps.Catalog.EnsureWork(ctx, tx, catalog.WorkInput{
			Kind: catalog.KindEpisode, Parent: season, ParentNumber: ep.Season, Number: ep.Number,
			Title: cmp.Or(ep.Title, "Episode "+strconv.Itoa(ep.Number)), ReleaseDate: ep.AirDate,
			ExternalIDs: []catalog.ExternalID{ep.ID},
		})
		if err != nil {
			return nil, err
		}
		// An episode is keyed by provider ID within its series. So it keeps
		// its work when the ordering renumbers it, and only its place
		// changes.
		at, err := dbq.New(tx).EpisodePlace(ctx, w)
		if err != nil {
			return nil, err
		}
		if at.ParentID != season || int(at.Number.Int64) != ep.Number {
			if err := b.MoveEpisode(ctx, w, season, ep.Number); err != nil {
				return nil, err
			}
		}
		out = append(out, w)
	}
	return out, nil
}

// reassign points a version at other works of its root work, through catalog
// and userstate in the caller's transaction. The version's plays and resume
// position follow it (see userstate's FollowVersion).
//
// The version may leave an episode with no versions. If that episode has no
// external ID, it was never an episode of the match: it is provisional, or
// left over from the series' previous match. It is merged into the episode
// replacing it, including its state. A matched episode left empty keeps its
// work, and its rating. A version coming from another root
// brings no history.
func (i *Identifier) reassign(ctx context.Context, tx *store.Tx, b *catalog.Batch, v id.ID, works []id.ID) error {
	q := dbq.New(tx)
	to, err := q.WorkState(ctx, works[0])
	if err != nil {
		return err
	}
	r, err := b.ReassignVersion(ctx, v, works)
	if err != nil {
		return err
	}
	from, err := q.WorkState(ctx, r.From[0])
	if err != nil || from.RootID != to.RootID {
		return err
	}
	if err := i.deps.Userstate.FollowVersion(ctx, tx, r); err != nil {
		return err
	}
	for _, m := range r.Moves {
		if !m.Emptied {
			continue
		}
		if err := i.mergeEmptied(ctx, tx, b, m.From, m.To); err != nil {
			return err
		}
	}
	return nil
}

func putMatch(ctx context.Context, q *dbq.Queries, lib id.ID, subject string, d decision, ordering string) error {
	p := dbq.PutMatchParams{
		LibraryID: lib, Subject: subject, Source: d.source, Query: d.query, Status: statusUnmatched,
		Score: sql.NullInt64{Int64: int64(d.score), Valid: d.source == sourceSearch}, UpdatedAt: time.Now().UnixMilli(),
		Ordering: sql.NullString{String: ordering, Valid: ordering != ""},
	}
	if c := d.match; c != nil {
		p.Status = statusMatched
		p.Provider = sql.NullString{String: c.ID.Provider, Valid: true}
		p.Kind = sql.NullString{String: c.ID.Kind, Valid: true}
		p.ExtID = sql.NullString{String: c.ID.ID, Valid: true}
		p.Title = sql.NullString{String: c.Title, Valid: c.Title != ""}
		p.Year = sql.NullInt64{Int64: int64(c.Year), Valid: c.Year != 0}
	}
	return q.PutMatch(ctx, p)
}

// mergeEmptied handles an episode that a version left with no versions. If
// the episode has no external ID, it is merged into the episode of the same
// series that replaced it. Such an episode is a provisional one a match
// placed, or one left over from the series' previous match. Its watch state
// moves first, because deleting the episode would otherwise lose it. Any
// other emptied work stays as it is.
func (i *Identifier) mergeEmptied(ctx context.Context, tx *store.Tx, b *catalog.Batch, from, into id.ID) error {
	q := dbq.New(tx)
	f, err := q.WorkState(ctx, from)
	if err != nil {
		return err
	}
	t, err := q.WorkState(ctx, into)
	if err != nil {
		return err
	}
	if catalog.WorkKind(f.Kind) != catalog.KindEpisode || catalog.WorkKind(t.Kind) != catalog.KindEpisode || f.RootID != t.RootID {
		return nil
	}
	if xs, err := q.ExternalIDsOf(ctx, from); err != nil || len(xs) > 0 {
		return err
	}
	if err := i.deps.Userstate.MergeEpisode(ctx, tx, from, into); err != nil {
		return err
	}
	return b.MergeEpisode(ctx, from, into)
}
