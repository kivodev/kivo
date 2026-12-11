package playback

import (
	"cmp"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"slices"
	"strconv"
	"sync"
	"time"

	"github.com/mmcdole/kivo/internal/auth"
	"github.com/mmcdole/kivo/internal/catalog"
	"github.com/mmcdole/kivo/internal/delivery"
	"github.com/mmcdole/kivo/internal/events"
	"github.com/mmcdole/kivo/internal/id"
	"github.com/mmcdole/kivo/internal/markers"
	"github.com/mmcdole/kivo/internal/playback/dbq"
	"github.com/mmcdole/kivo/internal/store"
	"github.com/mmcdole/kivo/internal/tasks"
	"github.com/mmcdole/kivo/internal/users"
)

// The tasks playback runs.
const (
	TaskPrepareDownloads = "prepare-downloads" // prepares each download's subtitle, then its conversion
	taskPruneDownloads   = "prune-downloads"   // removes expired downloads each night
)

const (
	// keepDownload is how long a download stays on the server after it's
	// ready or failed, unless its app reports that it has the download
	// sooner.
	keepDownload = 7 * 24 * time.Hour
	// downloadAttempts is how many times a download whose file can't be
	// read is tried, each on a later pass, before it fails.
	downloadAttempts = 3
	// progressEvery is how often a download's owner is told that its
	// preparation progressed.
	progressEvery = 10 * time.Second
)

// Downloads plans, prepares and serves downloads. They are kept in the
// database, so a restart doesn't lose them. A task finds them there and
// prepares them. Downloads plans the way Service does and holds no play.
type Downloads struct {
	planner *planner
	deps    Deps
	db      *store.DB
	q       *dbq.Queries
	tasks   tasks.Enqueuer

	// mu guards preparing and the fields of each preparation in it, and
	// attempts.
	mu sync.Mutex
	// preparing holds the downloads this process is preparing now, by ID.
	preparing map[id.ID]*preparation
	// attempts counts the tries at each download whose file couldn't be
	// read.
	attempts map[id.ID]int
}

// NewDownloads returns the downloads of the server whose plays s runs.
// They're planned with the same collaborators as its plays, and prepared
// on tasks.
func NewDownloads(s *Service, tasks tasks.Enqueuer) *Downloads {
	return &Downloads{
		planner: s.planner, deps: s.deps, db: s.db, q: dbq.New(s.db.Reader()), tasks: tasks,
		preparing: map[id.ID]*preparation{}, attempts: map[id.ID]int{},
	}
}

// DownloadRequest is what a client asks to download. Videos use a named
// quality from delivery.DownloadQualities or delivery.DefaultDownloadQuality
// when omitted. Books always keep their original files.
type DownloadRequest struct {
	Work          id.ID                 `json:"work"`
	Version       id.ID                 `json:"version,omitzero"`   // zero means the same version a play would pick
	AudioTrack    *id.ID                `json:"audio,omitempty"`    // nil means choose by preference
	SubtitleTrack *id.ID                `json:"subtitle,omitempty"` // nil means choose by preference; the zero ID means off
	Caps          delivery.Capabilities `json:"capabilities"`       // what the client plays offline
	Settings      delivery.Settings     `json:"settings"`
	Quality       string                `json:"quality"`
}

// DownloadState is where a download is on the server.
type DownloadState string

const (
	DownloadQueued    DownloadState = "queued"    // waiting for its turn
	DownloadPreparing DownloadState = "preparing" // its subtitle or conversion is being made
	DownloadReady     DownloadState = "ready"     // its files can be fetched
	DownloadFailed    DownloadState = "failed"    // failed with a reason; Retry asks for it again
)

// DownloadStatus is a download as its app sees it.
type DownloadStatus struct {
	ID, Work, Version id.ID
	Quality           string
	State             DownloadState
	Progress          float64          // when preparing, a fraction from 0 to 1
	Remaining         time.Duration    // when preparing, about how long is left; zero until known
	Reason            delivery.Refusal // when failed, why
	// Decision says how each choice is in the download: a track inside its
	// file, with its stream index there, or its own file fetched with it.
	Decision delivery.Decision
	Duration time.Duration
	Parts    []DownloadPart
	// Size is the total bytes of every part. It's exact (SizeExact) once
	// the download is ready, and for an original sent as it is. Until a
	// conversion is ready, it's an estimate from the quality's cap.
	Size              int64
	SizeExact         bool
	Chapters          []catalog.Chapter
	Markers           []markers.Marker
	ExternalSubtitles []ExternalSubtitle // the subtitle tracks it delivers as files
	Expires           time.Time          // once ready or failed, when the server deletes its copy
}

