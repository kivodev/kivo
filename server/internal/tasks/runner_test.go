package tasks

import (
	"context"
	"errors"
	"slices"
	"sync"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/mmcdole/kivo/internal/config"
	"github.com/mmcdole/kivo/internal/events"
	"github.com/mmcdole/kivo/internal/id"
	"github.com/mmcdole/kivo/internal/store"
	"github.com/mmcdole/kivo/internal/store/storetest"
	"github.com/mmcdole/kivo/internal/tasks/dbq"
)

// feature stands in for an item task's tables, in memory. It holds the
// items left and when each item was settled.
type feature struct {
	mu      sync.Mutex
	left    []id.ID
	settled map[id.ID]time.Time
	failing map[id.ID]bool // Do fails these, leaving them pending
	took    time.Duration
	order   []id.ID // every Do, in order
}

func newFeature(n int, took time.Duration) *feature {
	f := &feature{settled: map[id.ID]time.Time{}, failing: map[id.ID]bool{}, took: took}
	for range n {
		f.left = append(f.left, id.New())
	}
	return f
}

// task is a nightly task whose work is f's items.
func (f *feature) task(name string) Task {
	return Task{Name: name, Schedule: Nightly, Work: f.items()}
}

func (f *feature) items() Items {
	return Items{
		Pending: func(context.Context) ([]id.ID, error) {
			f.mu.Lock()
			defer f.mu.Unlock()
			return slices.Clone(f.left), nil
		},
		Do: func(ctx context.Context, i id.ID) error {
			f.mu.Lock()
			f.order = append(f.order, i)
			fail, pending := f.failing[i], slices.Contains(f.left, i)
			f.mu.Unlock()
			if !pending {
				return nil
			}
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-time.After(f.took):
			}
			if fail {
				return errors.New("ffmpeg crashed")
			}
			f.mu.Lock()
			defer f.mu.Unlock()
			f.left = slices.DeleteFunc(f.left, func(x id.ID) bool { return x == i })
			f.settled[i] = time.Now()
			return nil
		},
		PendingCount: func(context.Context) (int, error) {
			f.mu.Lock()
			defer f.mu.Unlock()
			return len(f.left), nil
		},
	}
}

func (f *feature) done() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return len(f.settled)
}

// harness runs a runner inside a synctest bubble. The database outlives
// the runner, the same way it outlives a server restart.
type harness struct {
	t        *testing.T
	db       *store.DB
	settings *config.Store
	tasks    []Task
	opt      Options
	r        *Runner
	cancel   context.CancelFunc
	stopped  chan struct{}
}

func newHarness(t *testing.T, tasks ...Task) *harness {
	t.Helper()
	db := storetest.New(t)
	settings, err := config.Open(context.Background(), db, config.Options{})
	if err != nil {
		t.Fatal(err)
	}
	return &harness{t: t, db: db, settings: settings, tasks: tasks}
}

// window sets the maintenance window to open in `in` hours, for `long`.
func (h *harness) window(in, long int) {
	h.t.Helper()
	// synctest starts at midnight UTC. Align the initial window to a local
	// hour so an opening in one hour is 60 minutes away in every time zone.
	if h.r == nil {
		if m := time.Now().Local().Minute(); m != 0 {
			time.Sleep(time.Duration(60-m) * time.Minute)
		}
	}
	start := time.Now().Add(time.Duration(in) * time.Hour).Local().Hour()
	err := h.settings.Update(context.Background(), func(s *config.Settings) error {
		s.MaintenanceStart, s.MaintenanceEnd = start, (start+long)%24
		return nil
	})
	if err != nil {
		h.t.Fatal(err)
	}
}

func (h *harness) start() {
	h.r = New(h.db, h.settings, events.NewBus(), h.opt)
	for _, t := range h.tasks {
		h.r.Add(t)
	}
	ctx, cancel := context.WithCancel(context.Background())
	h.cancel, h.stopped = cancel, make(chan struct{})
	go func() {
		defer close(h.stopped)
		if err := h.r.Run(ctx); err != nil {
			h.t.Error(err)
		}
	}()
	h.t.Cleanup(h.stop)
	synctest.Wait()
}

func (h *harness) stop() {
	h.cancel()
	<-h.stopped
}

func (h *harness) status(name string) Status {
	h.t.Helper()
	all, err := h.r.Tasks(context.Background(), "scan")
	if err != nil {
		h.t.Fatal(err)
	}
	for _, s := range all {
		if s.Name == name {
			return s
		}
	}
	h.t.Fatalf("no task %s", name)
	return Status{}
}

// fixed is an interval that no setting changes.
func fixed(d time.Duration) func(config.Settings) time.Duration {
	return func(config.Settings) time.Duration { return d }
}

// sleep moves the bubble's clock on and lets everything settle.
func sleep(d time.Duration) {
	time.Sleep(d)
	synctest.Wait()
}

func TestWindowChangeStopsOnlyAutomaticRuns(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		auto, manual := newFeature(1, time.Hour), newFeature(1, time.Hour)
		h := newHarness(t, auto.task("previews"), manual.task("markers"))
		h.window(6, 2)
		h.start()
		h.window(0, 2)
		sleep(time.Minute)
		if !h.status("previews").Running || !h.status("markers").Running {
			t.Fatal("both nightly runs should start when the window moves to now")
		}
		if err := h.r.Start(context.Background(), "markers"); err != nil {
			t.Fatal(err)
		}
		h.window(6, 2)
		sleep(time.Minute)
		if h.status("previews").Running || !h.status("markers").Running {
			t.Fatal("only the run requested by the admin should continue")
		}
		sleep(time.Hour)
		if auto.done() != 0 || manual.done() != 1 {
			t.Fatalf("automatic %d, manual %d, want only the manual run finished", auto.done(), manual.done())
		}
	})
}

func TestWindowReopensBetweenChecks(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f := newFeature(2, 30*time.Second)
		h := newHarness(t, f.task("previews"))
		h.window(0, 2)
		h.start()
		// The first worker sees the closed window, but the scheduler
		// sees it open at both the startup check and the next minute.
		h.window(6, 2)
		sleep(40 * time.Second)
		if f.done() != 1 || len(h.r.Activity("previews")) != 0 {
			t.Fatal("expected the run to pause after its first item")
		}
		h.window(0, 2)
		sleep(time.Minute)
		if s := h.status("previews"); f.done() != 2 || s.Running || s.Last == nil {
			t.Fatalf("after reopening: %+v, want both items finished", s)
		}
	})
}

func TestOnDemandReadsPendingOnlyAtStartup(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f := newFeature(0, time.Minute)
		w := f.items()
		reads := 0
		pending := w.Pending
		w.Pending = func(ctx context.Context) ([]id.ID, error) {
			reads++
			return pending(ctx)
		}
		h := newHarness(t, Task{Name: "downloads", Work: w})
		h.start()
		i := id.New()
		f.mu.Lock()
		f.left = []id.ID{i}
		f.mu.Unlock()
		sleep(3 * time.Hour)
		if reads != 1 || f.done() != 0 {
			t.Fatalf("after three hours: %d reads, %d finished", reads, f.done())
		}
		h.stop()
		h.start()
		sleep(2 * time.Minute)
		if reads != 2 || f.done() != 1 {
			t.Fatalf("after restart: %d reads, %d finished", reads, f.done())
		}
	})
}

