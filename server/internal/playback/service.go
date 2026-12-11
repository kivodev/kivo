package playback

import (
	"context"
	"sync"
	"time"

	"github.com/mmcdole/kivo/internal/activity"
	"github.com/mmcdole/kivo/internal/auth"
	"github.com/mmcdole/kivo/internal/catalog"
	"github.com/mmcdole/kivo/internal/config"
	"github.com/mmcdole/kivo/internal/events"
	"github.com/mmcdole/kivo/internal/fault"
	"github.com/mmcdole/kivo/internal/id"
	"github.com/mmcdole/kivo/internal/markers"
	"github.com/mmcdole/kivo/internal/mediaplan"
	"github.com/mmcdole/kivo/internal/previews"
	"github.com/mmcdole/kivo/internal/store"
	"github.com/mmcdole/kivo/internal/transcode"
	"github.com/mmcdole/kivo/internal/users"
	"github.com/mmcdole/kivo/internal/userstate"
)

// Service runs plays. They live in memory, so a restart ends them and the
// client starts again from its saved position.
type Service struct {
	deps    Deps
	db      *store.DB
	created time.Time

	// mu guards plays, dormant, and the fields of each play that heartbeats
	// and media requests update, stopped, reserved and starting.
	mu       sync.Mutex
	plays    map[id.ID]*play
	dormant  map[id.ID]*play       // idle direct-file plays kept past playTimeout so paused players can resume
	stopped  map[id.ID]stoppedPlay // plays an admin stopped, kept for a while so their players learn of it
	reserved int                   // video transcodes held for plays still starting
	starting map[id.ID]int         // streams held for plays still starting, per user
}

// Deps supplies the services used by live plays.
type Deps struct {
	Planner    *mediaplan.Planner
	Catalog    *catalog.Catalog
	Users      *users.Service
	Auth       *auth.Service
	Userstate  *userstate.Service
	Transcoder *transcode.Transcoder
	Settings   *config.Store
	// Markers gives a play its chapters and markers.
	Markers *markers.Service
	// Activity records each play's start.
	Activity *activity.Service
	// Previews gives the scrub previews the previews package made.
	Previews *previews.Service
	// Accelerators is what the accelerator test found.
	Accelerators mediaplan.Accelerators
	// Events receives two kinds of event:
	//   - each play that ends before the server stops, except by a
	//     fallback, so a player whose play was stopped elsewhere or
	//     expired can say so;
	//   - each change "Now playing" shows: a play started or ended, or a
	//     heartbeat reported its position.
	Events *events.Bus
}

// New returns the service.
func New(db *store.DB, d Deps) *Service {
	return &Service{
		deps: d, db: db, created: time.Now(),
		plays:    map[id.ID]*play{},
		dormant:  map[id.ID]*play{},
		stopped:  map[id.ID]stoppedPlay{},
		starting: map[id.ID]int{},
	}
}

// expiryCheck is how often Run looks for expired plays.
const expiryCheck = 30 * time.Second

// Run expires idle plays every expiryCheck, closing their jobs and saving
// their positions. It ends every play on shutdown.
func (s *Service) Run(ctx context.Context) error {
	t := time.NewTicker(expiryCheck)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			s.endAll(context.WithoutCancel(ctx))
			return nil
		case <-t.C:
			s.endExpired(ctx)
		}
	}
}

// notify tells admins that "Now playing" changed.
func (s *Service) notify() {
	s.deps.Events.Publish(events.Event{Kind: events.PlaysChanged, Scope: events.Scope{AdminOnly: true}})
}

// Ended is a play that ended, as the playEnded event tells its user's
// clients.
type Ended struct {
	Play    id.ID
	Message string // the admin's message to the viewer, when an admin stopped the play
}

var (
	// ErrNoPlay means the play is unknown, expired, or owned by someone
	// else. The cases look the same so play IDs can't be probed.
	ErrNoPlay = fault.New(fault.NotFound, "no such play")
	// ErrStreamLimit means the user is at their stream limit. The error is
	// a *StreamLimitError that lists the active plays.
	ErrStreamLimit = fault.Coded(fault.Conflict, "streamLimit", "too many streams")
	// ErrTranscodeBusy means the play needs a transcode that the server
	// can't start now but may start later. Either all of the server's
	// video transcodes are in use, or the transcode disk is full. The error
	// is a *mediaplan.RefusedError with the reason.
	ErrTranscodeBusy = fault.Coded(fault.Unavailable, "transcodeBusy", "transcoding busy")
	// ErrPlayStopped means an admin stopped the play, so its player should
	// stop rather than start it again. The error is a *StoppedError with
	// the admin's message.
	ErrPlayStopped = fault.Coded(fault.Gone, "playEnded", "play stopped by an admin")
	// ErrNoFallback means the failed play already transcoded every track on
	// the CPU, so a fallback has nothing else to try.
	ErrNoFallback = fault.Coded(fault.Conflict, "noFallback", "nothing left to fall back to")
	// ErrJobFailed means the play's transcode failed mid-stream. The
	// client reports it through Fallback.
	ErrJobFailed = fault.Coded(fault.Internal, "transcodeFailed", "the play's transcode failed")
)

// StreamLimitError lists the user's active plays, so the user can stop
// one.
type StreamLimitError struct{ Plays []Play }

func (e *StreamLimitError) Error() string { return ErrStreamLimit.Error() }

func (e *StreamLimitError) Unwrap() error { return ErrStreamLimit }

// StoppedError means a request is about a play an admin stopped. Message
// is the admin's message to the viewer, if any. It wraps ErrPlayStopped.
type StoppedError struct {
	Message string
}

func (e *StoppedError) Error() string { return ErrPlayStopped.Error() }

func (e *StoppedError) Unwrap() error { return ErrPlayStopped }
