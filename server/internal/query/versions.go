// A work's versions, with their parts, tracks and chapters.

package query

import (
	"context"
	"database/sql"
	"encoding/json"
	"path"
	"slices"
	"strings"
	"time"

	"github.com/mmcdole/kivo/internal/catalog"
	"github.com/mmcdole/kivo/internal/id"
	"github.com/mmcdole/kivo/internal/media"
)

// Version is one playable copy of a work: one or more file parts.
type Version struct {
	ID      id.ID
	Library id.ID
	// Edition is the cut its files' edition tag names, such as "Final
	// Cut". It is empty for an untagged version.
	Edition  string
	Duration time.Duration
	Size     int64
	// Unavailable means a part's folder can't be reached.
	Unavailable bool
	Parts       []Part
	Works       []id.ID // the works it covers, in order
	Tracks      []Track // the first part's tracks
	// Chapters counts the chapters on the version's timeline. Each part's
	// own chapters count. In a version of several parts, a part with no
	// chapters counts as one.
	Chapters int
	// ChapterList is a book's chapters on the timeline, timed as playback
	// times them, for the book's page to list. It is empty for other kinds.
	ChapterList []Chapter
}

// Chapter is a chapter on a version's timeline.
type Chapter struct {
	Start, End time.Duration
	Title      string
}

// Part is one file of a version.
type Part struct {
	File        id.ID
	Name        string // the file's name
	Size        int64
	Duration    time.Duration
	Container   string
	Bitrate     int // bits per second
	Unavailable bool
}

// Track is one track of a version's first part.
type Track struct {
	ID     id.ID
	Source string // embedded, external (a subtitle file next to the video) or downloaded
	Media  media.Track
}

// shownVersion keeps the versions, joined as vw, that have no gone part. A
// version whose file is gone is hidden until the file returns, as a work
// whose versions are all gone is.
const shownVersion = `NOT EXISTS (SELECT 1 FROM media_file g WHERE g.version_id = vw.version_id AND g.status = 'gone')`

// versionParts is every part of each shown version of the work. An
// unreachable folder makes its part unavailable.
var versionParts = stmt("VersionParts", `
SELECT vw.version_id, coalesce(mv.edition, ''), f.id, r.library_id, f.rel_path,
  f.size, coalesce(f.container, ''), coalesce(f.duration_ms, 0),
  coalesce(f.bitrate, 0), r.reachable AS available,
  (SELECT count(*) FROM media_chapter ch WHERE ch.file_id = f.id) AS chapters
FROM work w
JOIN media_version_work vw ON vw.work_id = w.id
JOIN media_version mv ON mv.id = vw.version_id
JOIN media_file f ON f.version_id = vw.version_id
JOIN library_folder r ON r.id = f.folder_id
WHERE w.id = @work
  AND `+visible+`
  AND `+shownVersion+`
ORDER BY vw.version_id, f.part`)

// versionTracks lists the tracks of the first part of each version that
// VersionParts returns. They come in the order catalog lists a file's
// tracks: embedded tracks by stream index, then subtitle files next to the
// video, then downloaded subtitles, each by path. An embedded track's probe
// details come from media_track.info, as scan records them.
var versionTracks = stmt("VersionTracks", `
SELECT p.version_id, t.id, t.source, t.type, t.codec, coalesce(t.language, ''),
  coalesce(t.title, ''), coalesce(t.is_default, 0), coalesce(t.forced, 0), coalesce(t.hearing_impaired, 0),
  coalesce(t.info, '')
FROM work w
JOIN media_version_work vw ON vw.work_id = w.id
JOIN media_file p ON p.version_id = vw.version_id AND p.part = 1
JOIN media_track t ON t.file_id = p.id AND NOT coalesce(json_extract(t.info, '$.attached_picture'), 0) -- cover art isn't a track to show
WHERE w.id = @work
  AND `+visible+`
  AND `+shownVersion+`
ORDER BY p.version_id, t.source <> 'embedded', t.source = 'downloaded', t.stream_index, t.rel_path`)

// versionWorks lists the works that each version from VersionParts
// covers, in order.
var versionWorks = stmt("VersionWorks", `
SELECT vw.version_id, cw.work_id
FROM work w
JOIN media_version_work vw ON vw.work_id = w.id
JOIN media_version_work cw ON cw.version_id = vw.version_id
WHERE w.id = @work
  AND `+visible+`
  AND `+shownVersion+`
ORDER BY vw.version_id, cw.ord`)

// versionChapters lists a book's chapters. It returns every part of each
// version from VersionParts, in order, with one row per chapter. A part
// with no chapters gets a single row with no chapter.
var versionChapters = stmt("VersionChapters", `
SELECT vw.version_id, f.id, f.rel_path, coalesce(f.duration_ms, 0), ch.start_ms, ch.end_ms, ch.title
FROM work w
JOIN media_version_work vw ON vw.work_id = w.id
JOIN media_file f ON f.version_id = vw.version_id
LEFT JOIN media_chapter ch ON ch.file_id = f.id
WHERE w.id = @work
  AND `+visible+`
  AND `+shownVersion+`
ORDER BY vw.version_id, f.part, ch.idx`)