// A night run ends when the window closes, recording what it did and what
// is left. The next night's run is a separate run.
func TestANightRunEndsAtTheWindowsClose(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f := newFeature(6, 25*time.Minute)
		h := newHarness(t, f.task("markers"))
		h.window(1, 2)
		h.start()
		if s := h.status("markers"); s.Running || s.PendingCount != 6 {
			t.Fatalf("before the window: %+v, want 6 left and idle", s)
		}

		sleep(2 * time.Hour) // an hour into the window: two items done
		if s := h.status("markers"); !s.Running || s.Done != 2 || s.Total != 6 {
			t.Fatalf("inside the window: running %v, %d of %d, want 2 of 6", s.Running, s.Done, s.Total)
		}
		sleep(time.Hour + time.Minute) // the window closes, with the fifth in flight
		if s := h.status("markers"); s.Running || s.PendingCount != 2 || s.Last == nil || s.Last.Summary != "4 done, 2 left" || f.done() != 4 {
			t.Fatalf("after the window: %+v with %d done, want the run ended with 4 done, 2 left", s, f.done())
		}

		h.stop() // a restart during the day
		h.start()
		if s := h.status("markers"); s.Running || s.PendingCount != 2 || s.Last == nil || s.Last.Summary != "4 done, 2 left" {
			t.Fatalf("after a restart: %+v, want idle with the last run kept", s)
		}

		sleep(22*time.Hour + 30*time.Minute) // half an hour into the next night
		if s := h.status("markers"); !s.Running || s.Done != 1 || s.Total != 2 {
			t.Fatalf("the next night: %d of %d, want 1 of 2: a run of its own", s.Done, s.Total)
		}
		sleep(time.Hour)
		h.stop()
		s := h.status("markers")
		if s.Running || s.Last == nil || s.Last.Summary != "2 done" || f.done() != 6 {
			t.Fatalf("the end: %+v, want the run ended with 2 done", s.Last)
		}
	})
}

// A server started inside the window begins the night's run at startup, if
// no run has ended since the window opened.
func TestARestartInsideTheWindowBeginsTheNightsRun(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f := newFeature(6, 25*time.Minute)
		h := newHarness(t, f.task("markers"))
		h.window(1, 3)
		h.start()
		sleep(90 * time.Minute) // half an hour into the window: one item done
		h.stop()                // a restart

		h.start()
		if s := h.status("markers"); !s.Running || s.Last != nil {
			t.Fatalf("after a restart inside the window: %+v, want a run begun", s)
		}
		sleep(2*time.Hour + 10*time.Minute)
		h.stop()
		if s := h.status("markers"); s.Running || s.Last == nil || s.Last.Summary != "5 done" || f.done() != 6 {
			t.Fatalf("the end: %+v with %d done, want the run ended with 5 done", s.Last, f.done())
		}
	})
}

// A night task whose run ended after the window opened doesn't run again
// that night, whether after a restart or on a later tick.
func TestARunEndedTonightIsntBegunAgain(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f := newFeature(2, time.Minute)
		h := newHarness(t, f.task("markers"))
		h.window(1, 3)
		h.start()
		sleep(70 * time.Minute) // the run ends a few minutes into the window
		if s := h.status("markers"); s.Running || s.Last == nil || s.Last.Summary != "2 done" {
			t.Fatalf("inside the window: %+v, want the run ended with 2 done", s)
		}
		f.mu.Lock()
		f.left = append(f.left, id.New())
		f.mu.Unlock()
		h.stop() // a restart

		h.start()
		sleep(time.Hour)
		h.stop()
		if s := h.status("markers"); s.Running || s.PendingCount != 1 || s.Last.Summary != "2 done" || f.done() != 2 {
			t.Fatalf("after a restart: %+v with %d done, want no run until the next night", s, f.done())
		}
	})
}

func TestRunNowGoesOnThroughTheWindowsClose(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f := newFeature(10, time.Hour)
		h := newHarness(t, f.task("previews"))
		h.window(1, 1)
		h.start()
		if err := h.r.Start(context.Background(), "previews"); err != nil {
			t.Fatal(err)
		}
		sleep(4*time.Hour + time.Minute) // through the window
		if f.done() != 4 {
			t.Fatalf("%d done, want 4: Run now doesn't stop at the window's close", f.done())
		}
		sleep(7 * time.Hour)
		h.stop()
		if s := h.status("previews"); s.Last == nil || s.Last.Summary != "10 done" {
			t.Fatalf("last run %+v, want 10 done", s.Last)
		}
	})
}

func TestEnqueuedItemsRunNowWithoutTheBacklog(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f := newFeature(5, time.Minute)
		w := f.items()
		w.Limit = func(config.Settings) int { return 1 }
		h := newHarness(t, Task{Name: "markers", Schedule: Nightly, Work: w})
		h.window(6, 2)
		h.start()

		// Enqueued items run in the order enqueued, one at a time within
		// the limit. An item enqueued again while it waits keeps its place.
		ids := slices.Clone(f.left)
		h.r.Enqueue("markers", ids[3], ids[4])
		synctest.Wait()
		h.r.Enqueue("markers", ids[0], ids[4])
		synctest.Wait()
		items := h.r.Activity("markers")
		if h.status("markers").Requests == nil || len(items) != 3 || items[ids[3]].Since.IsZero() {
			t.Fatalf("%+v: want the first enqueued in flight", items)
		}
		for _, i := range []id.ID{ids[4], ids[0]} {
			if it, ok := items[i]; !ok || !it.Since.IsZero() {
				t.Fatalf("want %v queued, got %v", i, items)
			}
		}
		sleep(3 * time.Minute)
		if want := []id.ID{ids[3], ids[4], ids[0]}; !slices.Equal(f.order, want) || f.done() != 3 {
			t.Fatalf("did %v, want %v and no more outside the window", f.order, want)
		}
		h.stop()
		if s := h.status("markers"); s.Last != nil {
			t.Fatalf("enqueued items ended a run: %+v", s.Last)
		}
	})
}

func TestRepeatedRequestsRunOnceMoreAtTheBackOfTheQueue(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f := newFeature(3, time.Minute)
		h := newHarness(t, f.task("scan"))
		h.window(6, 2)
		h.start()
		a, b, c := f.left[0], f.left[1], f.left[2]
		h.r.Enqueue("scan", a, b)
		synctest.Wait()
		h.r.Enqueue("scan", a, c, a, b)
		if got := h.r.Activity("scan"); len(got) != 3 || got[a].Since.IsZero() {
			t.Fatalf("want A running once with B and C waiting, got %v", got)
		}
		sleep(4 * time.Minute)
		if !slices.Equal(f.order, []id.ID{a, b, c, a}) {
			t.Fatalf("order %v, want A B C A", f.order)
		}
	})
}

func TestStopDropsRepeatedAndWaitingRequests(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f := newFeature(3, time.Minute)
		h := newHarness(t, f.task("scan"))
		h.window(6, 2)
		h.start()
		a, b, c := f.left[0], f.left[1], f.left[2]
		h.r.Enqueue("scan", a, b, c)
		synctest.Wait()
		h.r.Enqueue("scan", a)
		if err := h.r.StopRequests("scan", a, b); err != nil {
			t.Fatal(err)
		}
		sleep(3 * time.Minute)
		if !slices.Equal(f.order, []id.ID{a, c}) || f.done() != 1 {
			t.Fatalf("order %v, want A cancelled and only C finished", f.order)
		}
	})
}

func TestRequestedItemSurvivesTheWindowClosing(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f := newFeature(1, 2*time.Hour)
		file := f.left[0]
		h := newHarness(t, f.task("previews"))
		h.window(1, 1)
		h.start()
		sleep(90 * time.Minute)
		h.r.Enqueue("previews", file)
		sleep(3 * time.Hour)
		if len(f.order) != 2 || f.done() != 1 {
			t.Fatalf("got %d calls, %d done, want a cancelled run and a completed request", len(f.order), f.done())
		}
	})
}

func TestATransientFailureWaitsForTheNextRun(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f := newFeature(3, time.Minute)
		f.failing[f.left[1]] = true
		h := newHarness(t, f.task("previews"))
		h.window(6, 2)
		h.start()
		if err := h.r.Start(context.Background(), "previews"); err != nil {
			t.Fatal(err)
		}
		sleep(time.Hour)
		h.stop()
		if s := h.status("previews"); s.Last == nil || s.Last.Summary != "2 done, 1 left" || len(f.order) != 3 {
			t.Fatalf("%+v after %d tries, want the run ended with the failure left, tried once", s.Last, len(f.order))
		}
	})
}

