package tasks

import (
	"context"
	"fmt"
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
	w := t.items
	out := make(map[id.ID]ItemProgress, len(w.queue.ids)+len(w.busy))
	for _, i := range w.queue.ids {
		out[i] = ItemProgress{}
	}
	for i, it := range w.busy {
		out[i] = ItemProgress{Step: it.step, Done: it.done, Total: it.total, Since: it.since}
	}
	return out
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
// were added.
func (r *Runner) Tasks(ctx context.Context) ([]Status, error) {
	var out []Status
	for _, t := range r.tasks {
		if t.Hidden {
			continue
		}
		s, err := r.status(ctx, t)
		if err != nil {
			return nil, fmt.Errorf("status of task %s: %w", t.Name, err)
		}
		out = append(out, s)
	}
	return out, nil
}

// status builds one task's Status: its schedule, its last run, and the
// progress of its Func in flight or its items.
func (r *Runner) status(ctx context.Context, t *task) (Status, error) {
	s, err := r.snapshot(ctx, t)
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
func (r *Runner) snapshot(ctx context.Context, t *task) (Status, error) {
	w := t.items
	r.mu.Lock()
	for w != nil && !time.Now().Before(w.counted.until) {
		version := w.counted.version
		r.mu.Unlock()
		counts, err := w.readCounts(ctx)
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
	if t.items == nil {
		s.Running = t.call != nil || t.open != nil && r.canWorkLocked(t, now) || t.ending
		if c := t.call; c != nil {
			s.Step, s.Done, s.Total = c.step, c.done, c.total
		}
	} else {
		working := t.open != nil && t.items.pass != nil && r.canWorkLocked(t, now)
		t.items.progressLocked(&s, working)
		s.Running = s.Running || t.ending
	}
	return s, nil
}

// progressLocked fills in an Items task's Status. Unless the task is
// Uncounted, progress is the items settled since it was last idle, out of
// those plus the items left: everything pending while its run is working,
// otherwise the items in line or in flight. A count of one is left out, so
// a single item shows only its step. With no count, progress is that of
// the first item in flight, if it reports any.
func (w *items) progressLocked(s *Status, working bool) {
	inLine := len(w.queue.ids) + len(w.busy)
	s.Running = inLine > 0 || working
	if !w.Uncounted {
		left := inLine
		if working {
			left = w.counted.pending
		} else {
			s.PendingCount = w.counted.pending
		}
		if total := w.settled + left; (working || left > 0) && total > 1 {
			s.Done, s.Total = w.settled, total
		}
	}
	s.Failures = w.counted.failures
	var first *item
	for _, it := range w.busy {
		if first == nil || it.started.Before(first.started) {
			first = it
		}
	}
	if first != nil {
		s.Step = first.step
		if s.Total == 0 {
			s.Done, s.Total = first.done, first.total
		}
	}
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

func (w *items) readCounts(ctx context.Context) (counted, error) {
	var c counted
	if !w.Uncounted {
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
