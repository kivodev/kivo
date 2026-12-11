package main

import (
	"cmp"
	"context"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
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

// newServer wires services in dependency order. The caller closes the
// database after all workers stop.
func newServer(ctx context.Context, boot config.Bootstrap, logs *api.Logs, bus *events.Bus) (s *server, err error) {
	for _, dir := range []string{boot.DataDir, boot.CacheDir, boot.BackupDir} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return nil, err
		}
	}
	db, err := store.Open(ctx, boot.DatabasePath())
	if err != nil {
		return nil, err
	}
	defer func() {
		if err != nil {
			_ = db.Close()
		}
	}()

	// Settings can change only after the scanner and discovery responder are wired.
	s = &server{boot: boot, db: db}
	settings, err := config.Open(ctx, db, config.Options{Changed: s.settingsChanged})
	if err != nil {
		return nil, err
	}

	s.ffmpeg = ffmpeg.New(boot.FFmpeg, boot.FFprobe)
	logTool(ctx, boot.FFmpeg)
	logTool(ctx, boot.FFprobe)

	recorder := activity.New(db, bus)
	s.runner = tasks.New(db, settings, bus, tasks.Options{Ended: recorder.TaskRunEnded})
	library := catalog.New(db, bus, catalog.Options{OnPersonMerge: userstate.MovePersonInQueries})
	accounts := users.New(db)
	s.auth = auth.New(db, auth.Deps{Users: accounts, Settings: settings, Activity: recorder, OnUserCreated: userstate.CreateMyList})
	queries := query.New(db)
	state := userstate.New(db, userstate.Deps{Catalog: library, Settings: settings, Activity: recorder, Events: bus})
	room := monitorStorage(ctx, db, boot.CacheDir, recorder)

	// Scanning and enrichment share the cache space limit.
	metadataService := metadata.New(db, metadata.Deps{
		Catalog: library, Imager: s.ffmpeg, Settings: settings, Events: bus, Tasks: s.runner,
		CacheDir: boot.CacheDir, ImageDir: filepath.Join(boot.DataDir, "images"), Room: room, Problems: recorder.RecordProblem,
	}, metadata.Options{
		Audible: os.Getenv("KIVO_AUDIBLE") != "false", // test-only env switch, intentionally outside server.toml
		TMDbKey: cmp.Or(boot.TMDbKey, metadata.BuiltinTMDbKey),
	})
	previewService := previews.New(db, previews.Deps{Catalog: library, Media: s.ffmpeg, Tasks: s.runner, CacheDir: boot.CacheDir, Room: room})
	subtitleService := subtitles.New(db, subtitles.Deps{
		Catalog: library, Users: accounts, Userstate: state, Settings: settings, Media: s.ffmpeg, Tasks: s.runner,
		CacheDir: boot.CacheDir, SubtitleDir: filepath.Join(boot.DataDir, "subtitles"), Room: room, Problems: recorder.RecordProblem,
	})
	markerService := markers.New(db, markers.Deps{
		Catalog: library, Media: s.ffmpeg, Tasks: s.runner, CacheDir: boot.CacheDir, Room: room,
	})
	identifier := identify.New(db, identify.Deps{
		Catalog: library, Metadata: metadataService, Userstate: state, Activity: recorder, Tasks: s.runner, Markers: markerService,
	})
	s.scanner = scan.New(db, scan.Deps{
		Catalog: library, Tasks: s.runner, Prober: s.ffmpeg, Settings: settings, Identifier: identifier,
		Previews: previewService, Subtitles: subtitleService, Problems: recorder.RecordProblem,
	}, scan.Options{})
	if !s.ffmpeg.Chromaprint(ctx) {
		slog.WarnContext(ctx, "kivo: this ffmpeg writes no Chromaprint fingerprints; intro and credits markers come from chapters only", "path", boot.FFmpeg)
	}

	// Playback and downloads share media planning and transcoding.
	tc, err := transcode.New(transcode.Deps{
		Media: s.ffmpeg,
		Dir:   filepath.Join(boot.CacheDir, "transcode"), Downloads: filepath.Join(boot.CacheDir, "downloads"),
	}, transcode.Options{})
	if err != nil {
		return nil, fmt.Errorf("set up transcoding: %w", err)
	}
	planner := mediaplan.New(mediaplan.Deps{
		Catalog: library, Userstate: state, Settings: settings, Subtitles: subtitleService, Transcoder: tc, Accelerators: s.ffmpeg,
	})
	s.playback = playback.New(db, playback.Deps{
		Planner: planner,
		Catalog: library, Users: accounts, Auth: s.auth, Userstate: state, Transcoder: tc, Settings: settings, Markers: markerService,
		Activity: recorder, Previews: previewService, Accelerators: s.ffmpeg, Events: bus,
	})
	downloadService := downloads.New(db, downloads.Deps{
		Planner: planner, Catalog: library, Users: accounts, Events: bus, Activity: recorder,
		Transcoder: tc, Subtitles: subtitleService, Markers: markerService, Tasks: s.runner,
	})

	// Registration order determines the order on the Tasks page.
	for _, group := range [][]tasks.Task{
		s.scanner.Tasks(), identifier.Tasks(), metadataService.Tasks(), previewService.Tasks(), markerService.Tasks(),
		subtitleService.Tasks(), downloadService.Tasks(), library.Tasks(), recorder.Tasks(), databaseTasks(db, boot.BackupDir),
	} {
		for _, task := range group {
			s.runner.Add(task)
		}
	}

	s.discovery = discovery.New(discovery.Deps{
		Settings: settings, Version: version, Listen: boot.Listen, TLS: boot.TLSCert != "", BasePath: boot.BasePath,
	})
	s.release = kivoversion.NewChecker(kivoversion.CheckOptions{Version: version, Check: boot.UpdateCheck})
	s.api, err = api.New(api.Deps{
		Users: accounts, Auth: s.auth, Activity: recorder, Query: queries, Playback: s.playback, Downloads: downloadService,
		Scan: s.scanner, Identify: identifier, Metadata: metadataService, Userstate: state,
		Catalog: library, Subtitles: subtitleService, Markers: markerService, Events: bus, Tasks: s.runner, Logs: logs,
		Settings: settings, Discovery: s.discovery, Accelerators: s.ffmpeg, Version: version, Release: s.release, BasePath: boot.BasePath,
	}, api.Options{TrustedProxies: boot.TrustedPrefixes(), Logger: slog.Default(), Web: web.Files()})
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
		{Name: "make-backup", Schedule: tasks.Nightly, Maintenance: true, Work: tasks.Func(func(ctx context.Context) error {
			path, err := db.Backup(ctx, backupDir, 7)
			if err == nil {
				tasks.Summarize(ctx, "Backed up to "+filepath.Base(path))
			}
			return err
		})},
		{Name: "optimize-database", Schedule: tasks.Nightly, Maintenance: true, Work: tasks.Func(db.Optimize)},
	}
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