func TestStopEndsTheRun(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f := newFeature(4, time.Hour)
		h := newHarness(t, f.task("previews"))
		h.window(6, 2)
		h.start()
		if err := h.r.Start(context.Background(), "previews"); err != nil {
			t.Fatal(err)
		}
		sleep(90 * time.Minute)
		if err := h.r.StopRun(context.Background(), "previews"); err != nil {
			t.Fatal(err)
		}
		sleep(2 * time.Hour)
		h.stop()
		s := h.status("previews")
		if s.Running || s.Last == nil || s.Last.Summary != "Stopped: 1 done, 3 left" || f.done() != 1 {
			t.Fatalf("%+v, %d done: want stopped after the first", s.Last, f.done())
		}
	})
}

// While a run's end is being recorded, the task still shows as running and
// its last run is unchanged. Run now waits for that record before
// starting the next run.
func TestARunEndsInOneStep(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f := newFeature(4, time.Hour)
		w := f.items()
		left := w.PendingCount
		var holding atomic.Bool
		gate := make(chan struct{})
		w.PendingCount = func(ctx context.Context) (int, error) {
			if holding.CompareAndSwap(true, false) {
				<-gate
			}
			return left(ctx)
		}
		h := newHarness(t, Task{Name: "previews", Schedule: Nightly, Work: w})
		h.window(6, 2)
		h.start()
		if err := h.r.Start(context.Background(), "previews"); err != nil {
			t.Fatal(err)
		}
		sleep(90 * time.Minute)
		holding.Store(true)
		go func() {
			if err := h.r.StopRun(context.Background(), "previews"); err != nil {
				t.Error(err)
			}
		}()
		synctest.Wait()
		if s := h.status("previews"); !s.Running || s.Last != nil {
			t.Fatalf("while the end is recorded: %+v, want running with no last run yet", s)
		}
		if err := h.r.Start(context.Background(), "previews"); err != nil {
			t.Fatal(err)
		}
		sleep(4 * time.Hour)
		if f.done() != 1 || h.status("previews").Last != nil {
			t.Error("a new run overtook the stopped run while its result was being saved")
		}
		close(gate)
		synctest.Wait()
		if s := h.status("previews"); !s.Running || s.Last == nil || s.Last.Summary != "Stopped: 1 done, 3 left" {
			t.Fatalf("after: %+v, want the stopped run recorded and the new one running", s.Last)
		}
		h.stop()
	})
}

// holdFirstCancellation keeps the first worker in flight after it is stopped.
func (f *feature) holdFirstCancellation() (Items, chan struct{}) {
	w := f.items()
	do := w.Do
	release := make(chan struct{})
	var calls atomic.Int32
	w.Do = func(ctx context.Context, item id.ID) error {
		if calls.Add(1) == 1 {
			<-ctx.Done()
			<-release
			return ctx.Err()
		}
		return do(ctx, item)
	}
	return w, release
}

func TestRunNowSkipsOnlyTheLibraryStillStopping(t *testing.T) {
	for _, source := range []string{"request", "run"} {
		t.Run(source, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				f := newFeature(1, time.Minute)
				a, b := f.left[0], id.New()
				w, release := f.holdFirstCancellation()
				w.Limit = func(config.Settings) int { return 2 }
				h := newHarness(t, Task{Name: "scan", Schedule: Every(fixed(time.Hour)), Work: w})
				h.start()
				ctx := context.Background()
				if source == "request" {
					h.r.Enqueue("scan", a)
				} else if err := h.r.Start(ctx, "scan"); err != nil {
					t.Fatal(err)
				}
				synctest.Wait()
				var err error
				if source == "request" {
					err = h.r.StopRequests("scan")
				} else {
					err = h.r.StopRun(ctx, "scan")
				}
				if err != nil {
					t.Fatal(err)
				}
				f.mu.Lock()
				f.left = append(f.left, b)
				f.mu.Unlock()
				if err := h.r.Start(ctx, "scan"); err != nil {
					t.Fatal(err)
				}
				sleep(2 * time.Minute)
				if !slices.Equal(f.order, []id.ID{b}) || f.done() != 1 {
					t.Errorf("while A stops: got %v, want only B finished", f.order)
				}
				close(release)
				sleep(2 * time.Minute)
				if s := h.status("scan"); !slices.Equal(f.order, []id.ID{b, a}) || s.Running || s.Last == nil || s.Last.Summary != "2 done" {
					t.Fatalf("after A stops: got %v, %+v, want B then A once each", f.order, s.Last)
				}
			})
		})
	}
}

// A worker may take time to return after cancellation. Its item is still
// pending and must be considered when Run now starts the next run.
func TestRunNowRetriesTheCancelledItemOnce(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f := newFeature(1, time.Minute)
		w, release := f.holdFirstCancellation()
		h := newHarness(t, Task{Name: "previews", Schedule: Nightly, Work: w})
		h.window(6, 2)
		h.start()
		ctx := context.Background()
		if err := h.r.Start(ctx, "previews"); err != nil {
			t.Fatal(err)
		}
		synctest.Wait()
		if err := h.r.StopRun(ctx, "previews"); err != nil {
			t.Fatal(err)
		}
		for range 2 {
			if err := h.r.Start(ctx, "previews"); err != nil {
				t.Fatal(err)
			}
		}
		synctest.Wait()
		close(release)
		sleep(2 * time.Minute)
		h.stop()
		h.start()
		if s := h.status("previews"); s.Running || s.Last == nil || s.Last.Summary != "1 done" || f.done() != 1 {
			t.Fatalf("after restart: %+v, want the rerun to finish the pending item once", s.Last)
		}
	})
}

// A request behind a cancelled sweep worker must survive StopRun.
// Starting another sweep while the old worker drains must not count
// the cancelled attempt or launch a second worker for the same item.
func TestRequestBehindCancelledSweep(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f := newFeature(1, time.Minute)
		i := f.left[0]
		w, release := f.holdFirstCancellation()
		h := newHarness(t, Task{Name: "scan", Schedule: Every(fixed(time.Hour)), Work: w})
		h.start()
		ctx := context.Background()
		if err := h.r.Start(ctx, "scan"); err != nil {
			t.Fatal(err)
		}
		synctest.Wait()
		h.r.Enqueue("scan", i)
		if err := h.r.StopRun(ctx, "scan"); err != nil {
			t.Fatal(err)
		}
		if err := h.r.Start(ctx, "scan"); err != nil {
			t.Fatal(err)
		}
		synctest.Wait()
		if s := h.status("scan"); len(s.Requests) != 1 || s.Requests[0].Count != 1 {
			t.Fatalf("waiting request: %+v", s)
		}
		close(release)
		synctest.Wait()
		if s := h.status("scan"); !s.Running || len(s.Requests) != 1 {
			t.Fatalf("overlapping request: %+v", s)
		}
		sleep(2 * time.Minute)
		if s := h.status("scan"); s.Running || s.Last == nil || s.Last.Summary != "1 done" || f.done() != 1 {
			t.Fatalf("after restart: %+v", s)
		}
	})
}

func TestStopOneLibraryWhileScanAllWaits(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f := newFeature(2, time.Minute)
		first := f.left[0]
		w, release := f.holdFirstCancellation()
		h := newHarness(t, Task{Name: "scan", Schedule: Every(fixed(time.Hour)), Work: w})
		h.start()
		ctx := context.Background()
		h.r.Enqueue("scan", first)
		synctest.Wait()
		if err := h.r.StopRequests("scan"); err != nil {
			t.Fatal(err)
		}
		if err := h.r.Start(ctx, "scan"); err != nil {
			t.Fatal(err)
		}
		if err := h.r.StopItem("scan", first); err != nil {
			t.Fatal(err)
		}
		close(release)
		sleep(3 * time.Minute)
		if s := h.status("scan"); s.Running || s.Last == nil || !slices.Equal(f.left, []id.ID{first}) {
			t.Fatalf("after queued scan: %+v, left %v, want only the stopped library left", s.Last, f.left)
		}
	})
}

