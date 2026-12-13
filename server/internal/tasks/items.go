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

// items is an Items task's work: what the task does, its pass, the items
// enqueued, and the items in flight.
type items struct {
	Items
	pass     *pass
	nextLook time.Time // when an on-demand task next looks for pending items

	queue   itemQueue       // direct requests, in arrival order
	busy    map[id.ID]*item // in flight
	counted counted
	// settled counts finished requests in the current burst. A scheduled
	// run counts its own completions on run.done.
	settled int
}

// pass is one walk through the items a task has left. It reads Pending and
// works through the list. Then it reads Pending again, less the items it
// already did, until nothing new turns up. A failed item counts as done for
// the pass, so the next pass tries it again, not this one.
type pass struct {
	remaining []id.ID
	skip      map[id.ID]bool // already attempted or explicitly stopped this pass
}

// item is an item in flight.
type item struct {
	flight
	ctx     context.Context // the context Do gets, carrying the flight for Progress
	id      id.ID
	started time.Time // oldest worker supplies the task step
	pass    *pass     // the pass it came from, or nil if it was enqueued
	rerun   bool      // requested while in flight, so run once more after returning
}

// itemLoop starts an Items task's items whenever one may start, then waits
// to be woken.
func (r *Runner) itemLoop(ctx context.Context, t *task, wg *sync.WaitGroup) {
	for {
		r.fill(ctx, t, wg)
		select {
		case <-ctx.Done():
			return
		case <-t.wake:
		}
	}
}

// fill starts every item that may start now. It reads Pending again
// whenever the pass runs out.
func (r *Runner) fill(ctx context.Context, t *task, wg *sync.WaitGroup) {
	for ctx.Err() == nil {
		it, p := r.nextWork(ctx, t)
		switch {
		case it != nil:
			wg.Go(func() { r.do(t, it) })
		case p != nil:
			list, err := t.items.Pending(ctx)
			r.mu.Lock()
			ended := r.refillLocked(t, p, list, err)
			r.mu.Unlock()
			if ended != nil {
				r.endItems(ctx, t, ended, "")
			}
		default:
			return
		}
	}
}

// nextWork reserves one worker or returns the pass that needs a fresh
// Pending list. Both nil means wait for a wake-up.
func (r *Runner) nextWork(ctx context.Context, t *task) (*item, *pass) {
	r.mu.Lock()
	defer r.mu.Unlock()
	w := t.items
	p := w.pass
	if p != nil && !r.canWorkLocked(t, time.Now()) {
		p = nil
	}
	if w.needsRefillLocked(p) {
		return nil, p
	}
	if len(w.busy) >= r.limit(t) {
		return nil, nil
	}
	it := w.takeLocked(p)
	if it == nil {
		// All remaining entries may have been stopped or handled directly.
		if w.needsRefillLocked(p) {
			return nil, p
		}
		return nil, nil
	}
	it.ctx = it.start(ctx, r)
	it.started = it.since
	w.busy[it.id] = it
	r.changed()
	return it, nil
}

func (w *items) needsRefillLocked(p *pass) bool {
	if p == nil || len(p.remaining) != 0 {
		return false
	}
	for _, it := range w.busy {
		if it.pass == p {
			return false
		}
	}
	return true
}

// Direct requests get the next free worker, even outside the window.
func (w *items) takeLocked(p *pass) *item {
	if len(w.queue.ids) > 0 {
		return &item{id: w.queue.pop()}
	}
	if p == nil {
		return nil
	}
	// Keep unresolved direct requests in the pass. Only move the busy
	// prefix (bounded by the worker limit) when taking an item past it.
	for n := 0; n < len(p.remaining); {
		i := p.remaining[n]
		if w.DoRequested != nil && w.busy[i] != nil && !p.skip[i] {
			n++
			continue
		}
		copy(p.remaining[1:n+1], p.remaining[:n])
		p.remaining = p.remaining[1:]
		if !p.skip[i] && w.busy[i] == nil {
			return &item{id: i, pass: p}
		}
	}
	return nil
}

