// A work's versions, with their parts, tracks and chapters.

package query

import (
	"context"
	"database/sql"
	"path"
	"path/filepath"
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
	Path        string // the last known path, for admins only
	Size        int64
	Duration    time.Duration
	Container   string
	Bitrate     int // bits per second
	Unavailable bool
	// Chapters are the chapters in an episode's or a movie's file, which
	// its markers come from. Other kinds have none.
	Chapters []Chapter
}

// Track is one track of a version's first part. Fields that don't apply to
// its type are zero.
type Track struct {
	ID                 id.ID
	Type               string // video, audio or subtitle
	Source             string // embedded, external (a subtitle file next to the video) or downloaded
	Codec              string
	Language           string
	Title              string
	Default            bool
	Forced             bool
	HearingImpaired    bool
	Channels           int
	ChannelLayout      string // as ffmpeg names it: "5.1(side)"
	Width, Height      int
	Range              string // sdr, hdr10 or hlg
	DolbyVisionProfile int
	Profile            string // as the codec names it: "Main 10"
	Commentary         bool   // as the file marks it
}

// Media returns the track as a media.Track.
func (t Track) Media() media.Track {
	return media.Track{
		Kind: media.TrackKind(t.Type), Codec: media.Codec(t.Codec), Language: t.Language, Title: t.Title,
		Default: t.Default, Forced: t.Forced, HearingImpaired: t.HearingImpaired, Commentary: t.Commentary,
		Width: t.Width, Height: t.Height, Range: media.DynamicRange(t.Range), DolbyVisionProfile: t.DolbyVisionProfile, Profile: t.Profile,
		Channels: t.Channels, ChannelLayout: t.ChannelLayout,
	}
}

// shownVersion keeps the versions, joined as vw, that have no gone part. A
// version whose file is gone is hidden until the file returns, as a work
// whose versions are all gone is.
const shownVersion = `NOT EXISTS (SELECT 1 FROM media_file g WHERE g.version_id = vw.version_id AND g.status = 'gone')`

// versionParts is every part of each shown version of the work. An
// unreachable folder makes its part unavailable.
var versionParts = stmt("VersionParts", `
SELECT vw.version_id, coalesce(mv.edition, ''), f.id, r.library_id, r.path, f.rel_path,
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
  CAST(coalesce(json_extract(t.info, '$.channels'), 0) AS INTEGER),
  CAST(coalesce(json_extract(t.info, '$.width'), 0) AS INTEGER),
  CAST(coalesce(json_extract(t.info, '$.height'), 0) AS INTEGER),
  CAST(coalesce(json_extract(t.info, '$.range'), '') AS TEXT),
  CAST(coalesce(json_extract(t.info, '$.dolby_vision_profile'), 0) AS INTEGER),
  CAST(coalesce(json_extract(t.info, '$.profile'), '') AS TEXT),
  CAST(coalesce(json_extract(t.info, '$.channel_layout'), '') AS TEXT),
  CAST(coalesce(json_extract(t.info, '$.commentary'), 0) AS INTEGER) <> 0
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

// chapters fills in each version's chapters.
//
// A book's chapters go on the version's timeline, timed as playback times
// them. Each part's own chapters are shifted by the length of the parts
// before it. In a version of several parts, a part with no chapters becomes
// one chapter that spans it, named after its file.
//
// An episode's or a movie's chapters go on each part as they are in its
// file.
func chapters(ctx context.Context, q querier, args []any, kind catalog.WorkKind, vs []Version) error {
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
	byVersion := map[id.ID]*Version{}
	for i := range vs {
		byVersion[vs[i].ID] = &vs[i]
	}
	var offset time.Duration
	for i, r := range rows {
		v := byVersion[r.version]
		if v == nil {
			continue
		}
		switch {
		case i == 0 || r.version != rows[i-1].version:
			offset = 0
		case r.file != rows[i-1].file:
			offset += time.Duration(rows[i-1].durationMs) * time.Millisecond
		}
		if kind != catalog.KindBook {
			if p := partOf(v, r.file); p != nil && r.startMs.Valid {
				p.Chapters = append(p.Chapters, Chapter{
					Start: time.Duration(r.startMs.Int64) * time.Millisecond, End: time.Duration(r.endMs.Int64) * time.Millisecond, Title: r.title.String,
				})
			}
			continue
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

// covers lists the works each version covers.
func covers(ctx context.Context, q querier, args []any, vs []Version) error {
	i := 0
	return each(ctx, q, versionWorks, args, func(r scanner) error {
		var version, work id.ID
		if err := r.Scan(&version, &work); err != nil {
			return err
		}
		for i < len(vs) && vs[i].ID != version {
			i++
		}
		if i < len(vs) {
			vs[i].Works = append(vs[i].Works, work)
		}
		return nil
	})
}

// inOrder orders versions as catalog.CompareVersions does, so a cut's
// versions sit together, the best picture first.
func inOrder(vs []Version) {
	slices.SortStableFunc(vs, func(a, b Version) int { return catalog.CompareVersions(a.order(), b.order()) })
}

func (v Version) order() catalog.VersionOrder {
	o := catalog.VersionOrder{Edition: v.Edition, Size: v.Size}
	if i := slices.IndexFunc(v.Tracks, func(t Track) bool { return t.Type == "video" }); i >= 0 {
		o.Height = v.Tracks[i].Height
	}
	return o
}

// versions assembles each version from its parts and its first part's
// tracks, both in version order.
func versions(ctx context.Context, q querier, args []any, admin bool) ([]Version, error) {
	var out []Version
	chapters := map[id.ID][]int{}
	err := each(ctx, q, versionParts, args, func(r scanner) error {
		var version, lib id.ID
		var edition, folder, rel string
		var durationMs int64
		var available bool
		var n int
		var part Part
		if err := r.Scan(&version, &edition, &part.File, &lib, &folder, &rel, &part.Size, &part.Container, &durationMs,
			&part.Bitrate, &available, &n); err != nil {
			return err
		}
		part.Name, part.Duration, part.Unavailable = path.Base(rel), time.Duration(durationMs)*time.Millisecond, !available
		if admin {
			part.Path = filepath.Join(folder, rel)
		}
		if len(out) == 0 || out[len(out)-1].ID != version {
			out = append(out, Version{ID: version, Library: lib, Edition: edition})
		}
		ver := &out[len(out)-1]
		ver.Parts = append(ver.Parts, part)
		ver.Duration += part.Duration
		ver.Size += part.Size
		ver.Unavailable = ver.Unavailable || part.Unavailable
		chapters[ver.ID] = append(chapters[ver.ID], n)
		return nil
	})
	if err != nil {
		return nil, err
	}
	for i := range out {
		for _, n := range chapters[out[i].ID] {
			if n == 0 && len(out[i].Parts) > 1 {
				n = 1 // the part is a chapter, as playback times it
			}
			out[i].Chapters += n
		}
	}
	i := 0
	err = each(ctx, q, versionTracks, args, func(r scanner) error {
		var version id.ID
		var t Track
		if err := r.Scan(&version, &t.ID, &t.Source, &t.Type, &t.Codec, &t.Language, &t.Title, &t.Default, &t.Forced, &t.HearingImpaired,
			&t.Channels, &t.Width, &t.Height, &t.Range, &t.DolbyVisionProfile, &t.Profile, &t.ChannelLayout, &t.Commentary); err != nil {
			return err
		}
		for i < len(out) && out[i].ID != version {
			i++
		}
		if i < len(out) {
			out[i].Tracks = append(out[i].Tracks, t)
		}
		return nil
	})
	return out, err
}
