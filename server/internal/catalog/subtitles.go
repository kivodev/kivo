// A file's external and downloaded subtitle files.

package catalog

import (
	"context"
	"fmt"
	"path"
	"slices"
	"strings"

	"github.com/mmcdole/kivo/internal/catalog/dbq"
	"github.com/mmcdole/kivo/internal/id"
	"github.com/mmcdole/kivo/internal/store"
)

// SubtitleFile is a subtitle file outside the media: an external one next
// to the video, or one downloaded for it.
type SubtitleFile struct {
	ID              id.ID  // what clients choose the track by
	RelPath         string // relative to the library folder, or to data/subtitles/ for a downloaded subtitle
	Format          string // the file's extension: srt, ass, ssa, vtt, sup or idx
	Language        string // a BCP 47 tag, when the file name gives one
	Title           string
	Default         bool
	Forced          bool
	HearingImpaired bool
	Downloaded      bool // kept in data/subtitles/
}

// SetExternalSubtitles sets a video's external subtitles, the subtitle
// files next to it. One still at its path keeps its track ID. Downloaded
// subtitles are left alone.
func (c *Catalog) SetExternalSubtitles(ctx context.Context, tx *store.Tx, file id.ID, tracks []SubtitleFile) error {
	q := dbq.New(tx)
	cur, err := q.ListTracks(ctx, file)
	if err != nil {
		return err
	}
	found := map[string]bool{}
	for _, t := range tracks {
		found[t.RelPath] = true
	}
	var gone []id.ID
	for _, t := range cur {
		if t.Source == SourceExternal && !found[t.RelPath.String] {
			gone = append(gone, t.ID)
		}
	}
	if len(gone) > 0 {
		if err := q.DeleteTracks(ctx, id.Set(gone...)); err != nil {
			return err
		}
	}
	for _, t := range tracks {
		t.Downloaded = false
		if _, err := putSubtitleFile(ctx, q, file, t); err != nil {
			return err
		}
	}
	return nil
}

// AddDownloadedSubtitle attaches a subtitle downloaded for a video, stored
// at t.RelPath under data/subtitles/, and returns its track ID.
func (c *Catalog) AddDownloadedSubtitle(ctx context.Context, tx *store.Tx, file id.ID, t SubtitleFile) (id.ID, error) {
	t.Downloaded = true
	return putSubtitleFile(ctx, dbq.New(tx), file, t)
}

// DropReplacedSubtitles removes the downloaded subtitles of a video that
// the subtitle keep replaces. Those are the ones in the same language and
// with the same forced flag. It returns them so their files can be deleted
// too.
func (c *Catalog) DropReplacedSubtitles(ctx context.Context, tx *store.Tx, file, keep id.ID) ([]SubtitleFile, error) {
	q := dbq.New(tx)
	cur, err := q.ListTracks(ctx, file)
	if err != nil {
		return nil, err
	}
	i := slices.IndexFunc(cur, func(t dbq.MediaTrack) bool { return t.ID == keep && t.Source == SourceDownloaded })
	if i < 0 {
		return nil, fmt.Errorf("%w: downloaded subtitle %s", ErrNotFound, keep)
	}
	k := cur[i]
	var out []SubtitleFile
	var gone []id.ID
	for _, t := range cur {
		if t.Source == SourceDownloaded && t.ID != keep && t.Language == k.Language && t.Forced == k.Forced {
			out = append(out, SubtitleFile{ID: t.ID, RelPath: t.RelPath.String, Language: t.Language.String, Title: t.Title.String,
				Forced: t.Forced, HearingImpaired: t.HearingImpaired, Downloaded: true})
			gone = append(gone, t.ID)
		}
	}
	if len(gone) > 0 {
		if err := q.DeleteTracks(ctx, id.Set(gone...)); err != nil {
			return nil, err
		}
	}
	return out, nil
}

func putSubtitleFile(ctx context.Context, q *dbq.Queries, file id.ID, t SubtitleFile) (id.ID, error) {
	source := SourceExternal
	if t.Downloaded {
		source = SourceDownloaded
	}
	got, err := q.PutSubtitleFile(ctx, dbq.PutSubtitleFileParams{
		ID: id.New(), FileID: file, Source: source, RelPath: nullString(t.RelPath), Codec: SubtitleCodec(t.Format),
		Language: nullString(t.Language), Title: nullString(t.Title), IsDefault: t.Default,
		Forced: t.Forced, HearingImpaired: t.HearingImpaired,
	})
	if err != nil {
		return id.ID{}, err
	}
	return got, nil
}

// SubtitleFormat returns the format of the subtitle file at a path, which
// is its extension in lowercase without the dot.
func SubtitleFormat(p string) string {
	return strings.TrimPrefix(strings.ToLower(path.Ext(p)), ".")
}

// SubtitleCodec returns the codec name a probe would give a subtitle
// format, such as subrip for srt.
func SubtitleCodec(format string) string {
	if c, ok := subtitleCodecs[format]; ok {
		return c
	}
	return format
}

var subtitleCodecs = map[string]string{
	"srt": "subrip", "vtt": "webvtt", "ass": "ass", "ssa": "ass", "sup": "hdmv_pgs_subtitle", "idx": "dvd_subtitle",
}