// refillLocked sets a pass's next list from what Pending read, less the
// items already attempted or claimed in full. If nothing new is
// left, the pass ends and so does the run, which refillLocked returns.
func (r *Runner) refillLocked(t *task, p *pass, list []id.ID, err error) *run {
	w := t.items
	if w.pass != p {
		return nil // the pass was stopped or ended meanwhile
	}
	if err != nil {
		slog.Error("tasks: read what's left", "task", t.Name, "err", err)
		w.endPassLocked() // a later tick begins another pass
		return nil
	}
	list = slices.DeleteFunc(list, func(i id.ID) bool {
		return p.skip[i] || (w.DoRequested == nil && (w.busy[i] != nil || w.queue.present[i]))
	})
	if len(list) == 0 {
		w.endPassLocked()
		return t.endOpenLocked()
	}
	p.remaining = list
	return nil
}

func (w *items) endPassLocked() {
	w.pass = nil
	w.invalidateCountsLocked()
	if w.idleLocked() {
		w.settled = 0
	}
}

func (w *items) preparePassLocked() {
	w.pass = &pass{skip: map[id.ID]bool{}}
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
	requested := it.pass == nil && w.DoRequested != nil
	whole := !requested
	err := guard(it.ctx, func() error {
		if requested {
			var err error
			whole, err = w.DoRequested(it.ctx, it.id)
			return err
		}
		return w.Do(it.ctx, it.id)
	}, "task", t.Name, "item", it.id)
	r.mu.Lock()
	cancelled := it.ctx.Err() != nil
	settled := err == nil && !cancelled
	it.cancel()
	delete(w.busy, it.id)
	if p := w.pass; whole && !cancelled && p != nil && !p.skip[it.id] && !t.runRequested && (it.pass == nil || it.pass == p) {
		p.skip[it.id] = true
		if t.open != nil && settled {
			t.open.done++
		}
	}
	if it.rerun {
		w.queue.push(it.id)
	} else if settled && (it.pass == nil || t.Schedule.kind == onDemand) {
		w.settled++
	}
	if t.Schedule.kind != onDemand && !w.hasRequestsLocked() {
		w.settled = 0
	}
	w.resetIfIdleLocked()
	r.startRequestedLocked(t)
	r.mu.Unlock()
	if err != nil && !cancelled {
		slog.Warn("tasks: item left for a later pass", "task", t.Name, "item", it.id, "err", err)
	}
	t.signal()
	r.changed()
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

func (w *items) hasRequestsLocked() bool {
	if len(w.queue.ids) != 0 {
		return true
	}
	for _, it := range w.busy {
		if it.pass == nil || it.rerun {
			return true
		}
	}
	return false
}

func (w *items) idleLocked() bool {
	return w.pass == nil && len(w.queue.ids) == 0 && len(w.busy) == 0
}

// A burst ends when its last item finishes or Stop drops the rest.
func (w *items) resetIfIdleLocked() {
	if w.idleLocked() {
		w.settled = 0
		w.invalidateCountsLocked()
	}
}

// Cancel workers before discarding their requests. A late worker must
// see cancellation before it can take a new request for the same ID.
func (w *items) stopLocked(ids []id.ID) {
	if len(ids) == 0 {
		// Whole-run cancellation belongs to cancelRunLocked.
		for _, it := range w.busy {
			it.rerun = false
			if it.pass == nil {
				it.cancel()
			}
		}
		w.settled = 0
		w.queue = itemQueue{}
	} else {
		drop := make(map[id.ID]bool, len(ids))
		for _, i := range ids {
			drop[i] = true
			if it := w.busy[i]; it != nil {
				it.rerun = false
				it.cancel()
			}
			if w.pass != nil {
				w.pass.skip[i] = true
			}
		}
		w.queue.remove(drop)
		if !w.hasRequestsLocked() {
			w.settled = 0
		}
		w.resetIfIdleLocked()
	}
	if w.Discard != nil {
		w.Discard(ids...)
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
