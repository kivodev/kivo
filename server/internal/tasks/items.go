package tasks

import (
	"context"
	"fmt"
	"log/slog"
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
	request Request
}

// One loop per task owns dispatch. Only scheduled tasks have runs.
func (r *Runner) itemLoop(ctx context.Context, t *task, wg *sync.WaitGroup) {
	if t.Schedule.kind == onDemand {
		ids, err := t.items.Pending(ctx)
		if err != nil {
			slog.ErrorContext(ctx, "tasks: load unfinished items", "task", t.Name, "err", err)
		} else if len(ids) > 0 {
			r.Enqueue(t.Name, ids...)
		}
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
		}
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
			it = w.queue.pop()
		case open != nil:
			it = open.take(w.busy)
		}
	}
	if it == nil {
		if open != nil && len(open.remaining) == 0 && w.runWorkerLocked() == nil {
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

// The oldest active run worker supplies progress. Cancelled workers
// still occupy their slots and IDs, but don't hold up a new run.
func (w *items) runWorkerLocked() *item {
	var first *item
	for _, it := range w.busy {
		if it.direct || it.ctx.Err() != nil {
			continue
		}
		if first == nil || it.started.Before(first.started) {
			first = it
		}
	}
	return first
}

// Leave busy IDs in order until we know whether their requests covered
// the whole item. Only the busy prefix moves, bounded by the worker limit.
func (r *run) take(busy map[id.ID]*item) *item {
	for n := 0; n < len(r.remaining); {
		i := r.remaining[n]
		if busy[i] != nil && !r.handled[i] {
			n++
			continue
		}
		copy(r.remaining[1:n+1], r.remaining[:n])
		r.remaining = r.remaining[1:]
		if !r.handled[i] {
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
	// Reuse the ordered list. The map counts each ID once, including
	// requests that finished while Pending was being read.
	open.remaining = list[:0]
	for _, i := range list {
		if _, known := open.handled[i]; !known {
			open.handled[i] = false
			open.remaining = append(open.remaining, i)
		}
	}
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
	whole := !it.direct || it.request.Whole
	err := guard(it.ctx, func() error {
		if it.direct && w.DoRequested != nil {
			return w.DoRequested(it.ctx, it.id, it.request)
		}
		return w.Do(it.ctx, it.id)
	}, "task", t.Name, "item", it.id)
	r.mu.Lock()
	cancelled := it.ctx.Err() != nil
	it.cancel()
	delete(w.busy, it.id)
	if whole && !cancelled && t.open != nil {
		t.open.recordAttempt(it.id, err)
	}
	if _, waiting := w.queue.pending[it.id]; waiting {
		w.queue.ids = append(w.queue.ids, it.id)
	}
	if t.open == nil {
		w.resetIfIdleLocked()
	}
	r.mu.Unlock()
	if err != nil && !cancelled {
		slog.Warn("tasks: item failed", "task", t.Name, "item", it.id, "err", err)
	}
	t.signal()
	r.changed()
}

// An unsuccessful whole attempt stays pending until the next run.
func (r *run) recordAttempt(i id.ID, err error) {
	if r.handled[i] {
		return
	}
	r.handled[i] = true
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
	t := r.itemTaskLocked(name)
	w := t.items
	for _, i := range items {
		req := w.queue.pending[i]
		req.Whole = true
		w.queue.push(i, w.busy[i] != nil, req)
	}
	t.signal()
	r.changed()
}

// EnqueuePath merges a changed path into the item's next request.
func (r *Runner) EnqueuePath(name string, i, root id.ID, path string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	t := r.itemTaskLocked(name)
	w := t.items
	req := w.queue.pending[i]
	req.AddPath(root, path)
	w.queue.push(i, w.busy[i] != nil, req)
	t.signal()
	r.changed()
}

func (r *Runner) itemTaskLocked(name string) *task {
	t := r.byName[name]
	if t == nil || t.items == nil {
		panic("tasks: enqueue on a task with no items: " + name)
	}
	return t
}

func (w *items) resetIfIdleLocked() {
	if len(w.queue.ids) == 0 && len(w.busy) == 0 {
		w.invalidateCountsLocked()
	}
}

func (w *items) stopRequestsLocked(ids []id.ID) {
	for i, it := range w.busy {
		if len(ids) > 0 && !slices.Contains(ids, i) {
			continue
		}
		if it.direct {
			it.cancel()
		}
	}
	w.queue.remove(ids)
	w.resetIfIdleLocked()
}

// A library stop also applies to a run waiting for a result write.
func (t *task) skipItemsLocked(ids []id.ID) {
	for _, i := range ids {
		if t.open != nil {
			t.open.handled[i] = true
		}
		if t.queued != nil {
			t.queued.handled[i] = true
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
