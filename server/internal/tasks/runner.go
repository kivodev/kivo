package tasks

import (
	"context"
	"fmt"
	"log/slog"
	"runtime/debug"
	"sync"
	"time"

	"github.com/mmcdole/kivo/internal/config"
	"github.com/mmcdole/kivo/internal/events"
	"github.com/mmcdole/kivo/internal/id"
	"github.com/mmcdole/kivo/internal/store"
	"github.com/mmcdole/kivo/internal/tasks/dbq"
)

const (
	tick        = time.Minute     // how often the schedule and the window are checked
	noticeEvery = 5 * time.Second // throttle counts within a step
	countFor    = 5 * time.Second // how long a task's pending count is reused
)

// Runner runs the tasks.
type Runner struct {
	db       *store.DB
	q        *dbq.Queries
	settings *config.Store // holds the window, the limits and the intervals
	bus      *events.Bus
	ended    func(ctx context.Context, tx *store.Tx, e RunEnd) error // Options.Ended

	// Methods whose names end in Locked need mu held.
	mu      sync.Mutex
	tasks   []*task // in the order they were added
	byName  map[string]*task
	started bool
	boot    time.Time
}

// Options are the runner's optional hooks.
type Options struct {
	// Ended is called when a night run or a Run now run ends, if the run
	// did something or failed. It runs in the transaction that records the
	// run's end.
	Ended func(ctx context.Context, tx *store.Tx, e RunEnd) error
}

// New returns a runner over db's task table. The window, the limits and
// the intervals are read from settings each time they're needed. The
// runner publishes tasksChanged on bus at every change the Tasks pages
// show. Counts within a step are throttled to every 5 seconds.
// Add the tasks, then call Run.
func New(db *store.DB, settings *config.Store, bus *events.Bus, opt Options) *Runner {
	if opt.Ended == nil {
		opt.Ended = func(context.Context, *store.Tx, RunEnd) error { return nil }
	}
	return &Runner{db: db, q: dbq.New(db.Reader()), settings: settings, bus: bus, ended: opt.Ended, byName: map[string]*task{}}
}

// changed tells admins the Tasks pages changed.
func (r *Runner) changed() {
	r.bus.Publish(events.Event{Kind: events.TasksChanged, Scope: events.Scope{AdminOnly: true}})
}

// task is an added task and its state. Runner.mu guards the state.
type task struct {
	Task
	// wake is buffered 1. A send means the task's work may go on.
	wake chan struct{}

	open   *run     // the active run, if any
	ending bool     // its result is being recorded
	queued *run     // Run now waiting for the previous run to finish
	last   *Outcome // the last recorded run

	fn    Func    // a Func task's work, or nil
	call  *flight // fn in flight, or nil
	items *items  // an Items task's work, or nil
}

// AddGroups registers each service's tasks in display order.
func (r *Runner) AddGroups(groups ...[]Task) {
	for _, group := range groups {
		for _, t := range group {
			r.Add(t)
		}
	}
}

// Add adds a task. Call it while wiring the server, before Run.
func (r *Runner) Add(t Task) {
	r.mu.Lock()
	defer r.mu.Unlock()
	switch {
	case r.started:
		panic("tasks: Add after Run")
	case t.Name == "":
		panic("tasks: a task needs a name")
	case r.byName[t.Name] != nil:
		panic("tasks: task added twice: " + t.Name)
	}
	tk := &task{Task: t, wake: make(chan struct{}, 1)}
	switch w := t.Work.(type) {
	case Func:
		if w == nil {
			panic("tasks: a task needs Work, a Func or Items: " + t.Name)
		}
		if t.Schedule.kind == onDemand {
			panic("tasks: a Func needs a schedule: " + t.Name)
		}
		tk.fn = w
	case Items:
		if w.Pending == nil || w.Do == nil {
			panic("tasks: Items needs Pending and Do: " + t.Name)
		}
		if w.Queue == nil {
			w.Queue = &Queue[struct{}]{}
		}
		tk.items = &items{Items: w, busy: map[id.ID]*item{}}
		w.Queue.bind(r, tk)
	default:
		panic("tasks: a task needs Work, a Func or Items: " + t.Name)
	}
	r.tasks = append(r.tasks, tk)
	r.byName[t.Name] = tk
}

