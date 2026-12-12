package api

import (
	"log/slog"
	"sync/atomic"

	"github.com/mmcdole/kivo/internal/activity"
	"github.com/mmcdole/kivo/internal/api/internal/gen"
	"github.com/mmcdole/kivo/internal/auth"
	"github.com/mmcdole/kivo/internal/catalog"
	"github.com/mmcdole/kivo/internal/config"
	"github.com/mmcdole/kivo/internal/discovery"
	"github.com/mmcdole/kivo/internal/downloads"
	"github.com/mmcdole/kivo/internal/identify"
	"github.com/mmcdole/kivo/internal/markers"
	"github.com/mmcdole/kivo/internal/mediaplan"
	"github.com/mmcdole/kivo/internal/metadata"
	"github.com/mmcdole/kivo/internal/playback"
	"github.com/mmcdole/kivo/internal/query"
	"github.com/mmcdole/kivo/internal/scan"
	"github.com/mmcdole/kivo/internal/subtitles"
	"github.com/mmcdole/kivo/internal/tasks"
	"github.com/mmcdole/kivo/internal/users"
	"github.com/mmcdole/kivo/internal/userstate"
)

// handlers satisfies the generated API by composing endpoint groups.
// Each method sees only the services of its own group.
type handlers struct {
	*identityHandlers
	libraryHandlers
	catalogHandlers
	workHandlers
	personalHandlers
	playbackHandlers
	downloadHandlers
	adminHandlers
}

var _ gen.StrictServerInterface = (*handlers)(nil)

type identityHandlers struct {
	auth      *auth.Service
	users     *users.Service
	settings  *config.Store
	discovery *discovery.Responder
	version   string
	release   releaseChecker
	basePath  string
	stopping  *atomic.Bool
}

type libraryHandlers struct {
	query    *query.Service
	scan     *scan.Scanner
	identify *identify.Identifier
	tasks    *tasks.Runner
	catalog  *catalog.Catalog
}

type catalogHandlers struct {
	query     *query.Service
	catalog   *catalog.Catalog
	metadata  *metadata.Service
	subtitles *subtitles.Service
}

type workHandlers struct {
	query    *query.Service
	catalog  *catalog.Catalog
	identify *identify.Identifier
	markers  *markers.Service
	playback *playback.Service
}

type personalHandlers struct {
	query     *query.Service
	userstate *userstate.Service
}

type playbackHandlers struct {
	playback *playback.Service
	query    *query.Service
	settings *config.Store
}

type downloadHandlers struct {
	downloads *downloads.Service
}

type adminHandlers struct {
	logs         *Logs
	settings     *config.Store
	subtitles    *subtitles.Service
	accelerators mediaplan.Accelerators
	activity     *activity.Service
	log          *slog.Logger
	errorReports errorReports
}

func (s *Server) newHandlers(d Deps) *handlers {
	return &handlers{
		identityHandlers: &s.identity,
		libraryHandlers: libraryHandlers{
			query: d.Query, scan: d.Scan, identify: d.Identify, tasks: d.Tasks, catalog: d.Catalog,
		},
		catalogHandlers: catalogHandlers{
			query: d.Query, catalog: d.Catalog, metadata: d.Metadata, subtitles: d.Subtitles,
		},
		workHandlers: workHandlers{
			query: d.Query, catalog: d.Catalog, identify: d.Identify, markers: d.Markers, playback: d.Playback,
		},
		personalHandlers: personalHandlers{query: d.Query, userstate: d.Userstate},
		playbackHandlers: playbackHandlers{playback: d.Playback, query: d.Query, settings: d.Settings},
		downloadHandlers: downloadHandlers{downloads: d.Downloads},
		adminHandlers: adminHandlers{
			logs: d.Logs, log: s.log, settings: d.Settings, subtitles: d.Subtitles,
			accelerators: d.Accelerators, activity: d.Activity,
		},
	}
}
