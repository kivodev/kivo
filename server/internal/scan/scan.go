package scan

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"path/filepath"
	"strings"
	"time"

	"github.com/mmcdole/kivo/internal/activity"
	"github.com/mmcdole/kivo/internal/catalog"
	"github.com/mmcdole/kivo/internal/config"
	"github.com/mmcdole/kivo/internal/fault"
	"github.com/mmcdole/kivo/internal/id"
	"github.com/mmcdole/kivo/internal/media"
	"github.com/mmcdole/kivo/internal/scan/dbq"
	"github.com/mmcdole/kivo/internal/store"
	"github.com/mmcdole/kivo/internal/tasks"
)

// Scanner reconciles library folders into the catalog.
type Scanner struct {
	db   *store.DB
	q    *dbq.Queries
	deps Deps
	opt  Options

	requests        *tasks.Queue[directories]
	requestDirs     func(id.ID, func(*directories))
	newNotifier     func() (notifier, error)
	watchingChanged chan struct{} // buffered 1; signals that the file watching setting was saved
	foldersChanged  chan struct{} // buffered 1; signals that a library's folders were added or removed
}

// Watched directories must be listed even when their timestamps are unchanged.
type directories map[id.ID]map[string]bool

func (d *directories) add(folder id.ID, path string) {
	if *d == nil {
		*d = directories{}
	}
	if (*d)[folder] == nil {
		(*d)[folder] = map[string]bool{}
	}
	(*d)[folder][path] = true
}

// Options configures a Scanner.
type Options struct {
	// OpenFolder opens a library folder for one run. The default is
	// catalog.OpenFolder.
	OpenFolder func(path string) (fs.FS, func() error, error)
}

// Identifier identifies the folders of files that are probed but not yet
// identified. Scanned asks for a library's to be identified now.
type Identifier interface {
	Scanned(ctx context.Context, lib catalog.Library) error
}

// Prober probes media files.
type Prober interface {
	Probe(ctx context.Context, path string) (media.ProbeResult, error)
}

// Previews asks for a probed file's preview thumbnails, in the write tx
// that stores its probe. *previews.Service implements it.
type Previews interface {
	Probed(tx *store.Tx, lib catalog.Library, file id.ID)
}

// Subtitles asks for a probed file's subtitles to be prepared, in the
// write tx that stores its probe. *subtitles.Service implements it.
type Subtitles interface {
	Probed(tx *store.Tx, lib catalog.Library, file id.ID, tracks []catalog.Track)
}

// Deps are a Scanner's collaborators.
type Deps struct {
	Catalog *catalog.Catalog
	Tasks   tasks.Enqueuer
	Prober  Prober
	// Settings turns file watching on and off. The watcher runs while the
	// setting is on.
	Settings *config.Store
	// Identifier identifies what each scan probed, once the scan ends.
	Identifier Identifier
	// Previews and Subtitles ask for the work that follows a file's probe.
	Previews  Previews
	Subtitles Subtitles
	Problems  activity.ProblemSink
}

// New returns a scanner.
func New(db *store.DB, d Deps, opt Options) *Scanner {
	if opt.OpenFolder == nil {
		opt.OpenFolder = catalog.OpenFolder
	}
	s := &Scanner{
		db: db, q: dbq.New(db.Reader()), deps: d, opt: opt,
		newNotifier: newFSNotifier, watchingChanged: make(chan struct{}, 1), foldersChanged: make(chan struct{}, 1),
	}
	s.requests = tasks.NewQueue(s.scanLibrary)
	s.requestDirs = s.requests.Add
	return s
}

// The tasks scan runs.
const (
	// TaskScanLibraries scans libraries, with each library an item. A scan
	// walks the library's folders, probes new or changed files, and asks
	// for their folders to be identified. As often as the rescan setting
	// says, the task scans every library.
	// That timed walk catches what the file watcher can't see (NFS, SMB) or
	// missed.
	TaskScanLibraries = "scan-libraries"
	taskPruneGone     = "prune-gone-files" // nightly: remove the files gone for 30 days
)

// The steps of a library's scan, as its progress names them.
const (
	StepWalk  = "walk"  // finding files, a folder at a time
	StepProbe = "probe" // reading new or changed files
)

// Tasks returns the package's tasks, for cmd/kivo to add. Two libraries
// are scanned at once. Every library is pending in every run, so the scan
// task shows no pending count.
func (s *Scanner) Tasks() []tasks.Task {
	return []tasks.Task{
		{Name: TaskScanLibraries, Schedule: tasks.Every(rescanEvery), Work: tasks.Items{
			Pending: s.libraries, Do: s.scan, Queue: s.requests,
			Limit:     func(config.Settings) int { return 2 },
			Uncounted: true, Failed: s.failed, Retry: s.retry}},
		{Name: taskPruneGone, Schedule: tasks.Nightly, Work: tasks.Func(s.pruneGone)},
	}
}