// DownloadPart is one of a download's files. Its size and validators are
// known once the download is ready.
type DownloadPart struct {
	Duration time.Duration
	Type     string // the content type the file is served with
	Size     int64
	ETag     string // a strong ETag, for resuming by range
	SHA256   string // a conversion's hash, to check what was fetched
}

// KeptVersion is a version of a work a client keeps downloaded, for the
// availability check.
type KeptVersion struct{ Work, Version id.ID }

// preparation is a download this process is preparing. Its fields are
// guarded by Downloads' mu.
type preparation struct {
	user     id.ID
	started  time.Time     // when the conversion began; zero before that
	reached  time.Duration // how far the conversion has got
	total    time.Duration
	cancel   context.CancelFunc
	removed  bool // the app removed the download, so cancelling isn't a failure
	notified time.Time
	done     chan struct{} // closed once the preparation has stopped
}

// progressLocked returns how far a preparation has got and about how long
// it has left. The time left is the time taken so far, scaled, and is
// only given once the preparation has run long enough to tell. The caller
// holds s.mu.
func (p *preparation) progressLocked(now time.Time) (float64, time.Duration) {
	if p.started.IsZero() || p.total <= 0 {
		return 0, 0
	}
	done := min(1, float64(p.reached)/float64(p.total))
	took := now.Sub(p.started)
	if done < 0.01 || took < 10*time.Second {
		return done, 0
	}
	return done, time.Duration(float64(took) * (1 - done) / done)
}

// Tasks returns the downloads' tasks, for cmd/kivo to add. Downloads are
// prepared in the order they were asked for, at low OS priority, two at a
// time when an accelerator encodes video and one at a time on the CPU.
// They don't count against the server's video transcode limit. Expired
// downloads are removed each night.
func (s *Downloads) Tasks() []tasks.Task {
	return []tasks.Task{
		{Name: TaskPrepareDownloads, Schedule: tasks.OnDemand, Unstoppable: true,
			Work: tasks.Items{Pending: s.q.OpenDownloads, Do: s.prepare, Limit: s.preparingAtOnce}},
		{Name: taskPruneDownloads, Schedule: tasks.Nightly, Maintenance: true, Work: tasks.Func(s.Prune)},
	}
}

// downloader checks that a viewer may download a work.
func (s *Downloads) downloader(ctx context.Context, v users.Viewer, user, work id.ID) (users.User, error) {
	if ok, err := s.planner.visible(ctx, v, work); err != nil {
		return users.User{}, err
	} else if !ok {
		return users.User{}, fmt.Errorf("%w: work %s", ErrNotFound, work)
	}
	return s.deps.Users.User(ctx, user)
}

// own returns one of the user's downloads. Anyone else's download
// returns ErrNotFound, the same as a missing one.
func (s *Downloads) own(ctx context.Context, user, download id.ID) (dbq.Download, error) {
	d, err := s.q.GetDownload(ctx, download)
	if errors.Is(err, sql.ErrNoRows) || err == nil && d.UserID != user {
		return dbq.Download{}, fmt.Errorf("%w: download %s", ErrNotFound, download)
	}
	if err != nil {
		return dbq.Download{}, err
	}
	return d, nil
}

// changed tells a user's clients that their downloads changed.
func (s *Downloads) changed(user id.ID) {
	s.deps.Events.Publish(events.Event{Kind: events.DownloadsChanged, Scope: events.Scope{User: user}})
}

// asksFor reports whether two requests ask for the same download: the
// same version and tracks of the work, at the same quality, with the same
// settings. What the device plays isn't compared, since an app reports it
// anew each time it asks, and differently after an update.
func (r DownloadRequest) asksFor(o DownloadRequest) bool {
	same := func(a, b *id.ID) bool { return a == nil && b == nil || a != nil && b != nil && *a == *b }
	quality := func(name string) delivery.DownloadQuality {
		q, _ := delivery.DownloadQualityNamed(cmp.Or(name, delivery.DefaultDownloadQuality))
		return q
	}
	return r.Work == o.Work && r.Version == o.Version && same(r.AudioTrack, o.AudioTrack) && same(r.SubtitleTrack, o.SubtitleTrack) &&
		quality(r.Quality) == quality(o.Quality) && r.Settings == o.Settings
}

