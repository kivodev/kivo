package catalog

import (
	"cmp"
	"context"
	"database/sql"
	"errors"
	"fmt"
	"path/filepath"
	"time"

	"github.com/mmcdole/kivo/internal/catalog/dbq"
	"github.com/mmcdole/kivo/internal/id"
	"github.com/mmcdole/kivo/internal/store"
)

// File is a media file with its probe results.
type File struct {
	ID, Folder, Library id.ID
	FolderPath, RelPath string
	Size                int64
	MTime               time.Time
	Generation          int64
	Present             bool
	Probe               ProbeSummary
	Tracks              []Track        // embedded tracks, ordered by stream index
	SubtitleFiles       []SubtitleFile // external subtitles, then downloaded ones, each ordered by path
	Chapters            []Chapter
	Attachments         []Attachment
}

// Path is where the file is on disk.
func (f File) Path() string {
	return filepath.Join(f.FolderPath, filepath.FromSlash(f.RelPath))
}

// FileStatus is whether a file is at its path, as the last scan found it.
type FileStatus string

// The file statuses.
const (
	FilePresent FileStatus = "present"
	FileGone    FileStatus = "gone" // a scan didn't find it; kept until it returns or is pruned
)

// FileObservation is what a scan saw at a path.
type FileObservation struct {
	RelPath string
	Size    int64
	MTime   time.Time
}

// FileState is a file after UpsertFiles. Changed means the file is new or
// its content changed, so it needs probing at this generation.
type FileState struct {
	ID         id.ID
	RelPath    string
	Generation int64
	Changed    bool
}

// FileRef is a file's identity and presence, which a scan uses to mark
// files gone.
type FileRef struct {
	ID      id.ID
	RelPath string
	Present bool
}

// UpsertFiles records what a scan saw under a folder. A new file, or a file
// whose size or modification time changed, gets a new generation and comes
// back Changed so it is probed. A gone file seen again at its path becomes
// present again. UpsertFiles returns ErrNotFound for a folder that is being
// removed or whose library is being deleted.
func (c *Catalog) UpsertFiles(ctx context.Context, tx *store.Tx, folder id.ID, obs []FileObservation) ([]FileState, error) {
	q := dbq.New(tx)
	if active, err := q.FolderActive(ctx, folder); err != nil || active == 0 {
		return nil, notFound(cmp.Or(err, sql.ErrNoRows))
	}
	out := make([]FileState, 0, len(obs))
	var returned []id.ID
	for _, o := range obs {
		mtime := o.MTime.UnixMilli()
		cur, err := q.FileByPath(ctx, dbq.FileByPathParams{FolderID: folder, RelPath: o.RelPath})
		switch {
		case errors.Is(err, sql.ErrNoRows):
			f := id.New()
			err := q.InsertFile(ctx, dbq.InsertFileParams{ID: f, FolderID: folder, RelPath: o.RelPath, Size: o.Size, Mtime: mtime})
			if err != nil {
				return nil, fmt.Errorf("record %s: %w", o.RelPath, err)
			}
			out = append(out, FileState{ID: f, RelPath: o.RelPath, Generation: 1, Changed: true})
			continue
		case err != nil:
			return nil, fmt.Errorf("record %s: %w", o.RelPath, err)
		}
		changed := cur.Size != o.Size || cur.Mtime != mtime
		gen := cur.Generation
		if changed || FileStatus(cur.Status) == FileGone {
			gen, err = q.UpdateFileStat(ctx, dbq.UpdateFileStatParams{ID: cur.ID, Size: o.Size, Mtime: mtime, Bump: changed})
			if err != nil {
				return nil, fmt.Errorf("record %s: %w", o.RelPath, err)
			}
			if FileStatus(cur.Status) == FileGone {
				returned = append(returned, cur.ID)
			}
		}
		out = append(out, FileState{ID: cur.ID, RelPath: o.RelPath, Generation: gen, Changed: changed})
	}
	if err := c.refreshFiles(ctx, tx, returned); err != nil {
		return nil, err
	}
	return out, nil
}

