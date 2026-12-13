package tasks

import (
	"context"
	"fmt"
	"slices"
	"time"

	"github.com/mmcdole/kivo/internal/id"
)

// Failed lists a task's items that failed for good.
func (r *Runner) Failed(ctx context.Context, name string) ([]Failure, error) {
	t := r.task(name)
	if t == nil || t.items == nil || t.items.Failed == nil {
		return nil, ErrNotFound
	}
	return t.items.Failed(ctx)
}

// Activity snapshots queued and running items together, so an item
// moving from the queue to a worker stays visible.
func (r *Runner) Activity(name string) map[id.ID]ItemProgress {
	r.mu.Lock()
	defer r.mu.Unlock()
	t := r.byName[name]
	if t == nil || t.items == nil {
		return nil
	}
	return t.items.activityLocked(false)
}

func (w *items) activityLocked(directOnly bool) map[id.ID]ItemProgress {
	out := make(map[id.ID]ItemProgress, len(w.ready)+len(w.busy))
	for _, i := range w.ready {
		out[i] = ItemProgress{}
	}
	for i, worker := range w.busy {
		it, visible := w.visibleLocked(worker, directOnly)
		if !visible {
			continue
		}
		var p ItemProgress
		if it != nil {
			p = ItemProgress{Step: it.step, Done: it.done, Total: it.total, Since: it.since}
		}
		out[i] = p
	}
	return out
}

// A cancelled worker keeps its slot. Only a request waiting behind it
// is visible, with no progress until it starts.
func (w *items) visibleLocked(it *item, directOnly bool) (*item, bool) {
	if it.ctx.Err() == nil && (!directOnly || it.direct) {
		return it, true
	}
	return nil, w.Queue.has(it.id)
}

func (r *Runner) task(name string) *task {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.listedLocked(name)
}

// listedLocked returns the task the Tasks page lists by name, or nil.
func (r *Runner) listedLocked(name string) *task {
	if t := r.byName[name]; t != nil && !t.Hidden {
		return t
	}
	return nil
}

// Tasks returns every task as the Tasks page shows it, in the order they
// were added. Pass task names to list their requests individually.
func (r *Runner) Tasks(ctx context.Context, individual ...string) ([]Status, error) {
	var out []Status
	for _, t := range r.tasks {
		if t.Hidden {
			continue
		}
		s, err := r.status(ctx, t, slices.Contains(individual, t.Name))
		if err != nil {
			return nil, fmt.Errorf("status of task %s: %w", t.Name, err)
		}
		out = append(out, s)
	}
	return out, nil
}

// status builds one task's Status: its schedule, its last run, and the
// progress of its Func in flight or its items.
func (r *Runner) status(ctx context.Context, t *task, individual bool) (Status, error) {
	s, err := r.snapshot(ctx, t, individual)
	if err != nil {
		return Status{}, err
	}
	if t.Wanted == nil || s.Next.IsZero() {
		return s, nil
	}
	wanted, err := t.Wanted(ctx)
	if !wanted {
		s.Next = time.Time{}
	}
	return s, err
}

// Read the feature's counts outside the lock. If the work ended or was
// retried during that read, use the new counts with the new runner state.
func (r *Runner) snapshot(ctx context.Context, t *task, individual bool) (Status, error) {
	w := t.items
	r.mu.Lock()
	for w != nil && t.Schedule.kind != onDemand && !time.Now().Before(w.counted.until) {
		version := w.counted.version
		idle := t.open == nil
		r.mu.Unlock()
		counts, err := w.readCounts(ctx, idle)
		if err != nil {
			return Status{}, err
		}
		r.mu.Lock()
		if w.counted.version == version {
			counts.version = version
			counts.until = time.Now().Add(countFor)
			w.counted = counts
		}
	}
	defer r.mu.Unlock()
	now := time.Now()
	s := Status{Task: t.Task, Last: t.last}
	st := r.settings.Get()
	switch t.Schedule.kind {
	case nightly:
		s.Next = maintenanceWindow(st).Next(now)
	case periodic:
		s.Every = t.Schedule.interval(st)
		s.Next = r.nextIntervalLocked(t, now, s.Every)
	}
	s.Running = t.open != nil || t.ending || t.queued != nil
	if t.items == nil {
		if c := t.call; c != nil && t.open != nil {
			s.Step, s.Done, s.Total = c.step, c.done, c.total
		}
	} else {
		t.items.progressLocked(&s, t, individual)
	}
	return s, nil
}

func (w *items) progressLocked(s *Status, t *task, individual bool) {
	s.Failures = w.counted.failures
	s.PendingCount = w.counted.pending
	if individual {
		for i, p := range w.activityLocked(true) {
			s.Requests = append(s.Requests, RequestStatus{Item: i, Count: 1, Step: p.Step, Done: p.Done, Total: p.Total})
		}
	} else {
		s.Requests = w.batchLocked()
	}
	if run := w.runWorkerLocked(); run != nil {
		s.Step, s.Done, s.Total = run.step, run.done, run.total
	}
	if t.open != nil {
		s.PendingCount = 0
		if total := len(t.open.handled); !w.Uncounted && total > 1 {
			s.Done, s.Total = t.open.done, total
		}
	}
}

// A batch can grow while it runs. Count distinct outstanding items
// and show the oldest worker's current step.
func (w *items) batchLocked() []RequestStatus {
	req := RequestStatus{Count: len(w.ready)}
	var first *item
	for _, worker := range w.busy {
		it, visible := w.visibleLocked(worker, true)
		if !visible {
			continue
		}
		req.Count++
		if it != nil && (first == nil || it.started.Before(first.started)) {
			first = it
		}
	}
	if req.Count == 0 {
		return nil
	}
	if first != nil {
		req.Step, req.Done, req.Total = first.step, first.done, first.total
	}
	return []RequestStatus{req}
}

// counted caches a task's pending count and its number of failed items for
// countFor.
type counted struct {
	version           uint64
	until             time.Time
	pending, failures int
}

// Expire the snapshot at the end of a burst or on retry. An earlier
// database read must not put its stale count back into the cache.
func (w *items) invalidateCountsLocked() {
	w.counted = counted{version: w.counted.version + 1}
}

func (w *items) readCounts(ctx context.Context, idle bool) (counted, error) {
	var c counted
	if idle && !w.Uncounted {
		var err error
		if c.pending, err = w.pendingCount(ctx); err != nil {
			return counted{}, err
		}
	}
	if w.Failed != nil {
		failed, err := w.Failed(ctx)
		if err != nil {
			return counted{}, err
		}
		c.failures = len(failed)
	}
	return c, nil
}
