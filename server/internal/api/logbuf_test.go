package api

import (
	"bytes"
	"errors"
	"fmt"
	"log/slog"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// logger returns a logger that logs into a fresh Logs of the given
// capacity, and into out as the server's text log at level.
func logger(capacity int, level slog.Level, out *bytes.Buffer) (*slog.Logger, *Logs) {
	return loggerOn(nil, capacity, level, out)
}

// loggerOn is like logger, calling onLine for each kept line at Info or above.
func loggerOn(onLine func(), capacity int, level slog.Level, out *bytes.Buffer) (*slog.Logger, *Logs) {
	logs := NewLogs(capacity, onLine)
	return slog.New(logs.Handler(slog.NewTextHandler(out, &slog.HandlerOptions{Level: level}))), logs
}

func messages(lines []logLine) []string {
	out := make([]string, len(lines))
	for i, l := range lines {
		out[i] = l.Message
	}
	return out
}

func TestLogsKeepTheNewest(t *testing.T) {
	log, logs := logger(3, slog.LevelInfo, &bytes.Buffer{})
	for i := range 5 {
		log.Info(fmt.Sprintf("line %d", i))
	}
	lines := logs.matching(logFilter{})
	if got := fmt.Sprint(messages(lines)); got != "[line 2 line 3 line 4]" {
		t.Errorf("kept %s", got)
	}
	if lines[0].Seq != 3 || lines[2].Seq != 5 {
		t.Errorf("seqs %d…%d", lines[0].Seq, lines[2].Seq)
	}
	if got := fmt.Sprint(messages(logs.matching(logFilter{After: 4}))); got != "[line 4]" {
		t.Errorf("after 4: %s", got)
	}
}

func TestLogsFilter(t *testing.T) {
	log, logs := logger(10, slog.LevelDebug, &bytes.Buffer{})
	log.Debug("scan: file probed", "file", "Dune.mkv")
	log.Info("scan: finished", "root", "/mnt/movies")
	log.Warn("metadata: TMDb is slow")
	log.Error("store: disk full", "err", errors.New("no space left on device"))
	for _, c := range []struct {
		f    logFilter
		want string
	}{
		{logFilter{MinLevel: slog.LevelDebug}, "[scan: file probed scan: finished metadata: TMDb is slow store: disk full]"},
		{logFilter{MinLevel: slog.LevelWarn}, "[metadata: TMDb is slow store: disk full]"},
		{logFilter{MinLevel: slog.LevelError}, "[store: disk full]"},
		{logFilter{MinLevel: slog.LevelDebug, Search: "SCAN:"}, "[scan: file probed scan: finished]"},
		{logFilter{Search: "/mnt/movies"}, "[scan: finished]"},      // an attribute's value
		{logFilter{Search: "space left"}, "[store: disk full]"},     // an error's text
		{logFilter{Search: "dune", MinLevel: slog.LevelInfo}, "[]"}, // both filters
	} {
		if got := fmt.Sprint(messages(logs.matching(c.f))); got != c.want {
			t.Errorf("%+v: %s, want %s", c.f, got, c.want)
		}
	}
}

// Lines the server's log level drops aren't kept either.
func TestLogsFollowTheLevel(t *testing.T) {
	log, logs := logger(10, slog.LevelInfo, &bytes.Buffer{})
	log.Debug("api: request")
	log.Info("kivo: starting")
	if got := fmt.Sprint(messages(logs.matching(logFilter{MinLevel: slog.LevelDebug}))); got != "[kivo: starting]" {
		t.Errorf("kept %s", got)
	}
}

// Lines at Info and above invoke onLine. Debug lines, which every request
// logs, do not.
func TestLogsPublish(t *testing.T) {
	var calls atomic.Int32
	log, _ := loggerOn(func() { calls.Add(1) }, 10, slog.LevelDebug, &bytes.Buffer{})
	log.Debug("api: request")
	if n := calls.Load(); n != 0 {
		t.Fatalf("a Debug line triggered %d callbacks", n)
	}
	log.Info("scan: finished")
	log.Warn("metadata: TMDb is slow")
	if n := calls.Load(); n != 2 {
		t.Errorf("two lines triggered %d callbacks; want 2", n)
	}
}

// The download matches the text log byte for byte, including groups and
// logger attributes.
func TestLogsWriteText(t *testing.T) {
	var out bytes.Buffer
	log, logs := logger(10, slog.LevelDebug, &out)
	log = log.With("component", "scan").WithGroup("run")
	log.Info("scan: finished", "took", 1500*time.Millisecond, slog.Group("seen", "files", 3), "err", errors.New(`open "x": denied`))
	slog.New(logs.Handler(slog.NewTextHandler(&out, nil))).Warn("plain", "n", 42, "at", time.Date(2026, 10, 10, 2, 15, 0, 0, time.UTC))
	var text bytes.Buffer
	if err := writeLogText(&text, logs.matching(logFilter{})); err != nil {
		t.Fatal(err)
	}
	if text.String() != out.String() {
		t.Errorf("download\n%s\ntext log\n%s", text.String(), out.String())
	}
}

func TestLogsConcurrently(t *testing.T) {
	log, logs := logger(100, slog.LevelInfo, &bytes.Buffer{})
	var wg sync.WaitGroup
	for g := range 8 {
		wg.Go(func() {
			for i := range 50 {
				log.Info("line", "g", g, "i", i)
				logs.matching(logFilter{Search: "line"})
			}
		})
	}
	wg.Wait()
	lines := logs.matching(logFilter{})
	if len(lines) != 100 || lines[99].Seq != 400 {
		t.Fatalf("%d lines, last %d", len(lines), lines[len(lines)-1].Seq)
	}
	for i := 1; i < len(lines); i++ {
		if lines[i].Seq != lines[i-1].Seq+1 {
			t.Fatalf("seq %d after %d", lines[i].Seq, lines[i-1].Seq)
		}
	}
}