// Run runs the tasks until ctx ends and everything in flight has returned.
// A run that was open when the server stopped isn't resumed. The schedule
// begins the next one.
func (r *Runner) Run(ctx context.Context) error {
	rows, err := r.q.Tasks(ctx)
	if err != nil {
		return fmt.Errorf("read task runs: %w", err)
	}
	now := time.Now()
	r.mu.Lock()
	if r.started {
		r.mu.Unlock()
		panic("tasks: Run called twice")
	}
	r.started, r.boot = true, now
	for _, row := range rows {
		t := r.byName[row.Name]
		if t == nil {
			continue // a task no longer added
		}
		t.last = &Outcome{At: time.UnixMilli(row.Finished), Summary: row.Summary.String, Error: row.Error.String}
	}
	r.mu.Unlock()

	var wg sync.WaitGroup
	for _, t := range r.tasks {
		if t.items == nil {
			wg.Go(func() { r.funcLoop(ctx, t) })
		} else {
			wg.Go(func() { r.itemLoop(ctx, t, &wg) })
		}
	}
	wg.Go(func() { r.schedule(ctx) })
	wg.Wait()
	return nil
}

// funcLoop calls a Func task's work while its open run is working, then
// waits to be woken.
func (r *Runner) funcLoop(ctx context.Context, t *task) {
	for {
		if ended, out := r.callFunc(ctx, t); ended != nil {
			r.finish(ctx, t, ended, out)
		}
		select {
		case <-ctx.Done():
			return
		case <-t.wake:
		}
	}
}

// callFunc calls t's Func if its open run is working now. When the Func
// returns on its own, the run ends, and callFunc returns it with the Func's
// summary or error. When the window's close or Stop cancels the Func, they
// end the run themselves. A shutdown leaves the run unrecorded.
func (r *Runner) callFunc(ctx context.Context, t *task) (*run, Outcome) {
	r.mu.Lock()
	if !r.canWorkLocked(t, time.Now()) {
		r.mu.Unlock()
		return nil, Outcome{}
	}
	open, c := t.open, &flight{}
	cctx := c.start(ctx, r)
	t.call = c
	r.mu.Unlock()
	r.changed()

	err := guard(cctx, func() error { return t.fn(cctx) }, "task", t.Name)
	cancelled := cctx.Err() != nil
	c.cancel()

	r.mu.Lock()
	t.call = nil
	var ended *run
	out := Outcome{Summary: c.summary}
	if !cancelled && t.open == open {
		ended = t.endOpenLocked()
	}
	r.startRequestedLocked(t)
	r.mu.Unlock()
	if ended == nil {
		r.changed()
		return nil, Outcome{}
	}
	if err != nil {
		out.Error = err.Error()
	}
	return ended, out
}

// flight is a Func or Do call in flight. It holds how to cancel the call
// and what the call reported through Progress and Summarize.
type flight struct {
	r      *Runner
	cancel context.CancelFunc

	// Runner.mu guards the fields below.
	step        string
	done, total int
	since       time.Time // when it reached step
	summary     string
	noticed     time.Time // when its progress was last published
}

// start prepares f to run under ctx. It returns the context to pass to the
// Func or Do, which carries f for Progress and Summarize.
func (f *flight) start(ctx context.Context, r *Runner) context.Context {
	ctx, f.cancel = context.WithCancel(ctx)
	f.r, f.since = r, time.Now()
	return context.WithValue(ctx, flightKey{}, f)
}

func (f *flight) progress(step string, done, total int) {
	r := f.r
	r.mu.Lock()
	changed := step != f.step
	if changed {
		f.since = time.Now()
	}
	f.step, f.done, f.total = step, done, total
	tell := changed || time.Since(f.noticed) >= noticeEvery
	if tell {
		f.noticed = time.Now()
	}
	r.mu.Unlock()
	if tell {
		r.changed()
	}
}

func (f *flight) summarize(summary string) {
	f.r.mu.Lock()
	f.summary = summary
	f.r.mu.Unlock()
}

// guard calls a Func or Do. It turns a panic into an error and logs the
// stack.
func guard(ctx context.Context, f func() error, attrs ...any) (err error) {
	defer func() {
		if p := recover(); p != nil {
			slog.ErrorContext(ctx, "tasks: panicked", append(attrs, "panic", p, "stack", string(debug.Stack()))...)
			err = fmt.Errorf("panic: %v", p)
		}
	}()
	return f()
}

func (t *task) signal() {
	select {
	case t.wake <- struct{}{}:
	default:
	}
}

// StopItem stops one item in both the run and the request queue.
func (r *Runner) StopItem(name string, i id.ID) error {
	return r.stopRequests(name, []id.ID{i}, true)
}

// StopRequests cancels only direct requests, all of them if no IDs are given.
func (r *Runner) StopRequests(name string, items ...id.ID) error {
	return r.stopRequests(name, items, false)
}

func (r *Runner) stopRequests(name string, items []id.ID, skipRun bool) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	t := r.listedLocked(name)
	if t == nil || t.items == nil {
		return ErrNotFound
	}
	if t.Unstoppable {
		return ErrNotStoppable
	}
	t.items.stopRequestsLocked(items)
	if skipRun {
		t.skipItemsLocked(items)
	}
	r.changed()
	return nil
}