// MarkGone hides files that a scan found missing from folder. Their rows
// stay until deleted, so a file that moved or comes back keeps everything
// attached to it. A file is marked only while it's still present at the
// path it was missing from. A file that a probe has meanwhile moved to its
// new path stays present.
func (c *Catalog) MarkGone(ctx context.Context, tx *store.Tx, folder id.ID, files []FileRef) error {
	q := dbq.New(tx)
	now := sql.NullInt64{Int64: time.Now().UnixMilli(), Valid: true}
	var gone []id.ID
	for _, f := range files {
		n, err := q.MarkGone(ctx, dbq.MarkGoneParams{Now: now, ID: f.ID, FolderID: folder, RelPath: f.RelPath})
		if err != nil {
			return err
		}
		if n > 0 {
			gone = append(gone, f.ID)
		}
	}
	return c.refreshFiles(ctx, tx, gone)
}

// DeleteFiles deletes files for good, with every version they're part of.
// The works stay until DeleteEmptyWorks finds them with nothing left.
func (c *Catalog) DeleteFiles(ctx context.Context, tx *store.Tx, files []id.ID) error {
	if len(files) == 0 {
		return nil
	}
	q := dbq.New(tx)
	versions, works, err := versionsOfFiles(ctx, q, files)
	if err != nil {
		return err
	}
	if err := deleteVersions(ctx, q, versions); err != nil {
		return err
	}
	if err := q.DeleteFiles(ctx, id.Set(files...)); err != nil {
		return err
	}
	return c.refreshLibraries(ctx, tx, works)
}

// DeleteMissing deletes one missing file at an admin's request, in its own
// write. Like DeleteFiles, it deletes every version the file is part of. It
// returns ErrPresent if the file is present again, even if the admin saw it
// missing.
func (c *Catalog) DeleteMissing(ctx context.Context, file id.ID) error {
	err := c.db.Write(ctx, func(ctx context.Context, tx *store.Tx) error {
		q := dbq.New(tx)
		f, err := q.GetFile(ctx, file)
		if err != nil {
			return notFound(err)
		}
		if FileStatus(f.MediaFile.Status) == FilePresent {
			return fmt.Errorf("%w: file %s", ErrPresent, file)
		}
		return c.DeleteFiles(ctx, tx, []id.ID{file})
	})
	return err
}

// DeleteAllMissing deletes every file that is missing when an admin asks,
// as DeleteMissing does for one file. It deletes one library's files, or
// every library's when lib is the zero ID. It writes one batch at a time.
// It deletes the files that went missing at or before the moment it's
// called, including that millisecond.
func (c *Catalog) DeleteAllMissing(ctx context.Context, lib id.ID) error {
	now := time.Now()
	err := c.db.Drain(ctx, func(ctx context.Context, tx *store.Tx) (int, error) {
		return c.pruneGone(ctx, tx, lib, now)
	})
	return err
}

// PruneGone deletes one batch of the files gone at or before t, as
// DeleteFiles does, and returns how many it deleted. It is a store.Drain
// step.
func (c *Catalog) PruneGone(ctx context.Context, tx *store.Tx, t time.Time) (int, error) {
	return c.pruneGone(ctx, tx, id.ID{}, t)
}

// pruneGone is PruneGone for one library, or for every library when lib is
// the zero ID.
func (c *Catalog) pruneGone(ctx context.Context, tx *store.Tx, lib id.ID, t time.Time) (int, error) {
	files, err := dbq.New(tx).GoneBatch(ctx, dbq.GoneBatchParams{
		Before: t.UnixMilli(), AnyLibrary: lib.IsZero(), Library: lib, Limit: store.BatchSize,
	})
	if err != nil {
		return 0, err
	}
	return len(files), c.DeleteFiles(ctx, tx, files)
}