// sameDownload finds the newest of a device's downloads of a work, newest
// first, that asked for what r asks for.
func sameDownload(rows []dbq.Download, r DownloadRequest) (dbq.Download, bool) {
	for _, d := range rows {
		var asked DownloadRequest
		if err := json.Unmarshal([]byte(d.Request), &asked); err == nil && asked.asksFor(r) {
			return d, true
		}
	}
	return dbq.Download{}, false
}

// Request asks for a download of a work for an app. It's decided the same
// way as streaming, but always as whole files. The app gets the original
// when it plays the original and the original is no larger than the
// quality's estimate. Otherwise it gets a conversion to MP4. A download
// that needs work on the server (a conversion, or a subtitle to prepare)
// is queued, and the queue survives restarts. Other downloads are ready at
// once. Asking again for the same download, as an app does when an answer
// was lost or its user tapped twice, returns the same download, however
// close together the asks arrive.
func (s *Downloads) Request(ctx context.Context, p auth.Caller, v users.Viewer, r DownloadRequest) (DownloadStatus, error) {
	if p.Session.IsZero() {
		return DownloadStatus{}, ErrNotFound // a download belongs to a session, and an API key has none
	}
	user, err := s.downloader(ctx, v, p.User, r.Work)
	if err != nil {
		return DownloadStatus{}, err
	}
	request, err := json.Marshal(r)
	if err != nil {
		return DownloadStatus{}, err
	}
	rows, err := s.q.SameDownload(ctx, dbq.SameDownloadParams{SessionID: p.Session, WorkID: r.Work})
	if err != nil {
		return DownloadStatus{}, err
	}
	if same, ok := sameDownload(rows, r); ok {
		return s.status(ctx, same)
	}
	c, planned, err := s.planAsked(ctx, user, r)
	if err != nil {
		return DownloadStatus{}, err
	}
	now := time.Now()
	row := dbq.Download{
		ID: id.New(), UserID: p.User, SessionID: p.Session, WorkID: r.Work, VersionID: c.version.ID, Request: string(request), Delivered: planned,
		State: string(DownloadReady), CreatedAt: now.UnixMilli(), QueuedAt: now.UnixMilli(),
	}
	prepare := s.needsPreparing(ctx, c)
	if prepare {
		row.State = string(DownloadQueued)
	} else {
		row.SettledAt = sql.NullInt64{Int64: now.UnixMilli(), Valid: true}
	}
	stored, inserted, err := s.store(ctx, row, r, prepare)
	if err != nil {
		return DownloadStatus{}, err
	}
	if !inserted {
		return s.status(ctx, stored)
	}
	slog.InfoContext(ctx, "playback: download", "work", r.Work, "version", c.version.ID, "client", p.Name, "quality", c.input.Quality.Name,
		"delivery", c.decision.Delivery, "summary", c.decision.Summary(), "prepare", prepare)
	if prepare {
		s.changed(p.User)
	}
	return s.status(ctx, row)
}

// store stores a new download, and asks for its preparation when
// it needs it, unless the same download was stored while this one was
// planned. Writes take turns, so the first stored is the one, and it's
// returned instead.
func (s *Downloads) store(ctx context.Context, row dbq.Download, r DownloadRequest, prepare bool) (stored dbq.Download, inserted bool, err error) {
	stored = row
	err = s.db.Write(ctx, func(ctx context.Context, tx *store.Tx) error {
		q := dbq.New(tx)
		rows, err := q.SameDownload(ctx, dbq.SameDownloadParams{SessionID: row.SessionID, WorkID: row.WorkID})
		if err != nil {
			return err
		}
		if same, ok := sameDownload(rows, r); ok {
			stored = same
			return nil
		}
		if err := q.InsertDownload(ctx, dbq.InsertDownloadParams{
			ID: row.ID, UserID: row.UserID, SessionID: row.SessionID, WorkID: row.WorkID, VersionID: row.VersionID, Request: row.Request, Delivered: row.Delivered,
			State: row.State, CreatedAt: row.CreatedAt, QueuedAt: row.QueuedAt, SettledAt: row.SettledAt,
		}); err != nil {
			return err
		}
		if prepare {
			s.enqueue(tx, row.ID)
		}
		inserted = true
		return nil
	})
	return stored, inserted, err
}

