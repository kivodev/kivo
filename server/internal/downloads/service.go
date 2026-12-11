package downloads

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
	"sync"
	"time"

	"github.com/mmcdole/kivo/internal/activity"
	"github.com/mmcdole/kivo/internal/auth"
	"github.com/mmcdole/kivo/internal/catalog"
	"github.com/mmcdole/kivo/internal/delivery"
	"github.com/mmcdole/kivo/internal/downloads/dbq"
	"github.com/mmcdole/kivo/internal/events"
	"github.com/mmcdole/kivo/internal/id"
	"github.com/mmcdole/kivo/internal/markers"
	"github.com/mmcdole/kivo/internal/mediaplan"
	"github.com/mmcdole/kivo/internal/store"
	"github.com/mmcdole/kivo/internal/subtitles"
	"github.com/mmcdole/kivo/internal/tasks"
	"github.com/mmcdole/kivo/internal/transcode"
	"github.com/mmcdole/kivo/internal/users"
)

// Background tasks for downloads.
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

// Deps supplies media planning, access checks and background work.
type Deps struct {
	Planner    *mediaplan.Planner
	Users      *users.Service
	Events     *events.Bus
	Catalog    *catalog.Catalog
	Activity   *activity.Service
	Transcoder *transcode.Transcoder
	Subtitles  *subtitles.Service
	Markers    *markers.Service
	Tasks      tasks.Enqueuer
}

// Service owns the persistent queue and serves prepared downloads.
type Service struct {
	deps Deps
	db   *store.DB
	q    *dbq.Queries

	// mu guards preparing and the fields of each preparation in it, and
	// attempts.
	mu sync.Mutex
	// preparing holds the downloads this process is preparing now, by ID.
	preparing map[id.ID]*preparation
	// attempts counts the tries at each download whose file couldn't be
	// read.
	attempts map[id.ID]int
}

// New opens the download service. Tasks resume queued work after a restart.
func New(db *store.DB, d Deps) *Service {
	return &Service{db: db, deps: d, q: dbq.New(db.Reader()),
		preparing: map[id.ID]*preparation{}, attempts: map[id.ID]int{}}
}

// Request is what a client asks to download. Videos use a named
// quality from delivery.DownloadQualities or delivery.DefaultDownloadQuality
// when omitted. Books always keep their original files.
type Request struct {
	Work          id.ID                 `json:"work"`
	Version       id.ID                 `json:"version,omitzero"`   // zero means the same version a play would pick
	AudioTrack    *id.ID                `json:"audio,omitempty"`    // nil means choose by preference
	SubtitleTrack *id.ID                `json:"subtitle,omitempty"` // nil means choose by preference; the zero ID means off
	Caps          delivery.Capabilities `json:"capabilities"`       // what the client plays offline
	Settings      delivery.Settings     `json:"settings"`
	Quality       string                `json:"quality"`
}

// State is where a download is on the server.
type State string

const (
	Queued    State = "queued"    // waiting for its turn
	Preparing State = "preparing" // its subtitle or conversion is being made
	Ready     State = "ready"     // its files can be fetched
	Failed    State = "failed"    // failed with a reason; Retry asks for it again
)

// Status is a download as its app sees it.
type Status struct {
	ID, Work, Version id.ID
	Quality           string
	State             State
	Progress          float64          // when preparing, a fraction from 0 to 1
	Remaining         time.Duration    // when preparing, about how long is left; zero until known
	Reason            delivery.Refusal // when failed, why
	// Decision says how each choice is in the download: a track inside its
	// file, with its stream index there, or its own file fetched with it.
	Decision delivery.Decision
	Duration time.Duration
	Parts    []Part
	// Size is the total bytes of every part. It's exact (SizeExact) once
	// the download is ready, and for an original sent as it is. Until a
	// conversion is ready, it's an estimate from the quality's cap.
	Size              int64
	SizeExact         bool
	Chapters          []catalog.Chapter
	Markers           []markers.Marker
	ExternalSubtitles []mediaplan.ExternalSubtitle // the subtitle tracks it delivers as files
	Expires           time.Time                    // once ready or failed, when the server deletes its copy
}