// Relink merges a newly found file into a missing file with the same
// content, as long as the missing file is still at from's folder and path
// (and still gone if from wasn't present). Otherwise it returns ErrStale so
// a concurrent probe stores found as a new file. The missing file keeps its
// ID, and with it its versions and everything attached. It takes the found
// file's place on disk, and the found file's row is deleted.
func (c *Catalog) Relink(ctx context.Context, tx *store.Tx, from File, found id.ID) error {
	q := dbq.New(tx)
	g, err := q.GetFile(ctx, from.ID)
	if err != nil {
		return notFound(err)
	}
	f, err := q.GetFile(ctx, found)
	if err != nil {
		return notFound(err)
	}
	v, err := q.VersionsOfFiles(ctx, id.Set(found))
	if err != nil {
		return err
	}
	if len(v) > 0 {
		return fmt.Errorf("%w: the found file already belongs to a version", ErrInvalid)
	}
	if g.MediaFile.FolderID != from.Folder || g.MediaFile.RelPath != from.RelPath ||
		(!from.Present && FileStatus(g.MediaFile.Status) != FileGone) {
		return fmt.Errorf("%w: file %s moved or returned", ErrStale, from.ID)
	}
	if f.LibraryID != g.LibraryID {
		// A version's parts stay in one library, so a move across libraries
		// must not carry versions with other parts along.
		parts, err := partsWith(ctx, q, from.ID)
		if err != nil {
			return err
		}
		if parts > 1 {
			return fmt.Errorf("%w: a multi-part version can't move to another library", ErrInvalid)
		}
	}
	if err := q.DeleteFiles(ctx, id.Set(found)); err != nil {
		return err
	}
	err = q.MoveFile(ctx, dbq.MoveFileParams{ID: from.ID, FolderID: f.MediaFile.FolderID, RelPath: f.MediaFile.RelPath, Size: f.MediaFile.Size, Mtime: f.MediaFile.Mtime})
	if err != nil {
		return err
	}
	return c.refreshFiles(ctx, tx, []id.ID{from.ID})
}

// partsWith counts the parts of the version a file belongs to.
func partsWith(ctx context.Context, q *dbq.Queries, file id.ID) (int, error) {
	vs, err := q.VersionsOfFiles(ctx, id.Set(file))
	if err != nil || len(vs) == 0 {
		return 0, err
	}
	parts, err := q.VersionParts(ctx, vs[0])
	return len(parts), err
}

// File returns a file with its probe results.
func (c *Catalog) File(ctx context.Context, file id.ID) (File, error) {
	row, err := c.q.GetFile(ctx, file)
	if err != nil {
		return File{}, notFound(err)
	}
	f := fileFrom(row.MediaFile, row.FolderPath, row.LibraryID)
	tracks, err := c.q.ListTracks(ctx, file)
	if err != nil {
		return File{}, err
	}
	for _, t := range tracks {
		if t.Source != SourceEmbedded {
			f.SubtitleFiles = append(f.SubtitleFiles, SubtitleFile{
				ID: t.ID, RelPath: t.RelPath.String, Format: SubtitleFormat(t.RelPath.String),
				Language: t.Language.String, Title: t.Title.String, Default: t.IsDefault, Forced: t.Forced,
				HearingImpaired: t.HearingImpaired, Downloaded: t.Source == SourceDownloaded,
			})
			continue
		}
		f.Tracks = append(f.Tracks, Track{
			ID: t.ID, Index: int(t.StreamIndex.Int64), Type: t.Type, Codec: t.Codec, Language: t.Language.String,
			Title: t.Title.String, Default: t.IsDefault, Forced: t.Forced, HearingImpaired: t.HearingImpaired,
			Info: []byte(t.Info.String),
		})
	}
	chapters, err := c.q.ListChapters(ctx, file)
	if err != nil {
		return File{}, err
	}
	for _, ch := range chapters {
		f.Chapters = append(f.Chapters, Chapter{
			Index: int(ch.Idx), Start: time.Duration(ch.StartMs) * time.Millisecond,
			End: time.Duration(ch.EndMs) * time.Millisecond, Title: ch.Title.String,
		})
	}
	attachments, err := c.q.ListAttachments(ctx, file)
	if err != nil {
		return File{}, err
	}
	for _, a := range attachments {
		f.Attachments = append(f.Attachments, Attachment{
			Kind: AttachmentKind(a.Kind), Filename: a.Filename, MimeType: a.MimeType.String, Size: a.Size, SHA256: a.Sha256,
		})
	}
	return f, nil
}

// Generation cheaply reads a file's current generation. It returns
// ErrNotFound when the file has no row.
func (c *Catalog) Generation(ctx context.Context, file id.ID) (int64, error) {
	gen, err := c.q.FileGeneration(ctx, file)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, fmt.Errorf("%w: file %s", ErrNotFound, file)
	}
	return gen, err
}