// enqueue asks for a download's preparation once tx commits.
func (s *Downloads) enqueue(tx *store.Tx, download id.ID) {
	tx.AfterCommit(func() { s.tasks.Enqueue(TaskPrepareDownloads, download) })
}

// Retry asks again for a download that failed. It decides the
// download again, since the files may have changed, and puts it at the
// back of the line. Any other download is returned unchanged.
func (s *Downloads) Retry(ctx context.Context, p auth.Caller, v users.Viewer, download id.ID) (DownloadStatus, error) {
	d, err := s.own(ctx, p.User, download)
	if err != nil {
		return DownloadStatus{}, err
	}
	if DownloadState(d.State) != DownloadFailed {
		return s.status(ctx, d)
	}
	var r DownloadRequest
	if err := json.Unmarshal([]byte(d.Request), &r); err != nil {
		return DownloadStatus{}, err
	}
	user, err := s.downloader(ctx, v, p.User, r.Work)
	if err != nil {
		return DownloadStatus{}, err
	}
	c, planned, err := s.planAsked(ctx, user, r)
	if err != nil {
		return DownloadStatus{}, err
	}
	now := time.Now().UnixMilli()
	was := d.State
	d.VersionID, d.Delivered, d.QueuedAt, d.State, d.SettledAt = c.version.ID, planned, now, string(DownloadReady), sql.NullInt64{Int64: now, Valid: true}
	prepare := s.needsPreparing(ctx, c)
	if prepare {
		d.State, d.SettledAt = string(DownloadQueued), sql.NullInt64{}
	}
	d.Reason = sql.NullString{}
	err = s.db.Write(ctx, func(ctx context.Context, tx *store.Tx) error {
		n, err := dbq.New(tx).ReplanDownload(ctx, dbq.ReplanDownloadParams{
			ID: d.ID, Was: was, VersionID: d.VersionID, Delivered: d.Delivered, State: d.State, QueuedAt: d.QueuedAt, SettledAt: d.SettledAt,
		})
		if err == nil && n > 0 && prepare {
			s.enqueue(tx, d.ID)
		}
		return err
	})
	if err != nil {
		return DownloadStatus{}, err
	}
	slog.InfoContext(ctx, "playback: download retried", "work", d.WorkID, "delivery", c.decision.Delivery)
	if prepare {
		s.changed(p.User)
	}
	return s.status(ctx, d)
}

// List lists the downloads the server keeps for the caller's session,
// newest first. An app reattaches to them after a relaunch or a server
// restart. An API key has none.
func (s *Downloads) List(ctx context.Context, p auth.Caller) ([]DownloadStatus, error) {
	rows, err := s.q.SessionDownloads(ctx, p.Session)
	if err != nil {
		return nil, err
	}
	out := make([]DownloadStatus, 0, len(rows))
	for _, d := range rows {
		st, err := s.status(ctx, d)
		if errors.Is(err, catalog.ErrNotFound) {
			continue // the files are gone; the nightly prune and the availability check handle it
		}
		if err != nil {
			return nil, err
		}
		out = append(out, st)
	}
	return out, nil
}

// Status returns one of the user's downloads.
func (s *Downloads) Status(ctx context.Context, p auth.Caller, download id.ID) (DownloadStatus, error) {
	d, err := s.own(ctx, p.User, download)
	if err != nil {
		return DownloadStatus{}, err
	}
	return s.status(ctx, d)
}

