package tasks

import (
	"context"
	"fmt"
	"log/slog"
	"maps"
	"slices"
	"sync"
	"time"

	"github.com/mmcdole/kivo/internal/id"
)

// Direct requests and the active run share a worker limit.
type items struct {
	Items
	queue   itemQueue       // direct requests, in arrival order
	busy    map[id.ID]*item // in flight
	counted counted
}

// item is an item in flight.
type item struct {
	flight
	ctx     context.Context // the context Do gets, carrying the flight for Progress
	id      id.ID
	started time.Time // oldest worker supplies the task step
	direct  bool      // taken from the request queue
	rerun   bool      // requested while in flight, so run once more after returning
}

// One loop per task owns dispatch. Only scheduled tasks have runs.
func (r *Runner) itemLoop(ctx context.Context, t *task, wg *sync.WaitGroup) {
	var recovery <-chan time.Time
	if t.Schedule.kind == onDemand {
		recovery = time.Tick(recoveryInterval)
		r.recoverRequests(ctx, t)
	}
	for ctx.Err() == nil {
		it, open := r.nextWork(ctx, t)
		if it != nil {
			wg.Go(func() { r.do(t, it) })
			continue
		}
		if open != nil {
			err := r.refill(ctx, t, open)
			if err == nil {
				continue
			}
			slog.ErrorContext(ctx, "tasks: read what's left", "task", t.Name, "err", err)
			// A failed read waits for a wake-up instead of spinning.
		}
		select {
		case <-ctx.Done():
			return
		case <-t.wake:
		case <-recovery:
			r.recoverRequests(ctx, t)
		}
	}
}

// The item loop cannot start another worker during the read. Ignore
// workers already started, even if they finish before Pending returns.
func (r *Runner) recoverRequests(ctx context.Context, t *task) {
	w := t.items
	r.mu.Lock()
	busy := maps.Clone(w.busy)
	r.mu.Unlock()
	ids, err := w.Pending(ctx)
	if err != nil {
		slog.ErrorContext(ctx, "tasks: recover pending requests", "task", t.Name, "err", err)
		return
	}
	r.mu.Lock()
	before := len(w.queue.ids)
	for _, i := range ids {
		if busy[i] == nil {
			w.queue.push(i)
		}
	}
	added := len(w.queue.ids) > before
	r.mu.Unlock()
	if added {
		r.changed()
	}
}

// Reserve a worker, ask for a fresh Pending list, or wait for a wake-up.
func (r *Runner) nextWork(ctx context.Context, t *task) (*item, *run) {
	r.mu.Lock()
	defer r.mu.Unlock()
	w := t.items
	open := t.open
	if open != nil && !r.canWorkLocked(t, time.Now()) {
		open = nil
	}
	var it *item
	if len(w.busy) < r.limit(t) {
		switch {
		case len(w.queue.ids) > 0:
			it = &item{id: w.queue.pop(), direct: true}
		case open != nil:
			it = open.take(w.busy)
		}
	}
	if it == nil {
		if open != nil && open.needsPending(w.busy) {
			return nil, open
		}
		return nil, nil
	}
	it.ctx = it.start(ctx, r)
	it.started = it.since
	w.busy[it.id] = it
	r.changed()
	return it, nil
}

func (r *run) needsPending(busy map[id.ID]*item) bool {
	if len(r.remaining) != 0 {
		return false
	}
	for _, it := range busy {
		if !it.direct {
			return false
		}
	}
	return true
}

// Leave busy IDs in order until we know whether their requests covered
// the whole item. Only the busy prefix moves, bounded by the worker limit.
func (r *run) take(busy map[id.ID]*item) *item {
	for n := 0; n < len(r.remaining); {
		i := r.remaining[n]
		if busy[i] != nil && !r.skip[i] {
			n++
			continue
		}
		copy(r.remaining[1:n+1], r.remaining[:n])
		r.remaining = r.remaining[1:]
		if !r.skip[i] {
			return &item{id: i}
		}
	}
	return nil
}

func (r *Runner) refill(ctx context.Context, t *task, open *run) error {
	list, err := t.items.Pending(ctx)
	if err != nil {
		return err
	}
	r.mu.Lock()
	if t.open != open {
		r.mu.Unlock()
		return nil // Stopped or replaced during the read.
	}
	open.remaining = slices.DeleteFunc(list, func(i id.ID) bool { return open.skip[i] })
	if len(open.remaining) != 0 {
		r.mu.Unlock()
		return nil
	}
	t.endOpenLocked()
	r.mu.Unlock()
	r.endItems(ctx, t, open, "")
	return nil
}

// limit is how many of t's items may run at once now, at least one.
func (r *Runner) limit(t *task) int {
	if t.items.Limit == nil {
		return 1
	}
	return max(1, t.items.Limit(r.settings.Get()))
}