// Generations reads the current generation of each given file that still
// has a row.
func (c *Catalog) Generations(ctx context.Context, files []id.ID) (map[id.ID]int64, error) {
	rows, err := c.q.FileGenerations(ctx, id.Set(files...))
	gens := make(map[id.ID]int64, len(rows))
	for _, r := range rows {
		gens[r.ID] = r.Generation
	}
	return gens, err
}

// FilesByHash returns the files with this size and edge hash, whether
// present or gone. These are the files a moved file may have been. Tracks,
// chapters and attachments aren't loaded.
func (c *Catalog) FilesByHash(ctx context.Context, size int64, edgeHash []byte) ([]File, error) {
	rows, err := c.q.FilesByHash(ctx, dbq.FilesByHashParams{Size: size, EdgeHash: edgeHash})
	if err != nil {
		return nil, err
	}
	out := make([]File, 0, len(rows))
	for _, r := range rows {
		out = append(out, fileFrom(r.MediaFile, r.FolderPath, r.LibraryID))
	}
	return out, nil
}

func fileFrom(r dbq.MediaFile, folderPath string, lib id.ID) File {
	return File{
		ID: r.ID, Folder: r.FolderID, Library: lib, FolderPath: folderPath, RelPath: r.RelPath,
		Size: r.Size, MTime: time.UnixMilli(r.Mtime), Generation: r.Generation, Present: FileStatus(r.Status) == FilePresent,
		Probe: ProbeSummary{
			Container: r.Container.String, Duration: time.Duration(r.DurationMs.Int64) * time.Millisecond,
			Start: time.Duration(r.StartMs) * time.Millisecond, Bitrate: int(r.Bitrate.Int64), EdgeHash: r.EdgeHash, OSHash: uint64(r.OsHash.Int64),
			Tags: tagsOf(r.Tags),
		},
	}
}

// FilesUnder returns the files at or below dir, whether present or gone,
// ordered by path. dir is relative to the folder, and "" or "." means the
// whole folder.
func (c *Catalog) FilesUnder(ctx context.Context, folder id.ID, dir string) ([]FileRef, error) {
	if dir == "." {
		dir = ""
	}
	rows, err := c.q.FilesUnder(ctx, dbq.FilesUnderParams{FolderID: folder, Dir: dir})
	if err != nil {
		return nil, err
	}
	return fileRefs(rows), nil
}

// FilesIn returns the files directly in dir, whether present or gone,
// ordered by path. dir is relative to the folder, and "" or "." means its
// top level.
func (c *Catalog) FilesIn(ctx context.Context, folder id.ID, dir string) ([]FileRef, error) {
	if dir == "." {
		dir = ""
	}
	rows, err := c.q.FilesIn(ctx, dbq.FilesInParams{FolderID: folder, Dir: dir})
	if err != nil {
		return nil, err
	}
	return fileRefs(rows), nil
}

// fileRefRow is the row type that the FilesUnder and FilesIn queries return.
type fileRefRow = struct {
	ID      id.ID
	RelPath string
	Status  string
}

func fileRefs[R ~fileRefRow](rows []R) []FileRef {
	out := make([]FileRef, len(rows))
	for i, r := range rows {
		r := fileRefRow(r)
		out[i] = FileRef{ID: r.ID, RelPath: r.RelPath, Present: FileStatus(r.Status) == FilePresent}
	}
	return out
}

// Subjects returns a display name for each ID that tasks work on:
//   - a file is named by the item it plays, or by its path until it's
//     matched;
//   - a work is named by its title, and an episode as "Series · S1 · E2";
//   - a library folder is named by its path;
//   - a library is named by its name.
//
// IDs that name none of these are left out.
func (c *Catalog) Subjects(ctx context.Context, ids []id.ID) (map[id.ID]string, error) {
	rows, err := c.q.Subjects(ctx, id.Set(ids...))
	if err != nil {
		return nil, err
	}
	out := make(map[id.ID]string, len(rows))
	for _, r := range rows {
		switch {
		case WorkKind(r.Kind) == KindEpisode && r.Series != "":
			out[r.ID] = fmt.Sprintf("%s · S%d · E%d", r.Series, r.ParentNumber.Int64, r.Number.Int64)
		case WorkKind(r.Kind) == KindSeason && r.Series != "":
			out[r.ID] = r.Series + " · " + r.Title
		case r.Title != "":
			out[r.ID] = r.Title
		default:
			out[r.ID] = r.Path
		}
	}
	return out, nil
}
