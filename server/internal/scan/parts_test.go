package scan

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/mmcdole/kivo/internal/catalog"
	"github.com/mmcdole/kivo/internal/id"
	"github.com/mmcdole/kivo/internal/store"
	"github.com/mmcdole/kivo/internal/users"
	"github.com/mmcdole/kivo/internal/userstate"
)

// shelf is an audiobooks library whose scans, with their probes and
// identification, run in the foreground.
type shelf struct {
	*flow
	lib id.ID
}

const (
	phm01    = "Andy Weir/Project Hail Mary/01.mp3"
	phm02    = "Andy Weir/Project Hail Mary/02.mp3"
	martian1 = "Andy Weir/The Martian/01.mp3"
)

// newShelf puts files on disk, each with its path as its content, and
// scans them into a new library.
func newShelf(t *testing.T, rels ...string) shelf {
	f := newFlow(t)
	for _, rel := range rels {
		f.fsys.write(rel, rel, old)
	}
	f.wire(true)
	lib, err := f.s.AddLibrary(ctx, catalog.LibraryInput{Name: "Books", Kind: catalog.Audiobooks, Folders: []string{f.dir}})
	if err != nil {
		t.Fatal(err)
	}
	s := shelf{f, lib}
	s.scan()
	return s
}

func (s shelf) scan() {
	s.t.Helper()
	if err := s.s.scan(ctx, s.lib); err != nil {
		s.t.Fatal(err)
	}
}

func (s shelf) file(rel string) id.ID {
	s.t.Helper()
	var f id.ID
	if err := s.b.DB.Reader().QueryRow(`SELECT id FROM media_file WHERE rel_path = ?`, rel).Scan(&f); err != nil {
		s.t.Fatalf("file %s: %v", rel, err)
	}
	return f
}

// book returns the version a file is a part of, with its parts' paths.
func (s shelf) book(rel string) (catalog.Version, []string) {
	s.t.Helper()
	v, err := s.b.Catalog.VersionOfFile(ctx, s.file(rel))
	if err != nil {
		s.t.Fatalf("version of %s: %v", rel, err)
	}
	var parts []string
	for _, p := range v.Parts {
		f, err := s.b.Catalog.File(ctx, p)
		if err != nil {
			s.t.Fatal(err)
		}
		parts = append(parts, f.RelPath)
	}
	return v, parts
}

// holds checks that the book of rel is work, with exactly these parts, and
// that the book shows in its library.
func (s shelf) holds(rel string, work id.ID, parts ...string) {
	s.t.Helper()
	v, got := s.book(rel)
	if len(v.Works) != 1 || v.Works[0] != work || !slices.Equal(got, parts) {
		s.t.Fatalf("the book of %s is %v with parts %v, want %v with %v", rel, v.Works, got, work, parts)
	}
	shown, err := s.b.Catalog.VersionsOf(ctx, work)
	if err != nil {
		s.t.Fatal(err)
	}
	var listed bool
	if err := s.b.DB.Reader().QueryRow(`SELECT EXISTS (SELECT 1 FROM work_library WHERE work_id = ?)`, work).Scan(&listed); err != nil {
		s.t.Fatal(err)
	}
	if len(shown) != 1 || !listed {
		s.t.Fatalf("the book %v shows %d versions and is listed: %v", work, len(shown), listed)
	}
}

// settled checks that every present file is in a version and nothing is
// left to identify.
func (s shelf) settled() {
	s.t.Helper()
	rows, err := s.b.DB.Reader().Query(`SELECT rel_path FROM media_file WHERE status = 'present' AND version_id IS NULL`)
	if err != nil {
		s.t.Fatal(err)
	}
	defer rows.Close()
	var loose []string
	for rows.Next() {
		var rel string
		if err := rows.Scan(&rel); err != nil {
			s.t.Fatal(err)
		}
		loose = append(loose, rel)
	}
	if len(loose) > 0 {
		s.t.Errorf("present files in no version: %v", loose)
	}
	if p := s.pending(); len(p) > 0 {
		s.t.Errorf("files left to identify: %v", p)
	}
	if err := s.b.Catalog.CheckInvariants(ctx); err != nil {
		s.t.Error(err)
	}
}

// listen saves a user's position in the book of rel.
func (s shelf) listen(rel string, pos time.Duration) (user id.ID) {
	s.t.Helper()
	s.b.Write(func(ctx context.Context, tx *store.Tx) error {
		u, err := users.New(s.b.DB).CreateUser(ctx, tx, users.NewUser{Username: "anna", Grants: users.Grants{All: true}})
		user = u.ID
		return err
	})
	v, _ := s.book(rel)
	err := s.state.Report(ctx, userstate.Progress{Play: id.New(), User: user, Version: v.ID, Position: pos, At: time.Now(), Stopped: true})
	if err != nil {
		s.t.Fatal(err)
	}
	return user
}

func (s shelf) position(user, work id.ID) time.Duration {
	s.t.Helper()
	var ms int64
	if err := s.b.DB.Reader().QueryRow(`SELECT position_ms FROM user_state WHERE user_id = ? AND work_id = ?`, user, work).Scan(&ms); err != nil {
		s.t.Fatal(err)
	}
	return time.Duration(ms) * time.Millisecond
}

