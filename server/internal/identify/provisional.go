package identify

import (
	"cmp"
	"context"
	"database/sql"
	"errors"
	"path"
	"slices"
	"strconv"

	"github.com/mmcdole/kivo/internal/catalog"
	"github.com/mmcdole/kivo/internal/id"
	"github.com/mmcdole/kivo/internal/identify/dbq"
	"github.com/mmcdole/kivo/internal/store"
)

// place puts every file of the unit on the unit's root work, the work its
// folder stands for (see root), and returns the root and placements for matching.
//
// A file in no version yet gets a new version. If its regrouped parts
// already covered works under the root, as when cd2 arrives after cd1, the
// new version covers those works. Otherwise it covers provisional works
// under the root, made from the file's name, which can play before any
// match.
//
// A version on another root work, such as a file moved in from another
// folder, moves to provisional works under this root. Its history stays where
// it was. A version takes the edition label its files' names give it, and a
// movie the label its folder's names give it. New files are recorded as
// added, under the first new file's work. A folder whose files are all where
// they belong writes nothing.
func (i *Identifier) place(ctx context.Context, s *snapshot) (id.ID, placements, error) {
	ps, err := readPlacements(ctx, i.q, s.unit.fileIDs())
	if err != nil {
		return id.ID{}, placements{}, err
	}
	root, err := i.q.FolderWork(ctx, dbq.FolderWorkParams{LibraryID: s.lib.ID, Subject: s.unit.subject})
	switch {
	case errors.Is(err, sql.ErrNoRows):
	case err != nil:
		return id.ID{}, placements{}, err
	default:
		settled, err := i.settled(ctx, s.unit, ps, root)
		if err != nil || settled {
			return root, ps, err
		}
	}
	err = i.db.Write(ctx, func(ctx context.Context, tx *store.Tx) error {
		if err := check(ctx, dbq.New(tx), s.unit, ps); err != nil {
			return err
		}
		var err error
		if root, err = i.root(ctx, tx, s, ps); err != nil {
			return err
		}
		if err := i.label(ctx, tx, s.unit, root); err != nil {
			return err
		}
		news, err := i.placeFiles(ctx, tx, s, ps, root)
		if err != nil || news.n == 0 {
			return err
		}
		return i.deps.Activity.FilesAdded(ctx, tx, s.lib.ID, news.first, news.n)
	})
	// Only movies and series need placements after this write. A settled
	// folder returned its original placements above.
	if err != nil || s.unit.kind == catalog.KindBook || s.unit.kind == catalog.KindVideo {
		return root, placements{}, err
	}
	ps, err = readPlacements(ctx, i.q, s.unit.fileIDs())
	return root, ps, err
}

// settled reports whether every file of the unit is on its root work, each
// version has its edition label, and a movie has its label.
func (i *Identifier) settled(ctx context.Context, u *unit, ps placements, root id.ID) (bool, error) {
	if slices.ContainsFunc(u.entries(), func(e *entry) bool { p := ps.of(e); return p == nil || p.foreign(root) || p.edition != e.edition }) {
		return false, nil
	}
	if u.kind != catalog.KindMovie {
		return true, nil
	}
	st, err := i.q.WorkState(ctx, root)
	return st.Edition.String == u.edition, err
}

// label gives a movie the label its folder's names give it.
func (i *Identifier) label(ctx context.Context, tx *store.Tx, u *unit, root id.ID) error {
	if u.kind != catalog.KindMovie {
		return nil
	}
	st, err := dbq.New(tx).WorkState(ctx, root)
	if err != nil || st.Edition.String == u.edition {
		return err
	}
	return i.deps.Catalog.SetEdition(ctx, tx, root, u.edition)
}

// placeFiles places the unit's files that aren't on its root work yet, and
// counts the new ones. It labels each version with its edition.
func (i *Identifier) placeFiles(ctx context.Context, tx *store.Tx, s *snapshot, ps placements, root id.ID) (added, error) {
	var news added
	err := i.deps.Catalog.Batch(ctx, tx, func(b *catalog.Batch) error {
		for _, e := range s.unit.entries() {
			if err := i.placeEntry(ctx, tx, b, s, ps, root, e, &news); err != nil {
				return err
			}
		}
		return nil
	})
	return news, err
}

func (i *Identifier) placeEntry(ctx context.Context, tx *store.Tx, b *catalog.Batch, s *snapshot, ps placements, root id.ID, e *entry, news *added) error {
	pl := ps.of(e)
	if pl != nil && !pl.foreign(root) {
		return relabel(ctx, b, e, pl)
	}
	prev := ps.previous(e, root)
	var works []id.ID
	if prev != nil {
		works = prev.workIDs()
	} else {
		var err error
		if works, err = i.provisionalWorks(ctx, tx, s.unit, e, root); err != nil {
			return err
		}
	}
	if pl != nil {
		if _, err := b.ReassignVersion(ctx, pl.version, works); err != nil {
			return err
		}
		return relabel(ctx, b, e, pl)
	}
	parts := e.ids()
	version, err := b.PutVersion(ctx, catalog.VersionInput{Parts: parts, Works: works, Edition: e.edition})
	if err != nil {
		return err
	}
	if s.unit.kind == catalog.KindBook && prev != nil {
		old := catalog.Version{ID: prev.version, Parts: prev.parts}
		next := catalog.Version{ID: version, Parts: parts}
		if err := i.deps.Userstate.FollowBook(ctx, tx, root, old, next); err != nil {
			return err
		}
	}
	news.add(e, works)
	if s.unit.kind == catalog.KindVideo {
		return i.describeVideo(ctx, tx, s, e, root)
	}
	return nil
}

