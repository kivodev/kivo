package api

import (
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/mmcdole/kivo/internal/api/internal/gen"
)

// listDirectories lists a directory's subdirectories, linked ones too, without
// hidden ones or files. A relative path is invalid, and a missing one is
// not found. The picker starts at a root it can list: / or a drive.
func TestListDirectories(t *testing.T) {
	dir := t.TempDir()
	for _, d := range []string{"b", "a", ".hidden"} {
		if err := os.Mkdir(filepath.Join(dir, d), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(dir, "file.mkv"), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(dir, "a"), filepath.Join(dir, "c")); err != nil {
		t.Fatal(err)
	}
	dirs, err := listDirectories(dir)
	if err != nil || !slices.Equal(dirs, []gen.Directory{{Name: "a", Path: filepath.Join(dir, "a")}, {Name: "b", Path: filepath.Join(dir, "b")}, {Name: "c", Path: filepath.Join(dir, "c")}}) {
		t.Errorf("listing %v %v", dirs, err)
	}
	checkProblem := func(label string, err error, wantStatus int, wantCode string) {
		t.Helper()
		p, ok := problemFor(err)
		if !ok || p.status != wantStatus || p.code != wantCode {
			t.Errorf("%s: got (%v, %v), want (%d, %s)", label, p, ok, wantStatus, wantCode)
		}
	}
	_, err = listDirectories("relative")
	checkProblem("relative", err, http.StatusBadRequest, codeInvalidRequest)
	_, err = listDirectories(filepath.Join(dir, "file.mkv"))
	checkProblem("a file", err, http.StatusBadRequest, codeInvalidRequest)
	_, err = listDirectories(filepath.Join(dir, "nope"))
	checkProblem("missing", err, http.StatusNotFound, codeNotFound)
	starts := pickerStarts()
	if len(starts) == 0 || filepath.Dir(starts[0].Path) != starts[0].Path {
		t.Fatalf("picker starts %v", starts)
	}
	if _, err := listDirectories(starts[0].Path); err != nil {
		t.Errorf("listing %s: %v", starts[0].Path, err)
	}
}