// Part is one of a download's files. Its size and validators are
// known once the download is ready.
type Part struct {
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
func (s *Service) Tasks() []tasks.Task {
	return []tasks.Task{
		{Name: TaskPrepareDownloads, Schedule: tasks.OnDemand, Unstoppable: true,
			Work: tasks.Items{Pending: s.q.OpenDownloads, Do: s.prepare, Limit: s.preparingAtOnce}},
		{Name: taskPruneDownloads, Schedule: tasks.Nightly, Maintenance: true, Work: tasks.Func(s.Prune)},
	}
}

// downloader checks that a viewer may download a work.
func (s *Service) downloader(ctx context.Context, v users.Viewer, user, work id.ID) (users.User, error) {
	if ok, err := s.deps.Planner.Visible(ctx, v, work); err != nil {
		return users.User{}, err
	} else if !ok {
		return users.User{}, fmt.Errorf("%w: work %s", mediaplan.ErrNotFound, work)
	}
	return s.deps.Users.User(ctx, user)
}

// own returns one of the user's downloads. Anyone else's download
// returns mediaplan.ErrNotFound, the same as a missing one.
func (s *Service) own(ctx context.Context, user, download id.ID) (dbq.Download, error) {
	d, err := s.q.GetDownload(ctx, download)
	if errors.Is(err, sql.ErrNoRows) || err == nil && d.UserID != user {
		return dbq.Download{}, fmt.Errorf("%w: download %s", mediaplan.ErrNotFound, download)
	}
	if err != nil {
		return dbq.Download{}, err
	}
	return d, nil
}

// changed tells a user's clients that their downloads changed.
func (s *Service) changed(user id.ID) {
	s.deps.Events.Publish(events.Event{Kind: events.DownloadsChanged, Scope: events.Scope{User: user}})
}

// asksFor reports whether two requests ask for the same download: the
// same version and tracks of the work, at the same quality, with the same
// settings. What the device plays isn't compared, since an app reports it
// anew each time it asks, and differently after an update.
func (r Request) asksFor(o Request) bool {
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
func sameDownload(rows []dbq.Download, r Request) (dbq.Download, bool) {
	for _, d := range rows {
		var asked Request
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
func (s *Service) Request(ctx context.Context, p auth.Caller, v users.Viewer, r Request) (Status, error) {
	if p.Session.IsZero() {
		return Status{}, mediaplan.ErrNotFound // a download belongs to a session, and an API key has none
	}
	user, err := s.downloader(ctx, v, p.User, r.Work)
	if err != nil {
		return Status{}, err
	}
	request, err := json.Marshal(r)
	if err != nil {
		return Status{}, err
	}
	rows, err := s.q.SameDownload(ctx, dbq.SameDownloadParams{SessionID: p.Session, WorkID: r.Work})
	if err != nil {
		return Status{}, err
	}
	if same, ok := sameDownload(rows, r); ok {
		return s.status(ctx, same)
	}
	c, planned, err := s.planAsked(ctx, user, r)
	if err != nil {
		return Status{}, err
	}
	now := time.Now()
	row := dbq.Download{
		ID: id.New(), UserID: p.User, SessionID: p.Session, WorkID: r.Work, VersionID: c.Version.ID, Request: string(request), Delivered: planned,
		State: string(Ready), CreatedAt: now.UnixMilli(), QueuedAt: now.UnixMilli(),
	}
	prepare := s.needsPreparing(ctx, c)
	if prepare {
		row.State = string(Queued)
	} else {
		row.SettledAt = sql.NullInt64{Int64: now.UnixMilli(), Valid: true}
	}
	stored, inserted, err := s.store(ctx, row, r, prepare)
	if err != nil {
		return Status{}, err
	}
	if !inserted {
		return s.status(ctx, stored)
	}
	slog.InfoContext(ctx, "playback: download", "work", r.Work, "version", c.Version.ID, "client", p.Name, "quality", c.Input.Quality.Name,
		"delivery", c.Decision.Delivery, "summary", c.Decision.Summary(), "prepare", prepare)
	if prepare {
		s.changed(p.User)
	}
	return s.status(ctx, row)
}

// store stores a new download, and asks for its preparation when
// it needs it, unless the same download was stored while this one was
// planned. Writes take turns, so the first stored is the one, and it's
// returned instead.
func (s *Service) store(ctx context.Context, row dbq.Download, r Request, prepare bool) (stored dbq.Download, inserted bool, err error) {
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
func (s *Service) enqueue(tx *store.Tx, download id.ID) {
	tx.AfterCommit(func() { s.deps.Tasks.Enqueue(TaskPrepareDownloads, download) })
}

// Retry asks again for a download that failed. It decides the
// download again, since the files may have changed, and puts it at the
// back of the line. Any other download is returned unchanged.
func (s *Service) Retry(ctx context.Context, p auth.Caller, v users.Viewer, download id.ID) (Status, error) {
	d, err := s.own(ctx, p.User, download)
	if err != nil {
		return Status{}, err
	}
	if State(d.State) != Failed {
		return s.status(ctx, d)
	}
	var r Request
	if err := json.Unmarshal([]byte(d.Request), &r); err != nil {
		return Status{}, err
	}
	user, err := s.downloader(ctx, v, p.User, r.Work)
	if err != nil {
		return Status{}, err
	}
	c, planned, err := s.planAsked(ctx, user, r)
	if err != nil {
		return Status{}, err
	}
	now := time.Now().UnixMilli()
	was := d.State
	d.VersionID, d.Delivered, d.QueuedAt, d.State, d.SettledAt = c.Version.ID, planned, now, string(Ready), sql.NullInt64{Int64: now, Valid: true}
	prepare := s.needsPreparing(ctx, c)
	if prepare {
		d.State, d.SettledAt = string(Queued), sql.NullInt64{}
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
		return Status{}, err
	}
	slog.InfoContext(ctx, "playback: download retried", "work", d.WorkID, "delivery", c.Decision.Delivery)
	if prepare {
		s.changed(p.User)
	}
	return s.status(ctx, d)
}

// List lists the downloads the server keeps for the caller's session,
// newest first. An app reattaches to them after a relaunch or a server
// restart. An API key has none.
func (s *Service) List(ctx context.Context, p auth.Caller) ([]Status, error) {
	rows, err := s.q.SessionDownloads(ctx, p.Session)
	if err != nil {
		return nil, err
	}
	out := make([]Status, 0, len(rows))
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
func (s *Service) Status(ctx context.Context, p auth.Caller, download id.ID) (Status, error) {
	d, err := s.own(ctx, p.User, download)
	if err != nil {
		return Status{}, err
	}
	return s.status(ctx, d)
}

// status is a download as its app sees it, from what it delivers and its
// files, subtitles and markers as they are now. Once it's ready, a
// subtitle delivered external that couldn't be extracted isn't in it.
func (s *Service) status(ctx context.Context, d dbq.Download) (Status, error) {
	dl, files, err := s.kept(ctx, d)
	if err != nil {
		return Status{}, err
	}
	out := Status{ID: d.ID, Work: d.WorkID, Version: d.VersionID, Quality: dl.Quality, State: State(d.State), Decision: dl.decision()}
	out.ExternalSubtitles = s.deps.Planner.StoredSubtitles(ctx, files[0], out.Decision.Tracks)
	for i, t := range out.Decision.Tracks {
		if t.Delivery == delivery.External && out.State == Ready &&
			!slices.ContainsFunc(out.ExternalSubtitles, func(x mediaplan.ExternalSubtitle) bool { return x.Track == t.Track && x.Ready }) {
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
	out.Duration = mediaplan.Duration(files)
	for i, f := range files {
		part := Part{Duration: f.Probe.Duration, Type: "video/mp4"}
		if dl.Delivery == delivery.File {
			part.Size, part.Type = f.Size, mediaplan.MIMEType(f.Probe.Container, f.RelPath)
			if fi, err := os.Stat(f.Path()); err == nil {
				part.Size, part.ETag = fi.Size(), fileETag(fi)
			}
		} else if made := dl.Parts[i]; made.SHA256 != "" {
			part.Size, part.ETag, part.SHA256 = made.Size, `"`+made.SHA256+`"`, made.SHA256
		}
		out.Size += part.Size
		out.Parts = append(out.Parts, part)
	}
	out.SizeExact = out.State == Ready || dl.Delivery == delivery.File
	if out.State != Ready {
		out.Size = dl.Size
	}
	if out.State == Queued || out.State == Preparing {
		s.mu.Lock()
		p := s.preparing[d.ID]
		if p != nil {
			out.State = Preparing
			out.Progress, out.Remaining = p.progressLocked(time.Now())
		}
		s.mu.Unlock()
		if p == nil {
			// This process isn't preparing it, so it's in line, or back in
			// line after a restart.
			out.State = Queued
		}
	}
	return out, nil
}

// Delete deletes one of the user's downloads on the server, once
// its app has every file or no longer wants it. Its preparation stops,
// and once it has, its conversion is deleted.
func (s *Service) Delete(ctx context.Context, p auth.Caller, download id.ID) error {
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