// Stop on one library leaves the rest of Scan all libraries running.
// A later scan of that library alone doesn't start a new all-library run.
func TestStopOneLibraryDuringScanAll(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f := newFeature(3, time.Minute)
		first := f.left[0]
		w := f.items()
		w.Uncounted = true
		w.Limit = func(config.Settings) int { return 2 }
		h := newHarness(t, Task{Name: "scan", Schedule: Every(fixed(time.Hour)), Work: w})
		h.start()
		ctx := context.Background()
		if err := h.r.Start(ctx, "scan"); err != nil {
			t.Fatal(err)
		}
		synctest.Wait()
		if err := h.r.StopItem("scan", first); err != nil {
			t.Fatal(err)
		}
		sleep(2 * time.Minute)
		last := h.status("scan").Last
		if last == nil || last.Summary != "2 done" || !slices.Equal(f.left, []id.ID{first}) {
			t.Fatalf("after stopping one library: %+v, left %v", last, f.left)
		}

		h.r.Enqueue("scan", first)
		synctest.Wait()
		if s := h.status("scan"); s.Running || s.Requests == nil || s.Last != last {
			t.Fatalf("individual scan: %+v", s)
		}
		sleep(time.Minute)
		if s := h.status("scan"); s.Running || s.Requests != nil || s.Last != last || f.done() != 3 {
			t.Fatalf("individual scan changed the last run or left work: %+v", s)
		}
	})
}

func TestFuncRuns(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		runs := 0
		h := newHarness(t,
			Task{Name: "make-backup", Schedule: Nightly, Maintenance: true, Work: Func(func(ctx context.Context) error {
				runs++
				Summarize(ctx, "Backed up")
				return nil
			})},
			Task{Name: "optimize-database", Schedule: Nightly, Maintenance: true, Work: Func(func(ctx context.Context) error {
				return errors.New("disk I/O error")
			})},
		)
		h.window(1, 1)
		h.start()
		sleep(90 * time.Minute)
		h.stop()
		if s := h.status("make-backup"); runs != 1 || s.Last == nil || s.Last.Summary != "Backed up" || s.Section() != SectionMaintenance {
			t.Fatalf("backup ran %d times, last %+v", runs, s.Last)
		}
		if s := h.status("optimize-database"); s.Last == nil || s.Last.Error != "disk I/O error" {
			t.Fatalf("a failed run: %+v", s.Last)
		}
	})
}

// An interval task counts from its last run's end, through restarts. A run
// that isn't due yet waits out the rest of its interval, and one that came
// due while the server was down begins at startup.
func TestARestartKeepsAnIntervalTasksTime(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		runs := 0
		h := newHarness(t, Task{Name: "scan-libraries", Schedule: Every(fixed(12 * time.Hour)), Work: Func(func(context.Context) error {
			runs++
			return nil
		})})
		h.start()
		sleep(12*time.Hour + time.Minute)
		h.stop() // a restart
		if runs != 1 {
			t.Fatalf("%d runs in the first 12 hours, want 1", runs)
		}

		h.start()
		sleep(11 * time.Hour)
		h.stop() // another, before the next run is due
		if runs != 1 {
			t.Fatalf("%d runs 11 hours after the first, want 1", runs)
		}

		h.start()
		sleep(2 * time.Hour)
		h.stop()
		if runs != 2 {
			t.Fatalf("%d runs 13 hours after the first, want 2", runs)
		}

		time.Sleep(13 * time.Hour) // the server is down while the next run comes due
		h.start()
		defer h.stop()
		if runs != 3 {
			t.Fatalf("%d runs, want the run that came due to begin at startup", runs)
		}
	})
}

// An interval task whose last run's end is ahead of the clock counts from
// the server's start, so a clock set back doesn't put its runs off.
func TestAnIntervalTaskCountsFromStartupWhenItsLastRunIsAhead(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		runs := 0
		h := newHarness(t, Task{Name: "scan-libraries", Schedule: Every(fixed(12 * time.Hour)), Work: Func(func(context.Context) error {
			runs++
			return nil
		})})
		err := h.db.Write(context.Background(), func(ctx context.Context, tx *store.Tx) error {
			return dbq.New(tx).EndRun(ctx, dbq.EndRunParams{Name: "scan-libraries", Finished: time.Now().Add(30 * 24 * time.Hour).UnixMilli()})
		})
		if err != nil {
			t.Fatal(err)
		}
		h.start()
		defer h.stop()
		if next := h.status("scan-libraries").Next; !next.Equal(time.Now().Add(12 * time.Hour)) {
			t.Fatalf("next run %v, want 12 hours after startup", next)
		}
		sleep(12*time.Hour + time.Minute)
		if runs != 1 {
			t.Fatalf("%d runs 12 hours after startup, want 1", runs)
		}
	})
}

// An interval task's interval follows the settings. A saved change moves
// the next run without a restart, and a run the change makes due begins at
// the next check.
func TestAnOverdueRunIsDueNow(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		every := func(st config.Settings) time.Duration { return time.Duration(st.RescanEvery) * time.Minute }
		h := newHarness(t, Task{Name: "scan-libraries", Schedule: Every(every), Work: Func(func(context.Context) error {
			return nil
		})})
		h.start()
		defer h.stop()
		sleep(20*time.Hour + 30*time.Second)
		err := h.settings.Update(context.Background(), func(s *config.Settings) error {
			s.RescanEvery = 15
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
		if next := h.status("scan-libraries").Next; !next.Equal(time.Now()) {
			t.Fatalf("next run %v with the interval cut to less than the time since the last, want now, %v", next, time.Now())
		}
	})
}

func TestAnIntervalFollowsTheSettings(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		var runs atomic.Int32
		every := func(st config.Settings) time.Duration { return time.Duration(st.RescanEvery) * time.Minute }
		h := newHarness(t, Task{Name: "scan-libraries", Schedule: Every(every), Work: Func(func(context.Context) error {
			runs.Add(1)
			return nil
		})})
		set := func(minutes int) {
			t.Helper()
			err := h.settings.Update(context.Background(), func(s *config.Settings) error {
				s.RescanEvery = minutes
				return nil
			})
			if err != nil {
				t.Fatal(err)
			}
		}
		next := func() time.Duration {
			s := h.status("scan-libraries")
			return s.Next.Sub(s.Last.At)
		}
		h.start()
		defer h.stop()
		sleep(12*time.Hour + 30*time.Second)
		if runs.Load() != 1 || next() != 12*time.Hour {
			t.Fatalf("%d runs in the first 12 hours, the next %v after, want 1 and 12 hours", runs.Load(), next())
		}

		set(30)
		if got := h.status("scan-libraries").Every; next() != 30*time.Minute || got != 30*time.Minute {
			t.Fatalf("next run %v after the last, with an interval of %v, want 30 minutes", next(), got)
		}
		sleep(29 * time.Minute)
		if runs.Load() != 1 {
			t.Fatalf("%d runs 29 minutes after the first, want 1", runs.Load())
		}
		sleep(time.Minute)
		if runs.Load() != 2 {
			t.Fatalf("%d runs 30 minutes after the first, want 2", runs.Load())
		}

		set(24 * 60)
		sleep(12 * time.Hour)
		if runs.Load() != 2 || next() != 24*time.Hour {
			t.Fatalf("%d runs 12 hours after the second, the next %v after, want 2 and 24 hours", runs.Load(), next())
		}

		set(15)
		sleep(time.Minute)
		if runs.Load() != 3 {
			t.Fatalf("%d runs, want the run the change made due to begin", runs.Load())
		}
	})
}

