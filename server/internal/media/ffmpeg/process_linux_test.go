package ffmpeg

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/mmcdole/kivo/internal/media"
)

func pid(out media.Output) int { return out.(*output).p.cmd.Process.Pid }

// gone reports whether pid has exited, polling briefly. A process killed
// with its group may take a moment to be reaped by init.
func gone(pid int) bool {
	for range 100 {
		b, err := os.ReadFile("/proc/" + strconv.Itoa(pid) + "/stat")
		if err != nil {
			return true
		}
		// The state follows the parenthesized command name.
		if s := string(b); strings.HasPrefix(s[strings.LastIndexByte(s, ')')+2:], "Z") {
			return true
		}
		time.Sleep(20 * time.Millisecond)
	}
	return false
}

func TestFakeBackgroundPriority(t *testing.T) {
	useFake(t, "sleep", "")
	// nice is the 17th field after the parenthesized command name.
	nice := func(pid string) string {
		b, err := os.ReadFile("/proc/" + pid + "/stat")
		if err != nil {
			t.Fatal(err)
		}
		return strings.Fields(string(b[strings.LastIndexByte(string(b), ')')+2:]))[16]
	}
	for _, how := range []spawn{{}, {background: true}} {
		p, err := start(t.Context(), "test", os.Args[0], nil, how)
		if err != nil {
			t.Fatal(err)
		}
		got := nice(strconv.Itoa(p.cmd.Process.Pid))
		p.close()
		want := nice("self")
		if how.background {
			want = strconv.Itoa(backgroundNice)
		}
		if got != want {
			t.Errorf("background %v: nice %s, want %s", how.background, got, want)
		}
	}
}

func TestFakeCancelAndTimeout(t *testing.T) {
	for _, mode := range []string{"hang", "ignore-term"} {
		t.Run(mode+" cancelled", func(t *testing.T) {
			r := useFake(t, mode, fixture(t, "remux-h264.mp4"))
			ctx, cancel := context.WithCancel(t.Context())
			out, err := r.Transcode(ctx, remux(0))
			if err != nil {
				t.Fatal(err)
			}
			defer out.Close()
			if _, err := out.Init(); err != nil {
				t.Fatal(err)
			}
			time.AfterFunc(50*time.Millisecond, cancel)
			if _, err := collect(out); !errors.Is(err, media.ErrCancelled) {
				t.Fatalf("Segments: %v, want ErrCancelled", err)
			}
			if !gone(pid(out)) {
				t.Error("ffmpeg outlived its context")
			}
		})
		t.Run(mode+" timed out", func(t *testing.T) {
			r := useFake(t, mode, fixture(t, "remux-h264.mp4"))
			ctx, cancel := context.WithTimeout(t.Context(), 100*time.Millisecond)
			defer cancel()
			out, err := r.Transcode(ctx, remux(0))
			if err != nil {
				t.Fatal(err)
			}
			defer out.Close()
			if _, err := collect(out); !errors.Is(err, media.ErrTimeout) {
				t.Fatalf("Segments: %v, want ErrTimeout", err)
			}
		})
	}
}

func TestFakeCloseKillsTheGroup(t *testing.T) {
	for _, mode := range []string{"hang", "ignore-term", "grandchild"} {
		t.Run(mode, func(t *testing.T) {
			pidFile := filepath.Join(t.TempDir(), "pid")
			t.Setenv(fakePidFile, pidFile)
			r := useFake(t, mode, fixture(t, "remux-h264.mp4"))
			out, err := r.Transcode(t.Context(), remux(0))
			if err != nil {
				t.Fatal(err)
			}
			if _, err := out.Init(); err != nil {
				t.Fatal(err)
			}
			done := make(chan error, 1)
			go func() {
				_, err := collect(out)
				done <- err
			}()
			began := time.Now()
			if err := out.Close(); err != nil {
				t.Fatal(err)
			}
			// The grandchild holds stderr open. Only killing the group lets
			// Close return before exec's WaitDelay gives up on it.
			if d := time.Since(began); d > waitDelay/2 {
				t.Errorf("Close took %v", d)
			}
			if err := <-done; !errors.Is(err, media.ErrCancelled) {
				t.Errorf("Segments: %v, want ErrCancelled", err)
			}
			if !gone(pid(out)) {
				t.Error("ffmpeg outlived Close")
			}
			if mode == "grandchild" {
				b, err := os.ReadFile(pidFile)
				if err != nil {
					t.Fatal(err)
				}
				child, _ := strconv.Atoi(string(b))
				if !gone(child) {
					t.Error("ffmpeg's child outlived Close")
				}
			}
		})
	}
}
