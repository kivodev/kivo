package api

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/mmcdole/kivo/internal/api/internal/gen"
)

// directory is a directory on the server an admin may pick as a library
// folder.
type directory struct {
	Name, Path string
}

// ListDirectories browses the server's folders for the library folder
// picker, from where it starts when no path is given.
func (h *handlers) ListDirectories(_ context.Context, req gen.ListDirectoriesRequestObject) (gen.ListDirectoriesResponseObject, error) {
	dirs, err := listDirectories(deref(req.Params.Path))
	if err != nil {
		return nil, err
	}
	items := make([]gen.Directory, len(dirs))
	for i, d := range dirs {
		items[i] = gen.Directory{Name: d.Name, Path: d.Path}
	}
	return gen.ListDirectories200JSONResponse{Items: items}, nil
}

// listDirectories lists the subdirectories inside path, or where the picker
// starts when path is empty. Hidden directories are left out. Symlinks are
// followed, because a library folder may be a link.
func listDirectories(path string) ([]directory, error) {
	if path == "" {
		return pickerStarts(), nil
	}
	if !filepath.IsAbs(path) {
		return nil, invalid("path must be absolute", field("path", "invalid"))
	}
	path = filepath.Clean(path)
	if info, err := os.Stat(path); err == nil && !info.IsDir() {
		return nil, invalid("path is not a readable folder", field("path", "invalid"))
	}
	entries, err := os.ReadDir(path)
	if errors.Is(err, fs.ErrNotExist) || errors.Is(err, fs.ErrPermission) {
		return nil, errNotFound
	}
	if err != nil {
		return nil, invalid("path is not a readable folder", field("path", "invalid"))
	}
	dirs := []directory{}
	for _, e := range entries {
		if strings.HasPrefix(e.Name(), ".") {
			continue
		}
		full := filepath.Join(path, e.Name())
		if info, err := os.Stat(full); err == nil && info.IsDir() {
			dirs = append(dirs, directory{Name: e.Name(), Path: full})
		}
	}
	return dirs, nil
}