// status is a download as its app sees it, from what it delivers and its
// files, subtitles and markers as they are now. Once it's ready, a
// subtitle delivered external that couldn't be extracted isn't in it.
func (s *Downloads) status(ctx context.Context, d dbq.Download) (DownloadStatus, error) {
	dl, files, err := s.kept(ctx, d)
	if err != nil {
		return DownloadStatus{}, err
	}
	out := DownloadStatus{ID: d.ID, Work: d.WorkID, Version: d.VersionID, Quality: dl.Quality, State: DownloadState(d.State), Decision: dl.decision()}
	out.ExternalSubtitles = s.planner.externalSubtitles(ctx, files[0], s.planner.styledOf(ctx, files[0]), out.Decision.Tracks)
	for i, t := range out.Decision.Tracks {
		if t.Delivery == delivery.External && out.State == DownloadReady &&
			!slices.ContainsFunc(out.ExternalSubtitles, func(x ExternalSubtitle) bool { return x.Track == t.Track && x.Ready }) {
			out.Decision.Tracks[i] = delivery.TrackDecision{Type: t.Type, Track: t.Track, Index: t.Index, Selected: t.Selected, Reason: delivery.ReasonSubtitlePreparing}
		}
	}
	if d.Reason.Valid {
		out.Reason = delivery.Refusal(d.Reason.String)
	}
	if d.SettledAt.Valid {
		out.Expires = time.UnixMilli(d.SettledAt.Int64).Add(keepDownload)
	}
	out.Chapters, out.Markers = s.deps.Markers.Markers(ctx, d.WorkID, files)
	out.Duration = duration(files)
	for i, f := range files {
		part := DownloadPart{Duration: f.Probe.Duration, Type: "video/mp4"}
		if dl.Delivery == delivery.File {
			part.Size, part.Type = f.Size, mimeType(f.Probe.Container, f.RelPath)
			if fi, err := os.Stat(f.Path()); err == nil {
				part.Size, part.ETag = fi.Size(), fileETag(fi)
			}
		} else if made := dl.Parts[i]; made.SHA256 != "" {
			part.Size, part.ETag, part.SHA256 = made.Size, `"`+made.SHA256+`"`, made.SHA256
		}
		out.Size += part.Size
		out.Parts = append(out.Parts, part)
	}
	out.SizeExact = out.State == DownloadReady || dl.Delivery == delivery.File
	if out.State != DownloadReady {
		out.Size = dl.Size
	}
	if out.State == DownloadQueued || out.State == DownloadPreparing {
		s.mu.Lock()
		p := s.preparing[d.ID]
		if p != nil {
			out.State = DownloadPreparing
			out.Progress, out.Remaining = p.progressLocked(time.Now())
		}
		s.mu.Unlock()
		if p == nil {
			// This process isn't preparing it, so it's in line, or back in
			// line after a restart.
			out.State = DownloadQueued
		}
	}
	return out, nil
}

// Delete deletes one of the user's downloads on the server, once
// its app has every file or no longer wants it. Its preparation stops,
// and once it has, its conversion is deleted.
func (s *Downloads) Delete(ctx context.Context, p auth.Caller, download id.ID) error {
	d, err := s.own(ctx, p.User, download)
	if err != nil {
		return err
	}
	if err := s.db.Write(ctx, func(ctx context.Context, tx *store.Tx) error {
		_, err := dbq.New(tx).DeleteDownload(ctx, d.ID)
		return err
	}); err != nil {
		return err
	}
	s.mu.Lock()
	prep := s.preparing[d.ID]
	if prep != nil {
		prep.removed = true
		prep.cancel()
	}
	delete(s.attempts, d.ID)
	s.mu.Unlock()
	if prep != nil {
		select {
		case <-prep.done:
		case <-ctx.Done():
			return ctx.Err()
		}
	}
	if err := s.deps.Transcoder.DeleteDownload(d.ID.String()); err != nil {
		return err
	}
	return nil
}

// Prune deletes downloads that became ready or failed more than
// keepDownload ago, with their conversions. It also deletes any conversion
// that has no download. It's the nightly "Clean downloads" task.
func (s *Downloads) Prune(ctx context.Context) error {
	expired, err := s.pruneExpired(ctx, time.Now().Add(-keepDownload).UnixMilli())
	if err != nil {
		return err
	}
	orphans, err := s.pruneOrphans(ctx)
	if err != nil {
		return err
	}
	if removed := expired + orphans; removed > 0 {
		slog.InfoContext(ctx, "playback: removed expired downloads", "count", removed)
	}
	return nil
}

func (s *Downloads) pruneExpired(ctx context.Context, before int64) (int, error) {
	removed := 0
	for {
		expired, err := s.q.ExpiredDownloads(ctx, dbq.ExpiredDownloadsParams{Before: sql.NullInt64{Int64: before, Valid: true}, Limit: store.BatchSize})
		if err != nil || len(expired) == 0 {
			return removed, err
		}
		if err := s.db.Write(ctx, func(ctx context.Context, tx *store.Tx) error {
			for _, d := range expired {
				if _, err := dbq.New(tx).DeleteDownload(ctx, d); err != nil {
					return err
				}
			}
			return nil
		}); err != nil {
			return removed, err
		}
		for _, d := range expired {
			if err := s.deps.Transcoder.DeleteDownload(d.String()); err != nil {
				return removed, err
			}
		}
		removed += len(expired)
	}
}