// relabel gives a placed version the edition label its files' names give
// it, if it has another.
func relabel(ctx context.Context, b *catalog.Batch, e *entry, pl *placedVersion) error {
	if pl.edition == e.edition {
		return nil
	}
	return b.SetVersionEdition(ctx, pl.version, e.edition)
}

// previous finds the version under this root that shares a file with e.
func (ps placements) previous(e *entry, root id.ID) *placedVersion {
	for _, f := range e.parts {
		if p := ps.byFile[f.ID]; p != nil && !p.foreign(root) {
			return p
		}
	}
	return nil
}

// added counts a unit's new files, leaving out extras, and keeps the first
// new file's work.
type added struct {
	first id.ID
	n     int
}

func (a *added) add(e *entry, works []id.ID) {
	if e.extra != "" {
		return
	}
	if a.n == 0 {
		a.first = works[0]
	}
	a.n++
}

// provisionalWorks returns the works a version covers under its root work
// before the root is matched. For an extra, it is the extra's own work.
// For a series, it is the episodes the file name numbers. For a movie, a
// book or another video, it is the root itself.
func (i *Identifier) provisionalWorks(ctx context.Context, tx *store.Tx, u *unit, e *entry, root id.ID) ([]id.ID, error) {
	switch {
	case e.extra != "":
		w, err := i.extraWork(ctx, tx, u, root, e)
		return []id.ID{w}, err
	case u.kind == catalog.KindSeries:
		return i.parsedEpisodes(ctx, tx, root, e)
	}
	return []id.ID{root}, nil
}

// describeVideo titles another video from its name and puts it in its
// folder's collection. It then queues the video's local metadata.
func (i *Identifier) describeVideo(ctx context.Context, tx *store.Tx, s *snapshot, e *entry, work id.ID) error {
	m := catalog.WorkMetadata{Title: e.title}
	if e.dir != "" {
		m.Collection = &catalog.CollectionRef{Key: "folder:" + s.lib.ID.String() + "/" + e.dir, Name: path.Base(e.dir)}
	}
	if err := i.deps.Catalog.UpdateMetadata(ctx, tx, work, m); err != nil {
		return err
	}
	return i.deps.Metadata.Refresh(ctx, tx, work)
}

// parsedEpisodes returns a version's provisional episodes, numbered as its
// name says. A name with no number, or with a date, gets an episode of its
// own.
func (i *Identifier) parsedEpisodes(ctx context.Context, tx *store.Tx, series id.ID, e *entry) ([]id.ID, error) {
	g := e.guess
	seasonNo := g.Season
	switch {
	case g.Special:
		seasonNo = 0
	case !g.AirDate.IsZero():
		seasonNo = g.AirDate.Year // a daily show's seasons are years
	}
	season, err := i.season(ctx, tx, series, seasonNo)
	if err != nil {
		return nil, err
	}
	numbers := g.Episodes
	if len(numbers) == 0 && !g.Special {
		numbers = g.Absolute
	}
	if len(numbers) == 0 {
		in := catalog.WorkInput{Kind: catalog.KindEpisode, Parent: season, ParentNumber: seasonNo, Title: cmp.Or(g.Title, stem(e.parts[0].Rel)), Provisional: true}
		if !g.AirDate.IsZero() {
			in.Title, in.ReleaseDate = g.AirDate.String(), g.AirDate.String()
		}
		w, err := i.deps.Catalog.EnsureWork(ctx, tx, in)
		return []id.ID{w}, err
	}
	var out []id.ID
	for _, n := range numbers {
		w, err := i.deps.Catalog.EnsureWork(ctx, tx, catalog.WorkInput{
			Kind: catalog.KindEpisode, Parent: season, ParentNumber: seasonNo, Number: n, Title: "Episode " + strconv.Itoa(n), Provisional: true,
		})
		if err != nil {
			return nil, err
		}
		if !slices.Contains(out, w) {
			out = append(out, w)
		}
	}
	return out, nil
}

// season returns a series' season. Seasons are never provisional, because
// they have no identity of their own beyond their series and number.
func (i *Identifier) season(ctx context.Context, tx *store.Tx, series id.ID, n int) (id.ID, error) {
	title := "Season " + strconv.Itoa(n)
	if n == 0 {
		title = "Specials"
	}
	return i.deps.Catalog.EnsureWork(ctx, tx, catalog.WorkInput{Kind: catalog.KindSeason, Parent: series, Title: title, Number: n})
}

// extraWork returns an extra's work. In a series, an extra in a season
// folder goes under that season. Otherwise it goes under root itself.
func (i *Identifier) extraWork(ctx context.Context, tx *store.Tx, u *unit, root id.ID, e *entry) (id.ID, error) {
	parent := root
	if u.kind == catalog.KindSeries && e.season >= 0 {
		var err error
		if parent, err = i.season(ctx, tx, root, e.season); err != nil {
			return id.ID{}, err
		}
	}
	return i.extra(ctx, tx, parent, e.title, string(e.extra))
}

// extra returns the extra with the given title and type under parent,
// creating it if it is new.
func (i *Identifier) extra(ctx context.Context, tx *store.Tx, parent id.ID, title, kind string) (id.ID, error) {
	w, err := dbq.New(tx).Extra(ctx, dbq.ExtraParams{ParentID: parent, Title: title, ExtraType: sql.NullString{String: kind, Valid: true}})
	if !errors.Is(err, sql.ErrNoRows) {
		return w, err
	}
	return i.deps.Catalog.EnsureWork(ctx, tx, catalog.WorkInput{Kind: catalog.KindExtra, Parent: parent, Title: title, ExtraType: kind})
}
