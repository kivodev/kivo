package userstate

import (
	"cmp"
	"context"
	"database/sql"
	"fmt"
	"slices"
	"strings"

	"github.com/mmcdole/kivo/internal/catalog"
	"github.com/mmcdole/kivo/internal/events"
	"github.com/mmcdole/kivo/internal/fault"
	"github.com/mmcdole/kivo/internal/id"
	"github.com/mmcdole/kivo/internal/store"
	"github.com/mmcdole/kivo/internal/users"
	"github.com/mmcdole/kivo/internal/userstate/dbq"
)

// ErrInvalidHomeRow means a Home row ID is malformed or listed twice.
var ErrInvalidHomeRow = fault.New(fault.Invalid, "bad row id")

// RowKind is what a Home row shows.
type RowKind string

// The Home rows.
const (
	// RowContinueWatching is what to keep watching, most recently played
	// first. It holds the videos in progress other than episodes, and each
	// series' episode up next. It includes works that can't play right now
	// (see WorkSummary.Unavailable), and leaves out what the user removed
	// from it and hasn't played since.
	RowContinueWatching RowKind = "continueWatching"
	// RowList is a list the user keeps, most recently added first.
	RowList RowKind = "list"
	// RowRecentlyAdded is one library's newest works that the user
	// hasn't played. A show's episodes added close together are bundled
	// into one summary (see bundles).
	RowRecentlyAdded RowKind = "recentlyAdded"
	// RowContinueListening is the books in progress, ordered as in Continue
	// Watching.
	RowContinueListening RowKind = "continueListening"
)

// HomeRow is a row of a user's Home layout and whether it shows.
type HomeRow struct {
	ID    string
	Shown bool
}

// HomeRowState is what the user stored about a Home row.
type HomeRowState struct {
	Position sql.NullInt64
	Shown    bool
}

// HomeRowSlot is one arranged row of a user's Home layout. Target is the
// library ID for RowRecentlyAdded, the list ID for RowList, and zero
// otherwise.
type HomeRowSlot struct {
	ID     string
	Kind   RowKind
	Target id.ID
	Shown  bool
}

// HomeLibrary is the slice of a library needed to build a user's Home layout.
type HomeLibrary struct {
	ID   id.ID
	Kind catalog.LibraryKind
}

// HomeList is the slice of a list needed to build a user's Home layout.
type HomeList struct {
	ID      id.ID
	BuiltIn bool
}

// RowID is a row's ID: its kind, followed by the library's or the list's
// ID for a Recently Added row or a list's row.
func RowID(kind RowKind, target id.ID) string {
	if target.IsZero() {
		return string(kind)
	}
	return string(kind) + ":" + target.String()
}

// ValidRowID reports whether s is well formed as a row's ID, whether or
// not the row exists.
func ValidRowID(s string) bool {
	kind, rest, cut := strings.Cut(s, ":")
	if !cut {
		return s == string(RowContinueWatching) || s == string(RowContinueListening)
	}
	if kind != string(RowRecentlyAdded) && kind != string(RowList) {
		return false
	}
	_, err := id.Parse(rest)
	return err == nil
}

// ArrangeHomeRows applies the user's stored states to the default rows of
// libs and lists. On a Home not arranged, the rows keep the default order
// and a stored row its shown. On an arranged Home, rows with a position
// come first in order. A row with none follows, keeping its stored shown,
// and with nothing stored it's shown only if it's a library's: a new
// library joins the end shown, and a row of a new kind joins off.
func ArrangeHomeRows(libs []HomeLibrary, lists []HomeList, states map[string]HomeRowState) []HomeRowSlot {
	rows := defaultHomeRows(libs, lists)
	arranged := false
	for _, st := range states {
		arranged = arranged || st.Position.Valid
	}
	for i := range rows {
		st, ok := states[rows[i].ID]
		switch {
		case ok:
			rows[i].Shown = st.Shown
		case arranged:
			rows[i].Shown = rows[i].Kind == RowRecentlyAdded
		}
	}
	if !arranged {
		return rows
	}
	position := func(r HomeRowSlot) (int64, bool) {
		st, ok := states[r.ID]
		return st.Position.Int64, ok && st.Position.Valid
	}
	slices.SortStableFunc(rows, func(a, b HomeRowSlot) int {
		pa, oka := position(a)
		pb, okb := position(b)
		switch {
		case oka && okb:
			return cmp.Compare(pa, pb)
		case oka:
			return -1
		case okb:
			return 1
		default:
			return 0
		}
	})
	return rows
}