// A book's part deleted from its folder leaves the book playable from the
// parts still there, as the same work with the listener's position. The
// part put back makes the book whole again.
func TestDeletedPartShrinksTheBook(t *testing.T) {
	s := newShelf(t, phm01, phm02)
	v, _ := s.book(phm01)
	book := v.Works[0]
	s.holds(phm01, book, phm01, phm02)
	user := s.listen(phm01, 30*time.Minute)

	s.fsys.remove(phm02, time.Now())
	s.scan()
	s.holds(phm01, book, phm01)
	s.settled()
	if got := s.position(user, book); got != 30*time.Minute {
		t.Errorf("position %v, want 30m", got)
	}

	s.fsys.write(phm02, phm02, old)
	s.scan()
	s.holds(phm01, book, phm01, phm02)
	s.settled()
}

// A folder that can't be read changes no book in it, whatever is missing.
func TestUnreachableFolderKeepsTheBook(t *testing.T) {
	s := newShelf(t, phm01, phm02)
	v, _ := s.book(phm01)
	s.fsys.remove(phm02, time.Now())
	s.fsys.broken = map[string]error{"stat .": errors.New("no such device")}
	s.scan()
	s.holds(phm01, v.Works[0], phm01, phm02)
}

func TestBookPositionFollowsSurvivingPart(t *testing.T) {
	s := newShelf(t, phm01, phm02)
	v, _ := s.book(phm02)
	book := v.Works[0]
	user := s.listen(phm02, 90*time.Minute)
	s.fsys.remove(phm01, time.Now())
	s.scan()
	s.holds(phm02, book, phm02)
	if got := s.position(user, book); got != 30*time.Minute {
		t.Fatalf("after removal: %v, want 30m", got)
	}
	s.fsys.write(phm01, phm01, old)
	s.scan()
	s.holds(phm02, book, phm01, phm02)
	if got := s.position(user, book); got != 90*time.Minute {
		t.Fatalf("after restoration: %v, want 90m", got)
	}
}

func TestMissingCurrentPartResumesAtNextPart(t *testing.T) {
	const third = "Andy Weir/Project Hail Mary/03.mp3"
	s := newShelf(t, phm01, phm02, third)
	v, _ := s.book(phm02)
	user := s.listen(phm02, 90*time.Minute)
	s.fsys.remove(phm02, time.Now())
	s.scan()
	s.holds(phm01, v.Works[0], phm01, third)
	if got := s.position(user, v.Works[0]); got != time.Hour {
		t.Fatalf("after removal: %v, want start of third part", got)
	}
}

func TestBookReturnsAfterPrune(t *testing.T) {
	s := newShelf(t, phm01, martian1)
	v, _ := s.book(phm01)
	book := v.Works[0]
	user := s.listen(phm01, 30*time.Minute)
	s.fsys.remove(phm01, time.Now())
	s.scan()
	s.prune()
	var n int
	if err := s.b.DB.Reader().QueryRow("SELECT count(*) FROM work_library WHERE work_id = ?", book).Scan(&n); err != nil || n != 0 {
		t.Fatalf("unavailable book listed %d times (%v)", n, err)
	}
	s.fsys.write(phm01, phm01, old)
	s.scan()
	s.holds(phm01, book, phm01)
	if got := s.position(user, book); got != 30*time.Minute {
		t.Fatalf("after restoration: %v, want 30m", got)
	}
}

func (s shelf) prune() {
	s.t.Helper()
	s.b.Write(func(ctx context.Context, tx *store.Tx) error {
		_, err := tx.ExecContext(ctx, `UPDATE media_file SET gone_at = 1 WHERE status = 'gone'`)
		return err
	})
	if err := s.s.pruneGone(ctx); err != nil {
		s.t.Fatal(err)
	}
}

// Simulate an interruption after finding a missing file but before
// identification has rebuilt the book.
func TestDeletingAMissingPartKeepsTheRest(t *testing.T) {
	for _, name := range []string{"prune", "delete missing"} {
		t.Run(name, func(t *testing.T) {
			s := newShelf(t, phm01, phm02)
			v, _ := s.book(phm01)
			gone := s.file(phm02)
			s.fsys.remove(phm02, time.Now())
			s.b.Write(func(ctx context.Context, tx *store.Tx) error { return s.b.MarkGone(ctx, tx, gone) })
			if name == "prune" {
				s.prune()
			} else if err := s.b.Catalog.DeleteMissing(ctx, gone); err != nil {
				t.Fatal(err)
			}
			s.scan()
			s.holds(phm01, v.Works[0], phm01)
			s.settled()
		})
	}
}

// A part moved into another book's folder joins that book, and the book
// it left stays playable from the parts still there.
func TestPartMovedToAnotherBookKeepsBoth(t *testing.T) {
	const moved = "Andy Weir/The Martian/02.mp3"
	s := newShelf(t, phm01, phm02, martian1)
	v, _ := s.book(phm01)
	phm := v.Works[0]
	v, _ = s.book(martian1)
	martian := v.Works[0]
	part := s.file(phm02)

	s.fsys.rename(phm02, moved, time.Now())
	s.scan()
	if got := s.file(moved); got != part {
		t.Fatalf("the moved part is %v, want %v", got, part)
	}
	s.holds(phm01, phm, phm01)
	s.holds(martian1, martian, martian1, moved)
	s.settled()
}
