package catalog

import (
	"cmp"
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"time"

	"github.com/mmcdole/kivo/internal/catalog/dbq"
	"github.com/mmcdole/kivo/internal/id"
	"github.com/mmcdole/kivo/internal/media"
	"github.com/mmcdole/kivo/internal/store"
)

// VideoTrack returns the file's first video track that isn't cover art.
func (f File) VideoTrack() (media.Track, bool) {
	for _, t := range f.Tracks {
		if media.TrackKind(t.Type) != media.Video {
			continue
		}
		if m := t.Media(); !m.AttachedPicture {
			return m, true
		}
	}
	return media.Track{}, false
}

// ProbeSummary is what probing a file found, besides tracks, chapters and
// attachments.
type ProbeSummary struct {
	Container string
	Duration  time.Duration
	Start     time.Duration // the first timestamp, which is zero for most files but often not for MPEG-TS
	Bitrate   int
	EdgeHash  []byte
	OSHash    uint64
	// Tags are the container's tags, keyed by media.ProbeResult's names.
	// Books are described from them.
	Tags map[string]string
}

// Probe is everything probing a file found, as SetProbe stores it.
type Probe struct {
	Summary     ProbeSummary
	Tracks      []Track // embedded tracks, ordered by stream index
	Chapters    []Chapter
	Attachments []Attachment
}

// Track is one audio, video or subtitle track embedded in a file.
type Track struct {
	ID              id.ID  // what clients choose the track by
	Index           int    // the container's stream index
	Type            string // video, audio or subtitle
	Codec           string
	Language        string
	Title           string
	Default         bool
	Forced          bool
	HearingImpaired bool
	Info            json.RawMessage // everything else the probe found, as media.Track's JSON
}

// Media returns the track as probing described it, with catalog's canonical
// column fields applied when set on top of t.Info.
func (t Track) Media() media.Track {
	var m media.Track
	if err := json.Unmarshal(t.Info, &m); err != nil {
		m = media.Track{}
	}
	m.Index = t.Index
	m.Kind = cmp.Or(media.TrackKind(t.Type), m.Kind)
	m.Codec = cmp.Or(media.Codec(t.Codec), m.Codec)
	m.Language = cmp.Or(t.Language, m.Language)
	m.Title = cmp.Or(t.Title, m.Title)
	m.Default = t.Default || m.Default
	m.Forced = t.Forced || m.Forced
	m.HearingImpaired = t.HearingImpaired || m.HearingImpaired
	return m
}

// Track sources, as media_track.source records them.
const (
	SourceEmbedded   = "embedded"
	SourceExternal   = "external" // a subtitle file next to the video in the library
	SourceDownloaded = "downloaded"
)

// Chapter is one chapter of a file.
type Chapter struct {
	Index      int
	Start, End time.Duration
	Title      string
}

// Attachment is a file a container carries besides its tracks, such as a
// font for its styled subtitles.
type Attachment struct {
	Kind     AttachmentKind // judged from its bytes
	Filename string
	MimeType string // as the container declares it
	Size     int64
	SHA256   string // lowercase hex
}

// AttachmentKind is what an attachment holds.
type AttachmentKind string

// The attachment kinds.
const (
	AttachmentFont  AttachmentKind = "font"
	AttachmentImage AttachmentKind = "image"
	AttachmentOther AttachmentKind = "other"
)

// SetProbe stores a file's probe results if the file is still at the
// generation that was probed. Otherwise it changes nothing and returns
// ErrStale. It replaces the file's embedded tracks, chapters and
// attachments. An embedded track keeps its ID when the file had a track of
// the same type and codec at the same stream index, so re-probing an
// unchanged file keeps every ID a client holds.
func (c *Catalog) SetProbe(ctx context.Context, tx *store.Tx, file id.ID, gen int64, p Probe) error {
	q := dbq.New(tx)
	if err := setSummary(ctx, q, file, gen, p.Summary); err != nil {
		return err
	}
	if err := setTracks(ctx, q, file, p.Tracks); err != nil {
		return err
	}
	if err := setChapters(ctx, q, file, p.Chapters); err != nil {
		return err
	}
	if err := setAttachments(ctx, q, file, p.Attachments); err != nil {
		return err
	}
	return c.refreshFiles(ctx, tx, []id.ID{file}) // work_library holds copies of the runtime and video keys
}

