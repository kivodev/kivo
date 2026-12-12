package main

import (
	"cmp"
	"context"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"time"

	"github.com/mmcdole/kivo/internal/activity"
	"github.com/mmcdole/kivo/internal/api"
	"github.com/mmcdole/kivo/internal/auth"
	"github.com/mmcdole/kivo/internal/catalog"
	"github.com/mmcdole/kivo/internal/config"
	"github.com/mmcdole/kivo/internal/discovery"
	"github.com/mmcdole/kivo/internal/disk"
	"github.com/mmcdole/kivo/internal/downloads"
	"github.com/mmcdole/kivo/internal/events"
	"github.com/mmcdole/kivo/internal/identify"
	"github.com/mmcdole/kivo/internal/markers"
	"github.com/mmcdole/kivo/internal/media/ffmpeg"
	"github.com/mmcdole/kivo/internal/mediaplan"
	"github.com/mmcdole/kivo/internal/metadata"
	"github.com/mmcdole/kivo/internal/playback"
	"github.com/mmcdole/kivo/internal/previews"
	"github.com/mmcdole/kivo/internal/query"
	"github.com/mmcdole/kivo/internal/scan"
	"github.com/mmcdole/kivo/internal/store"
	"github.com/mmcdole/kivo/internal/subtitles"
	"github.com/mmcdole/kivo/internal/tasks"
	"github.com/mmcdole/kivo/internal/transcode"
	"github.com/mmcdole/kivo/internal/users"
	"github.com/mmcdole/kivo/internal/userstate"
	kivoversion "github.com/mmcdole/kivo/internal/version"
	"github.com/mmcdole/kivo/web"
)

// newServer wires services in dependency order.
func newServer(ctx context.Context, boot config.Bootstrap, db *store.DB, logs *api.Logs, bus *events.Bus) (*server, error) {
	// Settings can change only after the scanner and discovery responder are wired.
	s := &server{boot: boot}
	settings, err := config.Open(ctx, db, config.Options{Changed: s.settingsChanged})
	if err != nil {
		return nil, err
	}

	tools := newMediaTools(ctx, boot)
	recorder := activity.New(db, bus)
	started := time.Now()
	s.detectAccelerators = func(ctx context.Context) {
		tools.DetectAccelerators(ctx, filepath.Join(boot.CacheDir, "media"))
		reportAcceleratorProblems(ctx, tools.Capabilities(), settings.Get().Accelerator, started, recorder.RecordProblem)
	}

	s.runner = tasks.New(db, settings, bus, tasks.Options{Ended: recorder.TaskRunEnded})
	library := catalog.New(db, bus, catalog.Options{OnPersonMerge: userstate.MovePersonInQueries})
	accounts := users.New(db)
	s.auth = auth.New(db, auth.Deps{
		Users: accounts, Settings: settings, Activity: recorder,
		OnUserCreated: userstate.CreateMyList,
	})
	state := userstate.New(db, userstate.Deps{
		Catalog: library, Settings: settings, Activity: recorder, Events: bus,
	})
	room := monitorStorage(ctx, db, boot.CacheDir, recorder)

	// Scanning and enrichment share the cache space limit.
	metadataService := metadata.New(db, metadata.Deps{
		Catalog: library, Imager: tools, Settings: settings,
		Events: bus, Tasks: s.runner, Problems: recorder.RecordProblem,
		CacheDir: boot.CacheDir, Room: room,
		ImageDir: filepath.Join(boot.DataDir, "images"),
	}, metadata.Options{
		Audible: os.Getenv("KIVO_AUDIBLE") != "false", // test-only env switch, intentionally outside server.toml
		TMDbKey: cmp.Or(boot.TMDbKey, metadata.BuiltinTMDbKey),
	})
	previewService := previews.New(db, previews.Deps{
		Catalog: library, Media: tools, Tasks: s.runner,
		CacheDir: boot.CacheDir, Room: room,
	})
	subtitleService := subtitles.New(db, subtitles.Deps{
		Catalog: library, Users: accounts, Userstate: state,
		Settings: settings, Media: tools, Tasks: s.runner,
		CacheDir: boot.CacheDir, Room: room, Problems: recorder.RecordProblem,
		SubtitleDir: filepath.Join(boot.DataDir, "subtitles"),
	})
	markerService := markers.New(db, markers.Deps{
		Catalog: library, Media: tools, Tasks: s.runner,
		CacheDir: boot.CacheDir, Room: room,
	})
	identifier := identify.New(db, identify.Deps{
		Catalog: library, Metadata: metadataService, Userstate: state,
		Activity: recorder, Tasks: s.runner, Markers: markerService,
	})
	s.scanner = scan.New(db, scan.Deps{
		Catalog: library, Tasks: s.runner, Prober: tools,
		Settings: settings, Identifier: identifier,
		Previews: previewService, Subtitles: subtitleService,
		Problems: recorder.RecordProblem,
	}, scan.Options{})

	// Playback and downloads share media planning and transcoding.
	tc, err := transcode.New(transcode.Deps{
		Media:     tools,
		Dir:       filepath.Join(boot.CacheDir, "transcode"),
		Downloads: filepath.Join(boot.CacheDir, "downloads"),
	}, transcode.Options{})
	if err != nil {
		return nil, fmt.Errorf("set up transcoding: %w", err)
	}
	planner := mediaplan.New(mediaplan.Deps{
		Catalog: library, Userstate: state, Settings: settings,
		Subtitles: subtitleService, Transcoder: tc, Accelerators: tools,
	})
	s.playback = playback.New(db, playback.Deps{
		Planner: planner, Transcoder: tc,
		Catalog: library, Users: accounts, Auth: s.auth, Userstate: state,
		Markers: markerService, Previews: previewService,
		Settings: settings, Activity: recorder, Events: bus,
	})
	downloadService := downloads.New(db, downloads.Deps{
		Planner: planner, Transcoder: tc, Tasks: s.runner,
		Catalog: library, Users: accounts, Activity: recorder, Events: bus,
		Subtitles: subtitleService, Markers: markerService,
	})

	// Registration order determines the order on the Tasks page.
	for _, task := range slices.Concat(
		s.scanner.Tasks(),
		identifier.Tasks(),
		metadataService.Tasks(),
		previewService.Tasks(),
		markerService.Tasks(),
		subtitleService.Tasks(),
		downloadService.Tasks(),
		library.Tasks(),
		recorder.Tasks(),
		databaseTasks(db, boot.BackupDir),
	) {
		s.runner.Add(task)
	}

	s.discovery = discovery.New(discovery.Deps{
		Settings: settings, Version: version, Listen: boot.Listen,
		TLS: boot.TLSCert != "", BasePath: boot.BasePath,
	})
	s.release = kivoversion.NewChecker(kivoversion.CheckOptions{Version: version, Check: boot.UpdateCheck})
	s.api, err = api.New(api.Deps{
		Users: accounts, Auth: s.auth, Userstate: state,
		Catalog: library, Query: query.New(db),
		Scan: s.scanner, Identify: identifier, Metadata: metadataService,
		Playback: s.playback, Downloads: downloadService, Accelerators: tools,
		Subtitles: subtitleService, Markers: markerService,
		Activity: recorder, Events: bus, Tasks: s.runner, Logs: logs,
		Settings: settings, Discovery: s.discovery, BasePath: boot.BasePath,
		Version: version, Release: s.release,
	}, api.Options{TrustedProxies: boot.TrustedPrefixes(), Web: web.Files()})
	if err != nil {
		return nil, fmt.Errorf("set up the API: %w", err)
	}
	return s, nil
}