// rescanEvery is how long after a run of every library the next begins.
func rescanEvery(st config.Settings) time.Duration {
	return time.Duration(st.RescanEvery) * time.Minute
}

// libraries lists the libraries a run of every library goes through.
func (s *Scanner) libraries(ctx context.Context) ([]id.ID, error) {
	libs, err := s.deps.Catalog.Libraries(ctx)
	out := make([]id.ID, len(libs))
	for i, l := range libs {
		out[i] = l.ID
	}
	return out, err
}

// Resume asks for a scan of each library that has files a scan didn't
// probe because a restart cut it off. cmd/kivo calls it as the server
// starts.
func (s *Scanner) Resume(ctx context.Context) error {
	libs, err := s.q.Behind(ctx)
	if err != nil {
		return fmt.Errorf("find scans to resume: %w", err)
	}
	for _, lib := range libs {
		s.askAll(lib)
	}
	return nil
}

// AddLibrary creates a library through catalog and, once it's created,
// asks for its first scan. The watcher takes up its folders at once. The
// watcher also picks up EditLibrary's and DeleteLibrary's changes at once.
func (s *Scanner) AddLibrary(ctx context.Context, in catalog.LibraryInput) (id.ID, error) {
	var lib id.ID
	err := s.db.Write(ctx, func(ctx context.Context, tx *store.Tx) error {
		l, err := s.deps.Catalog.CreateLibrary(ctx, tx, in)
		if err != nil {
			return err
		}
		lib = l.ID
		tx.AfterCommit(func() {
			s.rewatch()
			s.askAll(lib)
		})
		return nil
	})
	return lib, err
}

// EditLibrary edits a library through catalog. It asks for a scan of the
// library when the edit adds folders, and for the removal of each folder
// the edit drops. A dropped folder leaves the folder list at once and isn't
// scanned again. Its files are deleted in the background (see
// catalog.TaskLibraryChanges).
func (s *Scanner) EditLibrary(ctx context.Context, lib id.ID, ch catalog.LibraryChange) error {
	return s.db.Write(ctx, func(ctx context.Context, tx *store.Tx) error {
		added, removed, err := s.deps.Catalog.UpdateLibrary(ctx, tx, lib, ch)
		if err != nil {
			return err
		}
		tx.AfterCommit(func() {
			if len(added)+len(removed) > 0 {
				s.rewatch()
			}
			if len(added) > 0 {
				s.askAll(lib)
			}
			for _, r := range removed {
				s.deps.Tasks.Enqueue(catalog.TaskLibraryChanges, r.ID)
			}
		})
		return nil
	})
}

// DeleteLibrary starts deleting a library from the catalog. The library
// leaves the library list at once, so nothing starts new work for it. Its
// files are deleted in the background (see catalog.TaskLibraryChanges).
// The files on disk are untouched.
func (s *Scanner) DeleteLibrary(ctx context.Context, lib id.ID) error {
	return s.db.Write(ctx, func(ctx context.Context, tx *store.Tx) error {
		if err := s.deps.Catalog.MarkDeleting(ctx, tx, lib); err != nil {
			return err
		}
		tx.AfterCommit(func() {
			s.rewatch()
			s.deps.Tasks.Enqueue(catalog.TaskLibraryChanges, lib)
		})
		return nil
	})
}

// ScanLibrary asks for a scan of every folder of a library. When full is true,
// every directory is listed regardless of mtime.
func (s *Scanner) ScanLibrary(ctx context.Context, lib id.ID, full bool) error {
	l, err := s.deps.Catalog.Library(ctx, lib)
	if err != nil {
		return err
	}
	if full {
		err = s.db.Write(ctx, func(ctx context.Context, tx *store.Tx) error {
			for _, f := range l.Folders {
				if err := dbq.New(tx).RequestFullWalk(ctx, f.ID); err != nil {
					return err
				}
			}
			return nil
		})
		if err != nil {
			return err
		}
	}
	s.askAll(lib)
	return nil
}

// RequestDir asks for a partial scan of one directory of a folder. dir is
// relative to the folder. The scan lists the directory itself, and below
// it only what changed. A dir of "." asks for a scan of the whole folder.
func (s *Scanner) RequestDir(ctx context.Context, folder id.ID, dir string) error {
	r, err := s.deps.Catalog.Folder(ctx, folder)
	if err != nil {
		return err
	}
	s.requestDirs(r.Library, func(d *directories) { d.add(folder, dir) })
	return nil
}

// ErrOutsideLibraries reports a path that is in no library folder.
var ErrOutsideLibraries = fault.New(fault.Invalid, "the path isn't in a library folder")