// setSummary stores a file's probe summary if it's still at generation gen.
func setSummary(ctx context.Context, q *dbq.Queries, file id.ID, gen int64, p ProbeSummary) error {
	n, err := q.SetProbe(ctx, dbq.SetProbeParams{
		ID: file, Generation: gen, Container: nullString(p.Container),
		DurationMs: sql.NullInt64{Int64: p.Duration.Milliseconds(), Valid: p.Duration > 0},
		Bitrate:    nullInt(p.Bitrate), StartMs: p.Start.Milliseconds(), EdgeHash: p.EdgeHash,
		OsHash: sql.NullInt64{Int64: int64(p.OSHash), Valid: p.OSHash != 0}, Tags: tagsJSON(p.Tags),
	})
	if err != nil {
		return err
	}
	if n > 0 {
		return nil
	}
	if _, err := q.GetFile(ctx, file); err != nil {
		return notFound(err)
	}
	return fmt.Errorf("%w: file %s", ErrStale, file)
}

// setTracks replaces a file's embedded tracks. A track found again with the
// same type and codec at its stream index keeps its ID.
func setTracks(ctx context.Context, q *dbq.Queries, file id.ID, tracks []Track) error {
	old, err := q.EmbeddedTracks(ctx, file)
	if err != nil {
		return err
	}
	type key struct {
		index      int64
		typ, codec string
	}
	keep := map[key]id.ID{}
	for _, t := range tracks {
		keep[key{int64(t.Index), t.Type, t.Codec}] = id.ID{}
	}
	var stale []id.ID
	for _, o := range old {
		k := key{o.StreamIndex.Int64, o.Type, o.Codec}
		if _, ok := keep[k]; ok {
			keep[k] = o.ID
		} else {
			stale = append(stale, o.ID)
		}
	}
	if len(stale) > 0 {
		if err := q.DeleteTracks(ctx, id.Set(stale...)); err != nil {
			return err
		}
	}
	for _, t := range tracks {
		info := nullString(string(t.Info))
		if same := keep[key{int64(t.Index), t.Type, t.Codec}]; !same.IsZero() {
			err = q.UpdateEmbeddedTrack(ctx, dbq.UpdateEmbeddedTrackParams{
				ID: same, Language: nullString(t.Language), Title: nullString(t.Title), IsDefault: t.Default,
				Forced: t.Forced, HearingImpaired: t.HearingImpaired, Info: info,
			})
		} else {
			err = q.InsertEmbeddedTrack(ctx, dbq.InsertEmbeddedTrackParams{
				ID: id.New(), FileID: file, StreamIndex: sql.NullInt64{Int64: int64(t.Index), Valid: true}, Type: t.Type,
				Codec: t.Codec, Language: nullString(t.Language), Title: nullString(t.Title), IsDefault: t.Default,
				Forced: t.Forced, HearingImpaired: t.HearingImpaired, Info: info,
			})
		}
		if err != nil {
			return err
		}
	}
	return nil
}

func setChapters(ctx context.Context, q *dbq.Queries, file id.ID, chapters []Chapter) error {
	if err := q.DeleteChapters(ctx, file); err != nil {
		return err
	}
	for _, ch := range chapters {
		err := q.InsertChapter(ctx, dbq.InsertChapterParams{
			FileID: file, Idx: int64(ch.Index), StartMs: ch.Start.Milliseconds(), EndMs: ch.End.Milliseconds(),
			Title: nullString(ch.Title),
		})
		if err != nil {
			return err
		}
	}
	return nil
}

func setAttachments(ctx context.Context, q *dbq.Queries, file id.ID, attachments []Attachment) error {
	if err := q.DeleteAttachments(ctx, file); err != nil {
		return err
	}
	for i, a := range attachments {
		err := q.InsertAttachment(ctx, dbq.InsertAttachmentParams{
			FileID: file, Idx: int64(i), Kind: string(a.Kind), Filename: a.Filename, MimeType: nullString(a.MimeType),
			Size: a.Size, Sha256: a.SHA256,
		})
		if err != nil {
			return err
		}
	}
	return nil
}

// tagsJSON returns a file's tags as they are stored: a JSON object, or NULL
// when there are none.
func tagsJSON(tags map[string]string) sql.NullString {
	if len(tags) == 0 {
		return sql.NullString{}
	}
	b, _ := json.Marshal(tags)
	return sql.NullString{String: string(b), Valid: true}
}

func tagsOf(s sql.NullString) map[string]string {
	var out map[string]string
	if s.Valid {
		_ = json.Unmarshal([]byte(s.String), &out) // written by tagsJSON
	}
	return out
}

// AttachmentLibraries returns the libraries holding a file that carries an
// attachment with this SHA-256, in lowercase hex. It decides who may fetch
// the attachment.
func (c *Catalog) AttachmentLibraries(ctx context.Context, sha256 string) ([]id.ID, error) {
	return c.q.AttachmentLibraries(ctx, sha256)
}