// versions returns the visible versions in catalog order, with each cut's best picture first.
func versions(ctx context.Context, q querier, args []any, kind catalog.WorkKind) ([]Version, error) {
	vs, err := readVersionParts(ctx, q, args)
	if err != nil || len(vs) == 0 {
		return nil, err
	}
	byID := make(map[id.ID]*Version, len(vs))
	for i := range vs {
		byID[vs[i].ID] = &vs[i]
	}
	if err := readVersionTracks(ctx, q, args, byID); err != nil {
		return nil, err
	}
	if err := readVersionWorks(ctx, q, args, byID); err != nil {
		return nil, err
	}
	if kind == catalog.KindBook {
		if err := readBookChapters(ctx, q, args, byID); err != nil {
			return nil, err
		}
	}
	slices.SortStableFunc(vs, func(a, b Version) int { return catalog.CompareVersions(a.order(), b.order()) })
	return vs, nil
}

func (v Version) order() catalog.VersionOrder {
	o := catalog.VersionOrder{Edition: v.Edition, Size: v.Size}
	if i := slices.IndexFunc(v.Tracks, func(t Track) bool { return t.Media.Kind == media.Video }); i >= 0 {
		o.Height = v.Tracks[i].Media.Height
	}
	return o
}

// Parts arrive grouped by version and ordered by part number.
func readVersionParts(ctx context.Context, q querier, args []any) ([]Version, error) {
	var out []Version
	err := each(ctx, q, versionParts, args, func(r scanner) error {
		var version, lib id.ID
		var edition, rel string
		var durationMs int64
		var available bool
		var n int
		var part Part
		if err := r.Scan(&version, &edition, &part.File, &lib, &rel, &part.Size, &part.Container, &durationMs,
			&part.Bitrate, &available, &n); err != nil {
			return err
		}
		part.Name, part.Duration, part.Unavailable = path.Base(rel), time.Duration(durationMs)*time.Millisecond, !available
		if len(out) == 0 || out[len(out)-1].ID != version {
			out = append(out, Version{ID: version, Library: lib, Edition: edition})
		}
		ver := &out[len(out)-1]
		ver.Parts = append(ver.Parts, part)
		ver.Duration += part.Duration
		ver.Size += part.Size
		ver.Unavailable = ver.Unavailable || part.Unavailable
		// A part without chapters counts as one only in a multipart version.
		if len(ver.Parts) == 1 {
			ver.Chapters = n
		} else {
			ver.Chapters = max(ver.Chapters, 1) + max(n, 1)
		}
		return nil
	})
	return out, err
}

func readVersionTracks(ctx context.Context, q querier, args []any, byID map[id.ID]*Version) error {
	return each(ctx, q, versionTracks, args, func(r scanner) error {
		var version id.ID
		var t Track
		var typ, codec, lang, title, info string
		var isDefault, forced, hearingImpaired bool
		if err := r.Scan(&version, &t.ID, &t.Source, &typ, &codec, &lang, &title, &isDefault, &forced, &hearingImpaired, &info); err != nil {
			return err
		}
		if info != "" {
			_ = json.Unmarshal([]byte(info), &t.Media)
		}
		t.Media.Kind, t.Media.Codec = media.TrackKind(typ), media.Codec(codec)
		t.Media.Language, t.Media.Title = lang, title
		t.Media.Default, t.Media.Forced, t.Media.HearingImpaired = isDefault, forced, hearingImpaired
		if v := byID[version]; v != nil {
			v.Tracks = append(v.Tracks, t)
		}
		return nil
	})
}

func readVersionWorks(ctx context.Context, q querier, args []any, byID map[id.ID]*Version) error {
	return each(ctx, q, versionWorks, args, func(r scanner) error {
		var version, work id.ID
		if err := r.Scan(&version, &work); err != nil {
			return err
		}
		if v := byID[version]; v != nil {
			v.Works = append(v.Works, work)
		}
		return nil
	})
}

// readBookChapters fills in each book version's chapters on the version's timeline,
// timed as playback times them. Each part's own chapters are shifted by the
// length of the parts before it. In a version of several parts, a part with
// no chapters becomes one chapter that spans it, named after its file.
func readBookChapters(ctx context.Context, q querier, args []any, byID map[id.ID]*Version) error {
	type row struct {
		version, file  id.ID
		relPath        string
		durationMs     int64
		startMs, endMs sql.NullInt64
		title          sql.NullString
	}
	rows, err := rowsOf(ctx, q, versionChapters, args, func(r scanner, x *row) error {
		return r.Scan(&x.version, &x.file, &x.relPath, &x.durationMs, &x.startMs, &x.endMs, &x.title)
	})
	if err != nil {
		return err
	}
	var offset time.Duration
	for i, r := range rows {
		v := byID[r.version]
		if v == nil {
			continue
		}
		switch {
		case i == 0 || r.version != rows[i-1].version:
			offset = 0
		case r.file != rows[i-1].file:
			offset += time.Duration(rows[i-1].durationMs) * time.Millisecond
		}
		ms := func(n int64) time.Duration { return offset + time.Duration(n)*time.Millisecond }
		switch {
		case r.startMs.Valid:
			v.ChapterList = append(v.ChapterList, Chapter{Start: ms(r.startMs.Int64), End: ms(r.endMs.Int64), Title: r.title.String})
		case len(v.Parts) > 1:
			name := path.Base(r.relPath)
			v.ChapterList = append(v.ChapterList, Chapter{
				Start: offset, End: ms(r.durationMs), Title: strings.TrimSuffix(name, path.Ext(name)),
			})
		}
	}
	return nil
}