// A scheduled task with nothing wanted of it shows no next run.
func TestUnwantedHasNoNextRun(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		wanted := false
		run := Func(func(context.Context) error { return nil })
		h := newHarness(t,
			Task{Name: "make-previews", Schedule: Nightly, Work: run, Wanted: func(context.Context) (bool, error) { return wanted, nil }},
			Task{Name: "make-backup", Schedule: Nightly, Maintenance: true, Work: run},
		)
		h.start()
		defer h.stop()
		if s := h.status("make-previews"); !s.Next.IsZero() {
			t.Fatalf("next run %v of a task nothing wants", s.Next)
		}
		if s := h.status("make-backup"); s.Next.IsZero() {
			t.Fatal("a task without Wanted has no next run")
		} else if s.Every != 0 {
			t.Fatalf("a night task has an interval of %v", s.Every)
		}
		wanted = true
		if s := h.status("make-previews"); s.Next.IsZero() {
			t.Fatal("a wanted task has no next run")
		}
	})
}

func TestStartupPreservesRequestsQueuedDuringRead(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f := newFeature(2, time.Minute)
		a, b := f.left[0], f.left[1]
		w := f.items()
		release := make(chan struct{})
		w.Pending = func(context.Context) ([]id.ID, error) {
			<-release
			return []id.ID{a, b}, nil
		}
		h := newHarness(t, Task{Name: "downloads", Work: w})
		h.start()
		h.r.Enqueue("downloads", b)
		close(release)
		sleep(3 * time.Minute)
		if !slices.Equal(f.order, []id.ID{b, a}) {
			t.Fatalf("got %v, want queued request first and no duplicates", f.order)
		}
	})
}

func TestOnDemandDoesWhatItFindsAtStartup(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f := newFeature(2, time.Minute)
		w := f.items()
		w.PendingCount, w.Uncounted = nil, true
		h := newHarness(t, Task{Name: "downloads", Schedule: OnDemand, Unstoppable: true, Work: w})
		h.window(6, 2)
		h.start()
		if s := h.status("downloads"); len(s.Requests) != 1 || len(h.r.Activity("downloads")) != 2 || s.Requests[0].Total != 0 {
			t.Fatalf("%+v, want one found at startup in flight, with no count", s)
		}
		sleep(3 * time.Minute)
		if f.done() != 2 {
			t.Fatalf("%d done, want 2", f.done())
		}
		if err := h.r.StopRun(context.Background(), "downloads"); !errors.Is(err, ErrNotStoppable) {
			t.Fatalf("stop: %v, want ErrNotStoppable", err)
		}
		h.stop()
	})
}

// Options.Ended is called, in the write that records the run, for night
// runs and Run now runs that did something or failed. It isn't called for
// a run with nothing to do, or for a scheduled run that isn't a night run.
func TestEndedHearsOfRunsThatDidSomething(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f, idle := newFeature(3, time.Minute), newFeature(0, time.Minute)
		f.failing[f.left[0]] = true
		every := 0
		h := newHarness(t, f.task("make-previews"), idle.task("find-markers"),
			Task{Name: "optimize-database", Schedule: Nightly, Maintenance: true, Work: Func(func(ctx context.Context) error {
				return errors.New("disk I/O error")
			})},
			Task{Name: "scan-libraries", Schedule: Every(fixed(2 * time.Hour)), Work: Func(func(ctx context.Context) error {
				every++
				Summarize(ctx, "Scanned")
				return nil
			})},
		)
		var told []RunEnd
		h.opt.Ended = func(_ context.Context, tx *store.Tx, e RunEnd) error {
			if tx == nil {
				t.Error("Ended was told outside the run's write")
			}
			told = append(told, e)
			return nil
		}
		h.window(1, 1)
		h.start()
		sleep(150 * time.Minute)
		if every != 1 {
			t.Fatalf("the scheduled run ran %d times", every)
		}
		if err := h.r.Start(context.Background(), "scan-libraries"); err != nil {
			t.Fatal(err)
		}
		sleep(time.Minute)
		h.stop()
		got := map[string]RunEnd{}
		for _, e := range told {
			got[e.Task] = e
		}
		if len(told) != 3 || got["make-previews"].Summary != "2 done, 1 left" || got["optimize-database"].Error != "disk I/O error" ||
			got["scan-libraries"].Summary != "Scanned" {
			t.Fatalf("told %+v", told)
		}
	})
}

// plain is a task's Func. It reports progress and takes a while, unless
// it's cancelled.
type plain struct {
	mu    sync.Mutex
	calls int
	ended int // calls that weren't cancelled
	took  time.Duration
	err   error
}

func (p *plain) task(name string) Task {
	return Task{Name: name, Schedule: Nightly, Maintenance: true, Work: Func(func(ctx context.Context) error {
		p.mu.Lock()
		p.calls++
		p.mu.Unlock()
		Progress(ctx, "", 1, 4)
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(p.took):
		}
		p.mu.Lock()
		p.ended++
		p.mu.Unlock()
		Summarize(ctx, "Removed 3")
		return p.err
	})}
}

func (p *plain) counts() (calls, ended int) {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.calls, p.ended
}

func TestRunNowOnAFuncTask(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		p := &plain{took: time.Hour}
		h := newHarness(t, p.task("prune-previews"))
		var told []RunEnd
		h.opt.Ended = func(_ context.Context, _ *store.Tx, e RunEnd) error {
			told = append(told, e)
			return nil
		}
		h.window(6, 2)
		h.start()
		if err := h.r.Start(context.Background(), "prune-previews"); err != nil {
			t.Fatal(err)
		}
		synctest.Wait()
		s := h.status("prune-previews")
		if !s.Running || s.Done != 1 || s.Total != 4 || len(h.r.Activity("prune-previews")) != 0 {
			t.Fatalf("in flight: %+v, want running at 1 of 4 with no items", s)
		}
		sleep(time.Hour)
		h.stop()
		s = h.status("prune-previews")
		if calls, _ := p.counts(); calls != 1 || s.Running || s.Last == nil || s.Last.Summary != "Removed 3" || s.Last.Error != "" {
			t.Fatalf("after %d calls: %+v, want one run ended with its summary", calls, s)
		}
		if len(told) != 1 || told[0].Summary != "Removed 3" {
			t.Fatalf("told %+v", told)
		}
	})
}

// An error or panic from a task's Func becomes the run's error.
func TestAFuncRunFails(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		p := &plain{took: time.Minute, err: errors.New("disk I/O error")}
		h := newHarness(t, p.task("optimize-database"),
			Task{Name: "make-backup", Schedule: Nightly, Maintenance: true, Work: Func(func(context.Context) error { panic("no disk") })},
		)
		h.window(6, 2)
		h.start()
		for _, name := range []string{"optimize-database", "make-backup"} {
			if err := h.r.Start(context.Background(), name); err != nil {
				t.Fatal(err)
			}
		}
		sleep(2 * time.Minute)
		h.stop()
		if s := h.status("optimize-database"); s.Running || s.Last == nil || s.Last.Error != "disk I/O error" || s.Last.Summary != "Removed 3" {
			t.Fatalf("an error: %+v", s.Last)
		}
		if s := h.status("make-backup"); s.Running || s.Last == nil || s.Last.Error != "panic: no disk" {
			t.Fatalf("a panic: %+v", s.Last)
		}
	})
}

func TestStopDuringAFuncRun(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		p := &plain{took: time.Hour}
		h := newHarness(t, p.task("prune-previews"))
		h.window(6, 2)
		h.start()
		if err := h.r.Start(context.Background(), "prune-previews"); err != nil {
			t.Fatal(err)
		}
		sleep(10 * time.Minute)
		if err := h.r.StopRun(context.Background(), "prune-previews"); err != nil {
			t.Fatal(err)
		}
		synctest.Wait()
		s := h.status("prune-previews")
		if calls, ended := p.counts(); calls != 1 || ended != 0 || s.Running || s.Last == nil || s.Last.Summary != "Stopped" || s.Last.Error != "" {
			t.Fatalf("after %d calls, %d ended: %+v, want the run cancelled and recorded as stopped", calls, ended, s)
		}
		sleep(2 * time.Hour)
		h.stop()
		if calls, _ := p.counts(); calls != 1 {
			t.Fatalf("%d calls: a stopped run ran again", calls)
		}
	})
}

