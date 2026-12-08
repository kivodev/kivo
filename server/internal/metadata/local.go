package metadata

import (
	"cmp"
	"context"
	"fmt"
	"io"
	"log/slog"
	"maps"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/mmcdole/kivo/internal/catalog"
	"github.com/mmcdole/kivo/internal/parse"
)

// Local artwork names, as media servers conventionally name them.
var (
	localArtworkNames = map[string][]string{
		artworkPoster:   {"poster", "folder", "cover"},
		artworkBackdrop: {"fanart", "backdrop", "background"},
		artworkLogo:     {"logo", "clearlogo"},
	}
	localArtworkExts = []string{".jpg", ".jpeg", ".png", ".webp"}
)

// local is what the files next to a work's media say about it.
type local struct {
	nfo     *nfo                 // the most recently changed NFO, or nil
	artwork map[string]localFile // the artwork to use, by kind
	cover   *embeddedCover       // a book's embedded cover, used as its poster when no image file is found
}

// localFile is a file next to the media, inside a library folder.
type localFile struct {
	folder, rel string // the library folder, and the slash-separated path under it
	mtime       time.Time
}

func (f localFile) origin() string { return filepath.Join(f.folder, filepath.FromSlash(f.rel)) }

// read reads the file through os.Root, so no path can escape the library
// folder. It refuses a file over the artwork size cap. Its errors name the
// file, and a refresh's stored error keeps that text.
func (f localFile) read() ([]byte, error) {
	r, err := os.OpenRoot(f.folder)
	if err != nil {
		return nil, err
	}
	defer r.Close()
	file, err := r.Open(filepath.FromSlash(f.rel))
	if err != nil {
		return nil, err
	}
	defer file.Close()
	b, err := io.ReadAll(io.LimitReader(file, maxImageBytes+1))
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", f.origin(), err)
	}
	if len(b) > maxImageBytes {
		return nil, fmt.Errorf("%w: %s is over %d bytes", ErrBadImage, f.rel, maxImageBytes)
	}
	return b, nil
}

// fromLocal finds a work's NFO and artwork next to its files, in a library
// that uses local metadata. Several files may describe one work, such as an
// NFO beside each version, or the work's folder appearing under more than
// one of the library's folders. The most recently changed file wins.
func (s *Service) fromLocal(ctx context.Context, w catalog.Work) (local, error) {
	out := local{artwork: map[string]localFile{}}
	rows, err := s.q.LocalFiles(ctx, w.ID)
	if err != nil {
		return out, err
	}
	byFolder := map[string][]string{}
	for _, r := range rows {
		byFolder[r.FolderPath] = append(byFolder[r.FolderPath], r.RelPath)
	}
	for folder, files := range byFolder {
		if err := s.scanLocal(w, folder, files, &out); err != nil {
			// Reporting an unreachable folder is scan's job. Its files just
			// don't count this time.
			slog.WarnContext(ctx, "metadata: local metadata skipped", "folder", folder, "err", err)
		}
	}
	return out, nil
}

func (s *Service) scanLocal(w catalog.Work, folderPath string, files []string, out *local) error {
	r, err := os.OpenRoot(folderPath)
	if err != nil {
		return err
	}
	defer r.Close()
	d := dirs{r: r, folder: folderPath, list: map[string]map[string]string{}}

	switch w.Kind {
	case catalog.KindMovie, catalog.KindVideo:
		for _, f := range files {
			dir, base := splitMedia(f)
			own := dir != "." // folder-wide names only count in the work's own folder
			d.nfo(out, dir, base+".nfo")
			if own {
				d.nfo(out, dir, "movie.nfo")
			}
			d.standardArtwork(out, dir, base, own)
		}
	case catalog.KindSeries, catalog.KindSeason:
		for _, folder := range seriesFolders(files) {
			if w.Kind == catalog.KindSeason {
				d.artwork(out, artworkPoster, folder, fmt.Sprintf("season%02d-poster", w.Number))
				if w.Number == 0 {
					d.artwork(out, artworkPoster, folder, "season-specials-poster")
				}
				continue
			}
			d.nfo(out, folder, "tvshow.nfo")
			d.standardArtwork(out, folder, "", true)
		}
	case catalog.KindEpisode:
		for _, f := range files {
			dir, base := splitMedia(f)
			d.nfo(out, dir, base+".nfo")
			d.artwork(out, artworkStill, dir, base+"-thumb")
		}
	case catalog.KindBook:
		d.bookCovers(out, files)
	}
	return nil
}

func (d *dirs) standardArtwork(out *local, dir, base string, includeFolderNames bool) {
	for kind, names := range localArtworkNames {
		for _, n := range names {
			if base != "" {
				d.artwork(out, kind, dir, base+"-"+n)
			}
			if includeFolderNames {
				d.artwork(out, kind, dir, n)
			}
		}
	}
}