func (s *Downloads) pruneOrphans(ctx context.Context) (int, error) {
	names, err := s.deps.Transcoder.Downloads()
	if err != nil {
		return 0, err
	}
	parsed := make(map[string]id.ID, len(names))
	var kept []id.ID
	for _, n := range names {
		if d, err := id.Parse(n); err == nil {
			parsed[n] = d
			kept = append(kept, d)
		}
	}
	known, err := s.q.DownloadsAmong(ctx, id.Set(kept...))
	if err != nil {
		return 0, err
	}
	removed := 0
	for _, n := range names {
		if d, ok := parsed[n]; ok && slices.Contains(known, d) {
			continue
		}
		if err := s.deps.Transcoder.DeleteDownload(n); err != nil {
			return removed, err
		}
		removed++
	}
	return removed, nil
}

// File returns a part of one of the user's downloads, as long as
// the user may still have it (see Available). An original's part is
// returned at once. A conversion's part is returned once it's ready, and
// ErrNotReady before then.
func (s *Downloads) File(ctx context.Context, v users.Viewer, download id.ID, part int) (Media, error) {
	d, dl, files, err := s.servable(ctx, v, download)
	if err != nil {
		return Media{}, err
	}
	if part < 0 || part >= len(files) {
		return Media{}, fmt.Errorf("%w: part %d of download %s", ErrNotFound, part, download)
	}
	if dl.Delivery == delivery.File {
		f := files[part]
		fi, err := os.Stat(f.Path())
		if err != nil {
			return Media{}, err
		}
		return Media{Path: f.Path(), Type: mimeType(f.Probe.Container, f.RelPath), ETag: fileETag(fi)}, nil
	}
	made := dl.Parts[part]
	if DownloadState(d.State) != DownloadReady || made.Path == "" {
		return Media{}, fmt.Errorf("%w: download %s", ErrNotReady, download)
	}
	return Media{Path: made.Path, Type: "video/mp4", ETag: `"` + made.SHA256 + `"`}, nil
}

// Subtitle returns a subtitle of one of the user's downloads by
// the name in its delivery, the same way Service.Subtitle does for a play.
func (s *Downloads) Subtitle(ctx context.Context, v users.Viewer, download id.ID, name string) (Media, error) {
	_, _, files, err := s.servable(ctx, v, download)
	if err != nil {
		return Media{}, err
	}
	return s.planner.subtitleFile(ctx, files[0], name)
}

// servable returns one of the viewer's downloads, what it delivers and its
// files, as long as the user may still have it.
func (s *Downloads) servable(ctx context.Context, v users.Viewer, download id.ID) (dbq.Download, delivered, []catalog.File, error) {
	d, err := s.own(ctx, v.User(), download)
	if err != nil {
		return d, delivered{}, nil, err
	}
	if _, err := s.downloader(ctx, v, v.User(), d.WorkID); err != nil {
		return d, delivered{}, nil, fmt.Errorf("%w: download %s", ErrNotFound, download)
	}
	dl, files, err := s.kept(ctx, d)
	if errors.Is(err, catalog.ErrNotFound) {
		return d, dl, nil, fmt.Errorf("%w: download %s", ErrNotFound, download)
	}
	return d, dl, files, err
}

// fileETag is an original file's strong ETag, built from its current size
// and modification time on disk. A file replaced since it was scanned is
// then fetched again rather than resumed.
func fileETag(fi os.FileInfo) string {
	return `"` + strconv.FormatInt(fi.Size(), 10) + "-" + strconv.FormatInt(fi.ModTime().UnixNano(), 36) + `"`
}

// Available says whether the user may still have each download. The work
// must be visible to them, and the version must still exist as a version of
// that work. A missing work and a hidden work give the same answer.
func (s *Downloads) Available(ctx context.Context, v users.Viewer, downloads []KeptVersion) ([]bool, error) {
	out := make([]bool, len(downloads))
	for i, d := range downloads {
		ok, err := s.planner.visible(ctx, v, d.Work)
		if err != nil {
			return nil, err
		}
		if !ok {
			continue
		}
		ver, err := s.deps.Catalog.Version(ctx, d.Version)
		if errors.Is(err, catalog.ErrNotFound) {
			continue
		}
		if err != nil {
			return nil, err
		}
		out[i] = slices.Contains(ver.Works, d.Work)
	}
	return out, nil
}