// A Func's night run cut off by the window's close ends as stopped. The
// window's next opening begins another run.
func TestAFuncRunAcrossTheWindow(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		p := &plain{took: 90 * time.Minute}
		h := newHarness(t, p.task("prune-previews"))
		h.window(1, 1)
		h.start()
		sleep(90 * time.Minute) // half an hour into the window
		if s := h.status("prune-previews"); !s.Running || s.Done != 1 || s.Total != 4 {
			t.Fatalf("inside the window: %+v, want running at 1 of 4", s)
		}
		sleep(time.Hour) // the window closes
		if calls, ended := p.counts(); calls != 1 || ended != 0 {
			t.Fatalf("%d calls, %d ended: want the run cut off at the close", calls, ended)
		}
		if s := h.status("prune-previews"); s.Running || s.Last == nil || s.Last.Summary != "Stopped at the window's close" {
			t.Fatalf("after the window: %+v, want the run ended, stopped", s)
		}

		h.stop() // a restart, and a window that opens later
		h.window(1, 3)
		h.start()
		sleep(40 * time.Minute) // ten minutes into the window
		if calls, _ := p.counts(); calls != 2 {
			t.Fatalf("%d calls, want a new run's Func called", calls)
		}
		sleep(2 * time.Hour)
		h.stop()
		s := h.status("prune-previews")
		if calls, ended := p.counts(); calls != 2 || ended != 1 || s.Last == nil || s.Last.Summary != "Removed 3" {
			t.Fatalf("%d calls, %d ended, last %+v: want the run ended in the window", calls, ended, s.Last)
		}
	})
}

func TestQueuedRunDoesNotShowStoppedFunctionProgress(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		gate := make(chan struct{})
		h := newHarness(t, Task{Name: "backup", Schedule: Nightly, Work: Func(func(ctx context.Context) error {
			Progress(ctx, "copy", 3, 4)
			<-ctx.Done()
			<-gate
			return ctx.Err()
		})})
		h.window(6, 2)
		h.start()
		defer close(gate)
		ctx := context.Background()
		if err := h.r.Start(ctx, "backup"); err != nil {
			t.Fatal(err)
		}
		synctest.Wait()
		if err := h.r.StopRun(ctx, "backup"); err != nil {
			t.Fatal(err)
		}
		if err := h.r.Start(ctx, "backup"); err != nil {
			t.Fatal(err)
		}
		if s := h.status("backup"); !s.Running || s.Step != "" || s.Total != 0 {
			t.Fatalf("queued run: %+v", s)
		}
	})
}

func TestStopCancelsQueuedRunNow(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		p := &plain{took: time.Minute}
		h := newHarness(t, p.task("backup"))
		gate := make(chan struct{})
		h.opt.Ended = func(context.Context, *store.Tx, RunEnd) error {
			<-gate
			return nil
		}
		h.window(6, 2)
		h.start()
		ctx := context.Background()
		if err := h.r.Start(ctx, "backup"); err != nil {
			t.Fatal(err)
		}
		sleep(2 * time.Minute)
		if err := h.r.Start(ctx, "backup"); err != nil {
			t.Fatal(err)
		}
		if err := h.r.StopRun(ctx, "backup"); err != nil {
			t.Fatal(err)
		}
		close(gate)
		sleep(2 * time.Minute)
		if calls, _ := p.counts(); calls != 1 || h.status("backup").Running {
			t.Fatalf("got %d calls, want only the first", calls)
		}
	})
}

// While a Func run's end is being recorded, the task still shows as
// running and its last run is unchanged.
func TestAFuncRunEndsInOneStep(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		p := &plain{took: time.Minute}
		h := newHarness(t, p.task("prune-previews"))
		gate := make(chan struct{})
		h.opt.Ended = func(context.Context, *store.Tx, RunEnd) error {
			<-gate
			return nil
		}
		h.window(6, 2)
		h.start()
		if err := h.r.Start(context.Background(), "prune-previews"); err != nil {
			t.Fatal(err)
		}
		sleep(2 * time.Minute)
		if s := h.status("prune-previews"); !s.Running || s.Last != nil {
			t.Fatalf("while the end is recorded: %+v, want running with no last run yet", s)
		}
		close(gate)
		synctest.Wait()
		h.stop()
		if s := h.status("prune-previews"); s.Running || s.Last == nil || s.Last.Summary != "Removed 3" {
			t.Fatalf("after: %+v, want the run recorded", s)
		}
	})
}

// A task with no PendingCount is counted by what Pending lists, a supplied
// PendingCount wins, and an Uncounted task reports no count.
func TestPendingCount(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f := newFeature(3, time.Minute)
		listed, supplied, uncounted := f.items(), f.items(), f.items()
		listed.PendingCount = nil
		supplied.PendingCount = func(context.Context) (int, error) { return 7, nil }
		uncounted.PendingCount, uncounted.Uncounted = nil, true
		h := newHarness(t,
			Task{Name: "listed", Schedule: Nightly, Work: listed},
			Task{Name: "supplied", Schedule: Nightly, Work: supplied},
			Task{Name: "uncounted", Schedule: Nightly, Work: uncounted},
		)
		h.window(6, 2)
		h.start()
		for name, want := range map[string]int{"listed": 3, "supplied": 7, "uncounted": 0} {
			if s := h.status(name); s.PendingCount != want {
				t.Errorf("%s: %d pending, want %d", name, s.PendingCount, want)
			}
		}

		// A run's progress and summary use the same count.
		if err := h.r.Start(context.Background(), "listed"); err != nil {
			t.Fatal(err)
		}
		sleep(90 * time.Second)
		if s := h.status("listed"); s.Done != 1 || s.Total != 3 {
			t.Errorf("listed, running: %d of %d, want 1 of 3", s.Done, s.Total)
		}
		if err := h.r.StopRun(context.Background(), "listed"); err != nil {
			t.Fatal(err)
		}
		h.stop()
		if s := h.status("listed"); s.Last == nil || s.Last.Summary != "Stopped: 1 done, 2 left" {
			t.Errorf("listed, stopped: %+v", s.Last)
		}
	})
}

// Add panics on what the compiler can't check.
func TestAddPanics(t *testing.T) {
	run := Func(func(context.Context) error { return nil })
	work := newFeature(0, time.Minute).items()
	noPending, noDo := work, work
	noPending.Pending, noDo.Do = nil, nil
	for _, c := range []struct {
		task Task
		want string
	}{
		{Task{Schedule: Nightly, Work: run}, "tasks: a task needs a name"},
		{Task{Name: "none", Schedule: Nightly}, "tasks: a task needs Work, a Func or Items: none"},
		{Task{Name: "nil-func", Schedule: Nightly, Work: Func(nil)}, "tasks: a task needs Work, a Func or Items: nil-func"},
		{Task{Name: "pointer", Schedule: Nightly, Work: &work}, "tasks: a task needs Work, a Func or Items: pointer"},
		{Task{Name: "no-pending", Work: noPending}, "tasks: Items needs Pending and Do: no-pending"},
		{Task{Name: "no-do", Work: noDo}, "tasks: Items needs Pending and Do: no-do"},
		{Task{Name: "on-demand", Schedule: OnDemand, Work: run}, "tasks: a Func needs a schedule: on-demand"},
		{Task{Name: "added", Schedule: Nightly, Work: run}, "tasks: task added twice: added"},
	} {
		h := newHarness(t)
		r := New(h.db, h.settings, events.NewBus(), Options{})
		r.Add(Task{Name: "added", Work: work})
		if got := panicOf(func() { r.Add(c.task) }); got != c.want {
			t.Errorf("Add(%+v) panicked with %v, want %q", c.task, got, c.want)
		}
	}

	synctest.Test(t, func(t *testing.T) {
		h := newHarness(t)
		h.start()
		defer h.stop()
		if got := panicOf(func() { h.r.Add(Task{Name: "late", Work: work}) }); got != "tasks: Add after Run" {
			t.Errorf("Add after Run panicked with %v", got)
		}
	})
}