// splitMedia splits a media file's path into its folder and its name
// without the extension.
func splitMedia(rel string) (dir, base string) {
	name := path.Base(rel)
	return path.Dir(rel), strings.TrimSuffix(name, path.Ext(name))
}

// seriesFolders returns the top-level folders under the library folder
// that hold a series' files. A series is its top-level folder.
func seriesFolders(files []string) []string {
	var out []string
	for _, f := range files {
		top, _, nested := strings.Cut(f, "/")
		if nested && !slices.Contains(out, top) {
			out = append(out, top)
		}
	}
	return out
}

// dirs looks up files case-insensitively, listing each folder only once.
type dirs struct {
	r      *os.Root
	folder string
	list   map[string]map[string]string // folder → lowercase name → actual name
}

// entries returns the regular files in dir keyed by lowercase name, reading
// the folder at most once.
func (d *dirs) entries(dir string) map[string]string {
	names, ok := d.list[dir]
	if ok {
		return names
	}
	names = map[string]string{}
	if f, err := d.r.Open(filepath.FromSlash(dir)); err == nil {
		entries, _ := f.ReadDir(-1)
		f.Close()
		for _, e := range entries {
			if e.Type().IsRegular() {
				names[strings.ToLower(e.Name())] = e.Name()
			}
		}
	}
	d.list[dir] = names
	return names
}

// find returns the file named name in dir, ignoring case.
func (d *dirs) find(dir, name string) (localFile, bool) {
	actual, ok := d.entries(dir)[strings.ToLower(name)]
	if !ok {
		return localFile{}, false
	}
	rel := path.Join(dir, actual)
	info, err := d.r.Stat(filepath.FromSlash(rel))
	if err != nil || !info.Mode().IsRegular() {
		return localFile{}, false
	}
	return localFile{folder: d.folder, rel: rel, mtime: info.ModTime()}, true
}

// bookImages lists the names a cover image can have in a book's folder.
// An image named after the folder also counts.
var bookImages = []string{"cover", "folder", "poster"}

// bookCovers finds a book's covers in its folder. It looks for an image
// with a cover name or named after the folder, else any image there. Each
// one found is offered as a choice. It reads no NFO from a book's folder,
// because the ones audiobook tools write are plain text.
func (d *dirs) bookCovers(out *local, files []string) {
	seen := map[string]bool{}
	for _, f := range files {
		folder := cmp.Or(parse.BookFolder(f), ".")
		if seen[folder] {
			continue
		}
		seen[folder] = true
		names := append(slices.Clone(bookImages), path.Base(folder))
		if folder == "." { // a one-file book directly in the library folder
			_, base := splitMedia(f)
			names = []string{base}
		}
		for _, n := range names {
			d.artwork(out, artworkPoster, folder, n)
		}
		if _, ok := out.artwork[artworkPoster]; !ok && folder != "." {
			d.anyImage(out, folder)
		}
	}
}

// anyImage picks the first image by name in dir as a book's cover when no
// named cover was found.
func (d *dirs) anyImage(out *local, dir string) {
	for _, lower := range slices.Sorted(maps.Keys(d.entries(dir))) {
		if !slices.Contains(localArtworkExts, path.Ext(lower)) {
			continue
		}
		f, ok := d.find(dir, lower)
		if !ok {
			continue
		}
		out.artwork[artworkPoster] = f
		return
	}
}

// nfo reads the NFO at dir/name, and keeps it if it is the newest so far.
func (d *dirs) nfo(out *local, dir, name string) {
	f, ok := d.find(dir, name)
	if !ok || (out.nfo != nil && !f.mtime.After(out.nfo.mtime)) {
		return
	}
	file, err := d.r.Open(filepath.FromSlash(f.rel))
	if err != nil {
		return
	}
	defer file.Close()
	n, err := parseNFO(file)
	if err != nil {
		slog.Warn("metadata: unreadable NFO", "file", f.origin(), "err", err)
		return
	}
	n.mtime = f.mtime
	out.nfo = n
}

// artwork looks for dir/name with each artwork extension, and makes it the
// kind's artwork if it is the newest so far. Newest wins in every conflict,
// whether between two names in one folder or between two library folders.
func (d *dirs) artwork(out *local, kind, dir, name string) {
	for _, ext := range localArtworkExts {
		f, ok := d.find(dir, name+ext)
		if !ok {
			continue
		}
		if cur, have := out.artwork[kind]; !have || f.mtime.After(cur.mtime) {
			out.artwork[kind] = f
		}
	}
}