// do runs one item outside the lock, then settles it or queues its repeat.
func (r *Runner) do(t *task, it *item) {
	w := t.items
	var whole bool
	err := guard(it.ctx, func() error {
		if it.direct && w.DoRequested != nil {
			var err error
			whole, err = w.DoRequested(it.ctx, it.id)
			return err
		}
		whole = true
		return w.Do(it.ctx, it.id)
	}, "task", t.Name, "item", it.id)
	r.mu.Lock()
	cancelled := it.ctx.Err() != nil
	it.cancel()
	delete(w.busy, it.id)
	if whole && !cancelled && t.open != nil {
		t.open.recordAttempt(it.id, err)
	}
	if it.rerun {
		w.queue.push(it.id)
	}
	if t.open == nil {
		w.resetIfIdleLocked()
	}
	r.startRequestedLocked(t)
	r.mu.Unlock()
	if err != nil && !cancelled {
		slog.Warn("tasks: item left for a later attempt", "task", t.Name, "item", it.id, "err", err)
	}
	t.signal()
	r.changed()
}

// An unsuccessful whole attempt stays pending until the next run.
func (r *run) recordAttempt(i id.ID, err error) {
	if r.skip[i] {
		return
	}
	r.skip[i] = true
	if err == nil {
		r.done++
	}
}

// endItems ends an Items task's run. Its summary says how many items the run
// settled and how many are left, after prefix, such as "Stopped".
func (r *Runner) endItems(ctx context.Context, t *task, ended *run, prefix string) {
	left := 0
	if !t.items.Uncounted {
		var err error
		if left, err = t.items.pendingCount(ctx); err != nil {
			slog.ErrorContext(ctx, "tasks: read what's left", "task", t.Name, "err", err)
		}
	}
	r.end(ctx, t, ended, Outcome{Summary: settledSummary(prefix, ended.done, left)}, ended.done > 0)
}

// settledSummary is an item run's summary: how many items it settled and
// how many it left, after prefix.
func settledSummary(prefix string, settled, left int) string {
	s := fmt.Sprintf("%d done", settled)
	if left > 0 {
		s += fmt.Sprintf(", %d left", left)
	}
	if prefix != "" {
		s = prefix + ": " + s
	}
	return s
}

// Enqueue has an Items task do the given items now, whether or not the
// window is open. They go ahead of the run's items, in the order enqueued
// and within the task's limit, and no run begins. An item enqueued while in
// flight is done once more afterwards. The line is held in memory only. An
// item lost to a restart is still pending in the feature's tables.
func (r *Runner) Enqueue(name string, items ...id.ID) {
	r.mu.Lock()
	defer r.mu.Unlock()
	t := r.byName[name]
	if t == nil || t.items == nil {
		panic("tasks: enqueue on a task with no items: " + name)
	}
	w := t.items
	for _, i := range items {
		if it := w.busy[i]; it != nil {
			it.rerun = true
		} else {
			w.queue.push(i)
		}
	}
	t.signal()
	r.changed()
}

func (w *items) resetIfIdleLocked() {
	if len(w.queue.ids) == 0 && len(w.busy) == 0 {
		w.invalidateCountsLocked()
	}
}

// Cancel workers before discarding their requests. A late worker must
// see cancellation before it can take a new request for the same ID.
func (w *items) stopRequestsLocked(ids []id.ID) {
	for i, it := range w.busy {
		if len(ids) > 0 && !slices.Contains(ids, i) {
			continue
		}
		// A request may also be waiting behind a run worker.
		it.rerun = false
		if it.direct {
			it.cancel()
		}
	}
	w.queue.remove(ids)
	w.resetIfIdleLocked()
	if w.Discard != nil {
		w.Discard(ids...)
	}
}

// A library stop applies even while Run now waits for cancelled workers.
func (t *task) skipItemsLocked(ids []id.ID) {
	for _, i := range ids {
		if t.open != nil {
			t.open.skip[i] = true
		}
		if t.queued != nil {
			t.queued.skip[i] = true
		}
		if it := t.items.busy[i]; it != nil && !it.direct {
			it.cancel()
		}
	}
}

// Retry forgets the failures of a task's given items, or of all its failed
// items when none are given, and enqueues them. The task's counts are read
// afresh afterwards.
func (r *Runner) Retry(ctx context.Context, name string, items ...id.ID) error {
	t := r.task(name)
	if t == nil || t.items == nil || t.items.Retry == nil {
		return ErrNotFound
	}
	again, err := t.items.Retry(ctx, items...)
	if err != nil {
		return err
	}
	r.mu.Lock()
	t.items.invalidateCountsLocked()
	r.mu.Unlock()
	r.Enqueue(name, again...)
	return nil
}