// settingsChanged tells the watcher when file watching is turned on or off,
// and tells the advertisement when the server is renamed.
func (s *server) settingsChanged(was, is config.Settings) {
	if was.FileWatching != is.FileWatching {
		s.scanner.FileWatchingChanged()
	}
	if was.ServerName != is.ServerName {
		s.discovery.Renamed()
	}
}

func monitorStorage(ctx context.Context, db *store.DB, dir string, recorder *activity.Service) *disk.Room {
	if kind := db.NetworkFS(); kind != "" {
		recorder.RecordProblem(ctx, activity.Problem{
			Component: "store",
			Code:      "databaseNotLocal",
			Message:   fmt.Sprintf("The database is on a %s filesystem (%s). Network and FUSE filesystems can corrupt SQLite databases.", kind, db.Path()),
			Severity:  activity.Warning,
		})
	}
	return &disk.Room{
		Dir: dir,
		OnFull: func() {
			recorder.RecordProblem(context.Background(), activity.Problem{
				Component: "cache", Code: "cacheFull", Severity: activity.Warning,
				Message: "The cache disk is almost full. Background work is paused until space is freed.",
			})
		},
	}
}

// databaseTasks returns the server's own tasks on its database.
func databaseTasks(db *store.DB, backupDir string) []tasks.Task {
	return []tasks.Task{
		{Name: "make-backup", Schedule: tasks.Nightly, Maintenance: true,
			Work: tasks.Func(func(ctx context.Context) error {
				path, err := db.Backup(ctx, backupDir, 7)
				if err == nil {
					tasks.Summarize(ctx, "Backed up to "+filepath.Base(path))
				}
				return err
			})},
		{Name: "optimize-database", Schedule: tasks.Nightly, Maintenance: true,
			Work: tasks.Func(db.Optimize)},
	}
}

func newMediaTools(ctx context.Context, boot config.Bootstrap) *ffmpeg.Runner {
	media := ffmpeg.New(boot.FFmpeg, boot.FFprobe)
	logTool(ctx, boot.FFmpeg)
	logTool(ctx, boot.FFprobe)
	if !media.Chromaprint(ctx) {
		slog.WarnContext(ctx, "kivo: this ffmpeg writes no Chromaprint fingerprints; intro and credits markers come from chapters only", "path", boot.FFmpeg)
	}
	return media
}

// logTool logs which ffmpeg or ffprobe the server will run, or warns that
// it can't run it. That is the first thing to check when nothing probes or
// plays.
func logTool(ctx context.Context, path string) {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	v, err := ffmpeg.Version(ctx, path)
	if err != nil {
		slog.WarnContext(ctx, "kivo: can't run "+filepath.Base(path)+"; probing and playback will fail", "path", path, "err", err)
		return
	}
	slog.InfoContext(ctx, "kivo: using "+filepath.Base(path), "path", path, "version", v)
}
