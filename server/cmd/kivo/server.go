package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"sync"
	"syscall"
	"time"

	"github.com/mmcdole/kivo/internal/api"
	"github.com/mmcdole/kivo/internal/auth"
	"github.com/mmcdole/kivo/internal/config"
	"github.com/mmcdole/kivo/internal/discovery"
	"github.com/mmcdole/kivo/internal/events"
	"github.com/mmcdole/kivo/internal/media/ffmpeg"
	"github.com/mmcdole/kivo/internal/playback"
	"github.com/mmcdole/kivo/internal/scan"
	"github.com/mmcdole/kivo/internal/store"
	"github.com/mmcdole/kivo/internal/tasks"
	kivoversion "github.com/mmcdole/kivo/internal/version"
)

// server owns the components that run until shutdown.
type server struct {
	boot      config.Bootstrap
	runner    *tasks.Runner
	auth      *auth.Service
	scanner   *scan.Scanner
	playback  *playback.Service
	ffmpeg    *ffmpeg.Runner
	discovery *discovery.Responder
	release   *kivoversion.Checker
	api       *api.Server
}

func serve(configPath string) error {
	boot, err := config.LoadBootstrap(configPath)
	if err != nil {
		return err
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	return withTray(ctx, boot, func(ctx context.Context) error {
		bus := events.NewBus()
		defer bus.Close()
		logs := setupLogging(boot, bus)
		slog.Info("kivo: starting", "version", version)
		return run(ctx, boot, logs, bus)
	})
}

// logLines is how many recent log lines are kept for admins to read.
const logLines = 5000

// setupLogging logs to stderr as text or JSON. It also keeps the newest
// lines at the log level in memory, and those publish on bus.
func setupLogging(boot config.Bootstrap, bus *events.Bus) *api.Logs {
	var level slog.Level
	_ = level.UnmarshalText([]byte(boot.LogLevel)) // validated by config
	opt := &slog.HandlerOptions{Level: level}
	var h slog.Handler = slog.NewTextHandler(os.Stderr, opt)
	if boot.LogFormat == "json" {
		h = slog.NewJSONHandler(os.Stderr, opt)
	}
	logs := newLogs(logLines, bus)
	slog.SetDefault(slog.New(logs.Handler(h)))
	return logs
}

func newLogs(capacity int, bus *events.Bus) *api.Logs {
	return api.NewLogs(capacity, func() {
		bus.Publish(events.Event{Kind: events.LogsChanged, Scope: events.Scope{AdminOnly: true}})
	})
}

// run wires the server, runs every part and serves the API on boot.Listen,
// until ctx ends.
func run(ctx context.Context, boot config.Bootstrap, logs *api.Logs, bus *events.Bus) error {
	ctx, stop := context.WithCancel(ctx)
	defer stop()
	for _, dir := range []string{boot.DataDir, boot.CacheDir, boot.BackupDir} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return err
		}
	}
	db, err := store.Open(ctx, boot.DatabasePath())
	if err != nil {
		return err
	}
	defer db.Close()

	s, err := newServer(ctx, boot, db, logs, bus)
	if err != nil {
		return err
	}
	if err := s.scanner.Resume(ctx); err != nil {
		return err
	}

	// Every long-running part has an owner here. It runs until the HTTP
	// servers have stopped, so no request is still starting a play or a
	// write when it stops.
	work, stopWork := context.WithCancel(context.WithoutCancel(ctx))
	defer stopWork()
	runners := map[string]func(context.Context) error{
		"tasks":    s.runner.Run,
		"auth":     s.auth.Run,
		"playback": s.playback.Run,
		"watcher":  s.scanner.Watch,
		"release":  s.release.Run,
	}
	var wg sync.WaitGroup
	errs := make(chan error, len(runners)+len(boot.Listen)) // one slot per runner and listener, so no send ever blocks
	for name, start := range runners {
		wg.Go(func() {
			if err := start(work); err != nil && !errors.Is(err, context.Canceled) {
				errs <- fmt.Errorf("%s: %w", name, err)
				stop()
			}
		})
	}
	// Capabilities stays empty until the accelerator test finishes, seconds after start.
	wg.Go(func() {
		s.ffmpeg.DetectAccelerators(work, filepath.Join(boot.CacheDir, "media"))
		s.playback.ReportAcceleratorProblems(work)
	})
	shutdown, err := s.listen(ctx, errs, stop)
	if err != nil {
		stopWork()
		wg.Wait()
		return err
	}
	s.advertise(ctx, &wg)

	<-ctx.Done()
	slog.InfoContext(ctx, "kivo: stopping")
	stopping := time.Now()
	shutdown()
	stopWork()
	wg.Wait() // playback ends its plays, writing their positions, and stops their ffmpeg jobs
	slog.InfoContext(ctx, "kivo: stopped", "took", time.Since(stopping).Round(time.Millisecond))
	close(errs)
	return errors.Join(collect(errs)...)
}

// shutdownWait is how long requests in flight get to finish on shutdown.
// Media streams are cut off when it's up.
const shutdownWait = 10 * time.Second

// listen serves the API on every listen address until shutdown is called.
// The HTTP servers time out reading headers and idle kept-alive
// connections. They set no read or write timeout, because that would end a
// long media stream. The api package limits each request's body and each
// write instead. shutdown closes the live-event sockets first, because
// http.Server.Shutdown doesn't close hijacked connections, then waits for
// the requests in flight, up to shutdownWait.
func (s *server) listen(ctx context.Context, errs chan<- error, stop func()) (shutdown func(), err error) {
	var servers []*http.Server
	var serving sync.WaitGroup
	shutdown = func() {
		s.api.Close()
		sctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), shutdownWait)
		defer cancel()
		var wg sync.WaitGroup
		for _, srv := range servers {
			wg.Go(func() {
				if srv.Shutdown(sctx) != nil {
					_ = srv.Close()
				}
			})
		}
		wg.Wait()
		serving.Wait()
	}
	for _, addr := range s.boot.Listen {
		ln, err := net.Listen("tcp", addr)
		if err != nil {
			shutdown()
			return nil, err
		}
		srv := &http.Server{Handler: s.api, ReadHeaderTimeout: 10 * time.Second, IdleTimeout: 2 * time.Minute}
		servers = append(servers, srv)
		slog.InfoContext(ctx, "kivo: listening", "addr", ln.Addr().String(), "tls", s.boot.TLSCert != "")
		serving.Go(func() {
			var err error
			if s.boot.TLSCert != "" {
				err = srv.ServeTLS(ln, s.boot.TLSCert, s.boot.TLSKey)
			} else {
				err = srv.Serve(ln)
			}
			if !errors.Is(err, http.ErrServerClosed) {
				errs <- fmt.Errorf("http %s: %w", addr, err)
				stop()
			}
		})
	}
	return shutdown, nil
}

// advertise announces the server on the local network until ctx ends.
// Being seen there needs host networking. Without multicast DNS the server
// carries on, and apps reach it by its address.
func (s *server) advertise(ctx context.Context, wg *sync.WaitGroup) {
	wg.Go(func() {
		if err := s.discovery.Advertise(ctx); err != nil {
			slog.WarnContext(ctx, "kivo: LAN discovery is off; it needs host networking", "err", err)
		}
	})
}

func collect(errs <-chan error) []error {
	var out []error
	for err := range errs {
		out = append(out, err)
	}
	return out
}