// panicOf returns what f panicked with, or nil.
func panicOf(f func()) (p any) {
	defer func() { p = recover() }()
	f()
	return nil
}

func TestAskedItemsAreCounted(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f := newFeature(10, time.Minute)
		h := newHarness(t, f.task("refresh"))
		h.window(6, 2)
		h.start()
		ids := slices.Clone(f.left)
		count := func(left int) {
			t.Helper()
			if s := h.status("refresh"); s.Running || len(s.Requests) != 1 || s.Requests[0].Count != left || s.Requests[0].Total != 0 {
				t.Fatalf("requests %+v, want %d left", s.Requests, left)
			}
		}

		h.r.Enqueue("refresh", ids[0])
		synctest.Wait()
		count(1)
		sleep(time.Minute)

		// Finishing work shrinks the count. New requests increase it.
		h.r.Enqueue("refresh", ids[1:4]...)
		synctest.Wait()
		count(3)
		sleep(90 * time.Second)
		count(2)
		h.r.Enqueue("refresh", ids[4:6]...)
		synctest.Wait()
		count(4)
		sleep(2 * time.Minute)
		count(2)
		sleep(2 * time.Minute)
		if s := h.status("refresh"); s.Running || s.Requests != nil || s.Done != 0 || s.Total != 0 || s.PendingCount != 4 {
			t.Fatalf("drained: %+v, want idle with 4 left", s)
		}

		h.r.Enqueue("refresh", ids[6:8]...)
		synctest.Wait()
		count(2)
		sleep(90 * time.Second)
		count(1)
		sleep(time.Minute)
		h.stop()
		if s := h.status("refresh"); s.Last != nil || f.done() != 8 {
			t.Fatalf("%+v after %d done, want every asked item done and no run", s.Last, f.done())
		}
	})
}

// Completing a queued item within the status cache lifetime must not
// increase the run's total. Only new items add to the total.
func TestItemsAskedDuringARunKeepItsCount(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f := newFeature(6, time.Second)
		last := f.left[len(f.left)-1]
		h := newHarness(t, f.task("previews"))
		h.window(6, 2)
		h.start()
		if err := h.r.Start(context.Background(), "previews"); err != nil {
			t.Fatal(err)
		}
		sleep(1500 * time.Millisecond)
		if s := h.status("previews"); s.Done != 1 || s.Total != 6 {
			t.Fatalf("run: %d of %d, want 1 of 6", s.Done, s.Total)
		}
		h.r.Enqueue("previews", last)
		sleep(time.Second)
		if s := h.status("previews"); s.Done != 2 || s.Total != 6 {
			t.Fatalf("run with an asked item: %d of %d, want 2 of 6", s.Done, s.Total)
		}
		sleep(5 * time.Second)
		h.stop()
		if s := h.status("previews"); s.Last == nil || s.Last.Summary != "6 done" || len(f.order) != 6 {
			t.Fatalf("%+v after %d tries, want every item done once", s.Last, len(f.order))
		}
	})
}

// An Uncounted task's asked items show no count of the task's own, only
// the first item's progress.
func TestUncountedAskedItemsShowTheirOwnProgress(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f := newFeature(3, time.Minute)
		w := f.items()
		w.Uncounted = true
		do := w.Do
		w.Do = func(ctx context.Context, i id.ID) error {
			Progress(ctx, "probe", 2, 9)
			return do(ctx, i)
		}
		h := newHarness(t, Task{Name: "scan", Schedule: Every(fixed(12 * time.Hour)), Work: w})
		h.start()
		h.r.Enqueue("scan", f.left...)
		synctest.Wait()
		s := h.status("scan")
		want := RequestStatus{Item: f.left[0], Count: 1, Step: "probe", Done: 2, Total: 9}
		if s.Running || len(s.Requests) != 3 || !slices.Contains(s.Requests, want) {
			t.Fatalf("per item: %+v", s.Requests)
		}
		all, err := h.r.Tasks(context.Background())
		want.Item = id.ID{}
		want.Count = 3
		if err != nil || len(all) != 1 || !slices.Equal(all[0].Requests, []RequestStatus{want}) {
			t.Fatalf("batch: %+v, %v", all, err)
		}
		h.stop()
	})
}

func TestRunResumesEachItemAfterItsOwnPartialRequest(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f := newFeature(2, time.Second)
		slow, fast := f.left[0], f.left[1]
		w := f.items()
		w.Limit = func(config.Settings) int { return 3 }
		q := NewQueue(func(ctx context.Context, i id.ID, _ struct{}, _ bool) error {
			delay := time.Second
			if i == slow {
				delay = time.Hour
			}
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-time.After(delay):
				return nil
			}
		})
		w.Queue = q
		h := newHarness(t, Task{Name: "scan", Schedule: Every(fixed(24 * time.Hour)), Work: w})
		h.start()
		q.Add(slow, func(*struct{}) {})
		q.Add(fast, func(*struct{}) {})
		synctest.Wait()
		if err := h.r.Start(context.Background(), "scan"); err != nil {
			t.Fatal(err)
		}
		sleep(3 * time.Second)
		if got := f.done(); got != 1 {
			t.Fatalf("run finished %d items, want one while the slow request runs", got)
		}
		sleep(time.Hour)
		h.stop()
		if !slices.Equal(f.order, []id.ID{fast, slow}) {
			t.Fatalf("run did %v, want both items once", f.order)
		}
	})
}

func TestRunProgressDoesNotReadIdleBacklog(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f := newFeature(3, time.Second)
		w := f.items()
		var reads atomic.Int32
		pending := w.PendingCount
		w.PendingCount = func(ctx context.Context) (int, error) { reads.Add(1); return pending(ctx) }
		h := newHarness(t, Task{Name: "previews", Schedule: Nightly, Work: w})
		h.window(6, 2)
		h.start()
		if err := h.r.Start(context.Background(), "previews"); err != nil {
			t.Fatal(err)
		}
		sleep(1500 * time.Millisecond)
		if s := h.status("previews"); s.Done != 1 || s.Total != 3 || reads.Load() != 0 {
			t.Fatalf("got %d of %d and %d idle reads", s.Done, s.Total, reads.Load())
		}
		extra := id.New()
		f.mu.Lock()
		f.left = append(f.left, extra)
		f.mu.Unlock()
		h.r.Enqueue("previews", extra)
		sleep(2 * time.Second)
		if s := h.status("previews"); s.Done != 3 || s.Total != 4 {
			t.Fatalf("new request: %d of %d, want 3 of 4", s.Done, s.Total)
		}
	})
}

func TestStatusAfterQuickRun(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f := newFeature(2, time.Second)
		h := newHarness(t, f.task("refresh"))
		h.window(6, 2)
		h.start()
		if got := h.status("refresh").PendingCount; got != 2 {
			t.Fatalf("pending before run = %d, want 2", got)
		}
		if err := h.r.Start(context.Background(), "refresh"); err != nil {
			t.Fatal(err)
		}
		sleep(3 * time.Second)
		if s := h.status("refresh"); s.Running || s.PendingCount != 0 {
			t.Fatalf("after finishing, want idle with no pending items, got %+v", s)
		}
	})
}