// ScanPaths asks for a partial scan of each path, which is absolute. A path
// that a scan wouldn't list, such as a file or a removed directory, stands
// for the nearest directory above it that a scan would. Nothing is asked
// for if any path is outside the library folders.
func (s *Scanner) ScanPaths(ctx context.Context, paths []string) error {
	libs, err := s.deps.Catalog.Libraries(ctx)
	if err != nil {
		return err
	}
	folders := folderPaths{}
	byID := map[id.ID]string{}
	for _, l := range libs {
		for _, f := range l.Folders {
			folders[f.Path], byID[f.ID] = f.ID, f.Path
		}
	}
	asked := directories{}
	for i, p := range paths {
		folder, rel, ok := folders.of(filepath.Clean(p))
		if !ok {
			return fault.About(ErrOutsideLibraries, fault.Field{Name: fmt.Sprintf("/paths/%d", i), Code: "invalid"})
		}
		asked.add(folder, s.nearestDir(byID[folder], rel))
	}
	for folder, dirs := range asked {
		for dir := range dirs {
			if err := s.RequestDir(ctx, folder, dir); err != nil && !errors.Is(err, catalog.ErrNotFound) {
				return err
			}
		}
	}
	return nil
}

// nearestDir returns rel, or the nearest directory above it that a scan of
// the folder would list. It is "." when the folder can't be opened, so the
// scan reports that.
func (s *Scanner) nearestDir(folder, rel string) string {
	fsys, closeFolder, err := s.opt.OpenFolder(folder)
	if err != nil {
		return "."
	}
	defer closeFolder()
	dir := "."
	if rel == dir {
		return dir
	}
	for name := range strings.SplitSeq(rel, "/") {
		if skipName(name) {
			break
		}
		if _, err := fs.Stat(fsys, join(dir, ignoreFile)); err == nil {
			break
		}
		if info, err := fs.Stat(fsys, join(dir, name)); err != nil || !info.IsDir() {
			break
		}
		dir = join(dir, name)
	}
	return dir
}

// folderPaths are the library folders by absolute path.
type folderPaths map[string]id.ID

// of returns the folder a path is in, and the path relative to it in slash
// form ("." for the folder itself).
func (f folderPaths) of(p string) (id.ID, string, bool) {
	best, bestPath := id.ID{}, ""
	for path, folder := range f {
		if (p == path || strings.HasPrefix(p, path+string(filepath.Separator))) && len(path) > len(bestPath) {
			best, bestPath = folder, path
		}
	}
	if bestPath == "" {
		return id.ID{}, "", false
	}
	rel, err := filepath.Rel(bestPath, p)
	if err != nil {
		return id.ID{}, "", false
	}
	return best, filepath.ToSlash(rel), true
}

func (s *Scanner) askAll(lib id.ID) {
	s.deps.Tasks.Enqueue(TaskScanLibraries, lib)
}

// failed lists the files that failed to probe at their generation.
func (s *Scanner) failed(ctx context.Context) ([]tasks.Failure, error) {
	rows, err := s.q.ProbeFailures(ctx)
	out := make([]tasks.Failure, len(rows))
	for i, r := range rows {
		out[i] = tasks.Failure{Item: r.ID, Reason: r.ProbeError.String, At: time.UnixMilli(r.Mtime)}
	}
	return out, err
}

// retry forgets why the given files failed to probe, or why every file
// failed when none are given. It returns the files' libraries, whose scans
// then probe the files again.
func (s *Scanner) retry(ctx context.Context, files ...id.ID) ([]id.ID, error) {
	if len(files) == 0 {
		failed, err := s.q.ProbeFailures(ctx)
		if err != nil {
			return nil, err
		}
		for _, f := range failed {
			files = append(files, f.ID)
		}
	}
	libs, err := s.q.FileLibraries(ctx, id.Set(files...))
	if err != nil {
		return nil, err
	}
	err = store.Batches(ctx, s.db, files, func(ctx context.Context, tx *store.Tx, batch []id.ID) error {
		return dbq.New(tx).ForgetProbeFailed(ctx, id.Set(batch...))
	})
	return libs, err
}

const pruneAfter = 30 * 24 * time.Hour

// pruneGone deletes files gone for 30 days, with their versions. Then it
// removes empty works, retaining those with user data for when files return.
func (s *Scanner) pruneGone(ctx context.Context) error {
	before := time.Now().Add(-pruneAfter)
	files, err := s.db.Drain(ctx, func(ctx context.Context, tx *store.Tx) (int64, error) {
		return s.deps.Catalog.PruneGone(ctx, tx, before)
	})
	// A season emptied by one pass is deleted by the next pass, and its
	// series by the pass after.
	var works int64
	for err == nil {
		var n int64
		n, err = s.db.Drain(ctx, s.deps.Catalog.DeleteEmptyWorks)
		works += n
		if n == 0 {
			break
		}
	}
	if files > 0 || works > 0 {
		tasks.Summarize(ctx, fmt.Sprintf("Removed %d missing files and %d empty titles", files, works))
	}
	return err
}