// defaultHomeRows lists every row of a user's Home in the default order:
// Continue Watching, My List, each video library's Recently Added in the
// server's library order, Continue Listening if the user has an audiobooks
// library, each audiobooks library's Recently Added, then the other lists.
// Every row is shown except the other lists.
func defaultHomeRows(libs []HomeLibrary, lists []HomeList) []HomeRowSlot {
	rows := []HomeRowSlot{
		{ID: RowID(RowContinueWatching, id.ID{}), Kind: RowContinueWatching, Shown: true},
	}
	var others []HomeRowSlot
	for _, l := range lists {
		row := HomeRowSlot{ID: RowID(RowList, l.ID), Kind: RowList, Target: l.ID, Shown: l.BuiltIn}
		if l.BuiltIn {
			rows = append(rows, row)
		} else {
			others = append(others, row)
		}
	}
	var books []HomeRowSlot
	for _, lib := range libs {
		row := HomeRowSlot{ID: RowID(RowRecentlyAdded, lib.ID), Kind: RowRecentlyAdded, Target: lib.ID, Shown: true}
		if lib.Kind == catalog.Audiobooks {
			books = append(books, row)
		} else {
			rows = append(rows, row)
		}
	}
	if len(books) > 0 {
		rows = append(rows, HomeRowSlot{ID: RowID(RowContinueListening, id.ID{}), Kind: RowContinueListening, Shown: true})
	}
	rows = append(rows, books...)
	return append(rows, others...)
}

// SetHomeRows updates v's user's Home layout atomically: the listed rows
// come first in the order given, and the other existing rows follow in
// their current order, keeping whether they're shown. A well-formed ID of
// a row that doesn't exist is ignored; a malformed or repeated ID returns
// ErrInvalidHomeRow.
func (s *Service) SetHomeRows(ctx context.Context, v users.Viewer, changes []HomeRow) error {
	seen := make(map[string]bool, len(changes))
	for i, c := range changes {
		if !ValidRowID(c.ID) || seen[c.ID] {
			return fault.About(ErrInvalidHomeRow, fault.Field{Name: fmt.Sprintf("/items/%d/id", i), Code: "invalid"})
		}
		seen[c.ID] = true
	}
	return s.db.Write(ctx, func(ctx context.Context, tx *store.Tx) error {
		q := dbq.New(tx)
		current, err := s.currentHomeRows(ctx, tx, q, v)
		if err != nil {
			return err
		}
		merged := mergeHomeRows(current, changes)
		if err := q.DeleteHomeRows(ctx, v.User()); err != nil {
			return err
		}
		for i, r := range merged {
			err := q.InsertHomeRow(ctx, dbq.InsertHomeRowParams{
				UserID: v.User(), RowID: r.ID, Position: sql.NullInt64{Int64: int64(i), Valid: true}, Shown: r.Shown,
			})
			if err != nil {
				return err
			}
		}
		tx.AfterCommit(func() { s.publishHomeChanged(v) })
		return nil
	})
}

// currentHomeRows reads v's visible libraries, lists, and stored row
// preferences in tx and returns the current arranged Home rows.
func (s *Service) currentHomeRows(ctx context.Context, tx *store.Tx, q *dbq.Queries, v users.Viewer) ([]HomeRowSlot, error) {
	libs, err := s.deps.Catalog.VisibleLibraries(ctx, tx, v)
	if err != nil {
		return nil, err
	}
	homeLibs := make([]HomeLibrary, len(libs))
	for i, l := range libs {
		homeLibs[i] = HomeLibrary{ID: l.ID, Kind: l.Kind}
	}
	listRows, err := q.UserLists(ctx, v.User())
	if err != nil {
		return nil, err
	}
	homeLists := make([]HomeList, len(listRows))
	for i, l := range listRows {
		homeLists[i] = HomeList{ID: l.ID, BuiltIn: l.BuiltIn}
	}
	stored, err := q.HomeRowStates(ctx, v.User())
	if err != nil {
		return nil, err
	}
	states := make(map[string]HomeRowState, len(stored))
	for _, r := range stored {
		states[r.RowID] = HomeRowState{Position: r.Position, Shown: r.Shown}
	}
	return ArrangeHomeRows(homeLibs, homeLists, states), nil
}

// mergeHomeRows applies changes onto current: known rows from changes come
// first in order, followed by the remaining rows from current keeping their
// shown state.
func mergeHomeRows(current []HomeRowSlot, changes []HomeRow) []HomeRow {
	known := make(map[string]bool, len(current))
	for _, r := range current {
		known[r.ID] = true
	}
	out := make([]HomeRow, 0, len(current))
	listed := make(map[string]bool, len(changes))
	for _, c := range changes {
		if known[c.ID] {
			out = append(out, c)
			listed[c.ID] = true
		}
	}
	for _, r := range current {
		if !listed[r.ID] {
			out = append(out, HomeRow{ID: r.ID, Shown: r.Shown})
		}
	}
	return out
}

// ResetHomeRows forgets v's user's Home layout.
func (s *Service) ResetHomeRows(ctx context.Context, v users.Viewer) error {
	return s.db.Write(ctx, func(ctx context.Context, tx *store.Tx) error {
		if err := dbq.New(tx).DeleteHomeRows(ctx, v.User()); err != nil {
			return err
		}
		tx.AfterCommit(func() { s.publishHomeChanged(v) })
		return nil
	})
}

// publishHomeChanged tells the user's clients their Home layout may have
// changed.
func (s *Service) publishHomeChanged(v users.Viewer) {
	s.deps.Events.Publish(events.Event{Kind: events.HomeChanged, Scope: events.Scope{User: v.User()}})
}