func TestCountReadDuringRunCannotRefillCacheAfterItEnds(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f := newFeature(1, time.Second)
		w := f.items()
		wait := make(chan struct{})
		count := w.PendingCount
		w.PendingCount = func(ctx context.Context) (int, error) {
			n, err := count(ctx)
			<-wait
			return n, err
		}
		h := newHarness(t, Task{Name: "refresh", Schedule: Nightly, Work: w})
		h.window(6, 2)
		h.start()
		h.r.Enqueue("refresh", f.left[0])
		result := make(chan int, 1)
		go func() {
			all, err := h.r.Tasks(context.Background())
			if err != nil {
				t.Error(err)
				result <- -1
				return
			}
			result <- all[0].PendingCount
		}()
		synctest.Wait()
		sleep(2 * time.Second)
		close(wait)
		synctest.Wait()
		if got := <-result; got != 0 {
			t.Fatalf("pending from overlapping read = %d, want 0", got)
		}
		if got := h.status("refresh").PendingCount; got != 0 {
			t.Fatalf("pending after a stale read = %d, want 0", got)
		}
	})
}

func TestStatusAfterSkippingLastItem(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f := newFeature(2, time.Second)
		last := f.left[1]
		h := newHarness(t, f.task("refresh"))
		h.window(6, 2)
		h.start()
		if err := h.r.Start(context.Background(), "refresh"); err != nil {
			t.Fatal(err)
		}
		synctest.Wait()
		if err := h.r.StopItem("refresh", last); err != nil {
			t.Fatal(err)
		}
		if got := h.status("refresh").Total; got != 2 {
			t.Fatalf("total during run = %d, want 2", got)
		}
		sleep(2 * time.Second)
		if s := h.status("refresh"); s.Running || s.PendingCount != 1 {
			t.Fatalf("after skipping last item, want idle with 1 pending, got %+v", s)
		}
	})
}

// A worker just finished and Stop removes the last request before the
// next worker starts. No worker remains to refresh the cached count.
func TestStopLastQueuedItemExpiresCounts(t *testing.T) {
	i := id.New()
	r := New(storetest.New(t), nil, events.NewBus(), Options{})
	r.Add(newFeature(1, time.Minute).task("previews"))
	r.Enqueue("previews", i)
	w := r.byName["previews"].items
	w.counted = counted{until: time.Now().Add(countFor), pending: 2}
	if err := r.StopRequests("previews", i); err != nil {
		t.Fatal(err)
	}
	if w.counted.until.After(time.Now()) {
		t.Fatal("pending count still cached after Stop drained the queue")
	}
}

func TestRunEndRefreshesCountsWhileDirectWorkContinues(t *testing.T) {
	w := items{ready: []id.ID{id.New()}}
	w.counted = counted{until: time.Now().Add(countFor), pending: 2}
	tk := task{items: &w, open: &run{}}
	tk.endOpenLocked()
	if w.counted.until.After(time.Now()) {
		t.Fatalf("run end should expire counts, got %+v", w.counted)
	}
}

func TestStopRequestsAndRunIndependently(t *testing.T) {
	for _, stop := range []string{"run", "requests"} {
		t.Run(stop, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				f := newFeature(2, time.Minute)
				a, b := f.left[0], f.left[1]
				w := f.items()
				w.Limit = func(config.Settings) int { return 2 }
				w.Queue = NewQueue(func(ctx context.Context, i id.ID, _ struct{}, _ bool) error {
					Progress(ctx, "probe", 2, 8)
					<-ctx.Done()
					return ctx.Err()
				})
				h := newHarness(t, Task{Name: "scan", Schedule: Every(fixed(time.Hour)), Work: w})
				h.start()
				ctx := context.Background()
				h.r.Enqueue("scan", a)
				synctest.Wait()
				if s := h.status("scan"); s.Running || s.Requests == nil || s.Requests[0].Item != a {
					t.Fatalf("request alone: %+v", s)
				}
				if err := h.r.Start(ctx, "scan"); err != nil {
					t.Fatal(err)
				}
				synctest.Wait()
				if s := h.status("scan"); !s.Running || s.Step != "" || s.Requests == nil || s.Requests[0].Step != "probe" {
					t.Fatalf("overlap: %+v", s)
				}
				if stop == "run" {
					if err := h.r.StopRun(ctx, "scan"); err != nil {
						t.Fatal(err)
					}
					synctest.Wait()
					if s := h.status("scan"); s.Running || s.Requests == nil || s.Requests[0].Item != a || len(h.r.Activity("scan")) != 1 {
						t.Fatalf("after stopping run: %+v", s)
					}
				} else {
					if err := h.r.StopRequests("scan"); err != nil {
						t.Fatal(err)
					}
					synctest.Wait()
					if s := h.status("scan"); !s.Running || s.Requests != nil {
						t.Fatalf("after stopping requests: %+v", s)
					}
					sleep(2 * time.Minute)
					if f.done() != 2 || !slices.Contains(f.order, b) {
						t.Fatal("sweep lost a library")
					}
				}
			})
		})
	}
}

// A direct item can be the entire backlog. Stopping its request must
// release it to the run even for tasks with only a single Do function.
func TestRunKeepsPendingItemWhenRequestStops(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f := newFeature(1, time.Minute)
		h := newHarness(t, f.task("previews"))
		h.window(6, 2)
		h.start()
		ctx := context.Background()
		h.r.Enqueue("previews", f.left[0])
		synctest.Wait()
		if err := h.r.Start(ctx, "previews"); err != nil {
			t.Fatal(err)
		}
		synctest.Wait()
		if s := h.status("previews"); !s.Running || s.Requests == nil {
			t.Fatal("the run ended before the direct request settled")
		}
		if err := h.r.StopRequests("previews"); err != nil {
			t.Fatal(err)
		}
		sleep(2 * time.Minute)
		if s := h.status("previews"); f.done() != 1 || s.Last == nil || s.Last.Summary != "1 done" {
			t.Fatalf("expected the run to finish the item, got %+v", s.Last)
		}
	})
}

func TestReplacementWaitsForCancelledWorker(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f := newFeature(1, time.Second)
		i := f.left[0]
		w := f.items()
		gate := make(chan struct{})
		type call struct {
			details string
			whole   bool
		}
		calls := make(chan call, 2)
		q := NewQueue(func(ctx context.Context, _ id.ID, details string, whole bool) error {
			calls <- call{details, whole}
			Progress(ctx, "probe", 9, 10)
			<-ctx.Done()
			<-gate
			return ctx.Err()
		})
		w.Queue = q
		h := newHarness(t, Task{Name: "scan", Schedule: Every(fixed(time.Hour)), Work: w})
		h.start()
		release := sync.OnceFunc(func() { close(gate) })
		defer release()
		q.Add(i, func(s *string) { *s = "first" })
		synctest.Wait()
		if got := <-calls; got != (call{"first", false}) {
			t.Fatal(got)
		}
		if err := h.r.StopRequests("scan", i); err != nil {
			t.Fatal(err)
		}
		q.Add(i, func(s *string) { *s = "next" })
		h.r.Enqueue("scan", i)
		synctest.Wait()
		a, ok := h.r.Activity("scan")[i]
		if s := h.status("scan"); len(s.Requests) != 1 || s.Requests[0] != (RequestStatus{Item: i, Count: 1}) || !ok || a != (ItemProgress{}) {
			t.Fatalf("waiting request: %+v, activity: %+v", s.Requests, a)
		}
		release()
		synctest.Wait()
		if len(calls) != 1 {
			t.Fatalf("got %d repeats, want one", len(calls))
		}
		if got := <-calls; got != (call{"next", true}) {
			t.Fatal(got)
		}
	})
}

func TestStepChangePublishesDuringThrottle(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		bus := events.NewBus()
		sub := bus.Subscribe(func(events.Scope) bool { return true })
		defer sub.Close()
		var f flight
		ctx := f.start(context.Background(), &Runner{bus: bus})
		defer f.cancel()
		for _, step := range []string{"walk", "probe"} {
			Progress(ctx, step, 0, 1)
			sleep(2 * time.Second)
			select {
			case <-sub.C():
			default:
				t.Fatalf("no progress event for %s", step)
			}
		}
	})
}
