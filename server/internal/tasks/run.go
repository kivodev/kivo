package tasks

import (
	"context"
	"database/sql"
	"fmt"
	"log/slog"
	"time"

	"github.com/mmcdole/kivo/internal/id"
	"github.com/mmcdole/kivo/internal/store"
	"github.com/mmcdole/kivo/internal/tasks/dbq"
)

// run is a task's open run. It is held in memory only.
type run struct {
	started time.Time // used to log how long the run took
	// manual means Run now asked the run to finish, so it keeps working
	// after the window closes.
	manual bool
	// Item runs re-read Pending until no untried items remain.
	remaining []id.ID
	handled   map[id.ID]bool // every item in the run, true once attempted or stopped
	done      int            // items settled successfully
}

func newRun(manual bool) *run {
	return &run{manual: manual, handled: make(map[id.ID]bool)}
}

// Start is Run now. It lets an active run continue past the window's close.
// If the previous run is still finishing, the request waits for it.
func (r *Runner) Start(ctx context.Context, name string) error {
	r.mu.Lock()
	t := r.listedLocked(name)
	if t == nil || t.Schedule.kind == onDemand {
		r.mu.Unlock()
		return fmt.Errorf("%w: task %s", ErrNotFound, name)
	}
	requested := t.open == nil && t.queued == nil
	if t.open != nil {
		t.open.manual = true
		t.signal()
	} else if requested {
		t.queued = newRun(true)
		r.startRequestedLocked(t)
	}
	r.mu.Unlock()
	if requested {
		r.changed()
		slog.InfoContext(ctx, "tasks: run requested", "task", t.Name)
	}
	return nil
}

// Item workers reserve only their own IDs until they return.
func (t *task) canStartLocked() bool {
	return t.open == nil && !t.ending && t.call == nil
}

// A requested run waits for a previous function call or result write.
func (r *Runner) startRequestedLocked(t *task) {
	if t.queued == nil || !t.canStartLocked() {
		return
	}
	r.beginLocked(t, t.queued, time.Now())
}

// beginLocked is the only transition into an active run.
func (r *Runner) beginLocked(t *task, next *run, now time.Time) {
	t.open, t.queued = next, nil
	next.started = now
	t.signal()
}

// StopRun ends the whole run without dropping direct requests.
func (r *Runner) StopRun(ctx context.Context, name string) error {
	r.mu.Lock()
	t := r.listedLocked(name)
	if t == nil {
		r.mu.Unlock()
		return ErrNotFound
	}
	if t.Unstoppable {
		r.mu.Unlock()
		return ErrNotStoppable
	}
	t.queued = nil
	ended := t.cancelRunLocked()
	r.mu.Unlock()
	if ended != nil {
		r.finish(ctx, t, ended, Outcome{Summary: "Stopped"})
	} else {
		r.changed()
	}
	return nil
}

// Cancelling a run leaves direct requests alone.
func (t *task) cancelRunLocked() *run {
	if t.call != nil {
		t.call.cancel()
	}
	if t.items != nil {
		for _, it := range t.items.busy {
			if !it.direct {
				it.cancel()
			}
		}
	}
	return t.endOpenLocked()
}

// endOpenLocked reserves the task until finish records the result.
func (t *task) endOpenLocked() *run {
	ended := t.open
	if ended != nil {
		if t.items != nil {
			t.items.invalidateCountsLocked()
		}
		t.open, t.ending = nil, true
	}
	return ended
}

// finish records the result outside the lock. Run now can queue one
// successor while the write or a cancelled function is still in flight.
func (r *Runner) finish(ctx context.Context, t *task, ended *run, out Outcome) {
	if t.items != nil {
		out.Summary = r.itemSummary(ctx, t, ended, out.Summary)
	}
	out.At = time.Now()
	var tell *RunEnd
	if (t.Schedule.IsNightly() || ended.manual) && (t.items == nil || ended.done > 0 || out.Error != "") {
		e := r.runEnd(ctx, t, out)
		tell = &e
	}
	err := r.db.Write(context.WithoutCancel(ctx), func(ctx context.Context, tx *store.Tx) error {
		err := dbq.New(tx).EndRun(ctx, dbq.EndRunParams{
			Name: t.Name, Finished: out.At.UnixMilli(), Summary: nullString(out.Summary), Error: nullString(out.Error),
		})
		if err != nil || tell == nil {
			return err
		}
		return r.ended(ctx, tx, *tell)
	})
	if err != nil {
		slog.ErrorContext(ctx, "tasks: record a run's end", "task", t.Name, "err", err)
	}
	r.mu.Lock()
	t.last = &out
	t.ending = false
	r.startRequestedLocked(t)
	r.mu.Unlock()
	if out.Error != "" {
		slog.WarnContext(ctx, "tasks: run failed", "task", t.Name, "err", out.Error)
	} else {
		slog.InfoContext(ctx, "tasks: run ended", "task", t.Name, "summary", out.Summary, "took", out.At.Sub(ended.started).Round(time.Second))
	}
	r.changed()
}

// runEnd builds the RunEnd for Options.Ended, counting the task's failed
// items.
func (r *Runner) runEnd(ctx context.Context, t *task, out Outcome) RunEnd {
	e := RunEnd{Task: t.Name, Outcome: out}
	if t.items != nil && t.items.Failed != nil {
		if failed, err := t.items.Failed(ctx); err == nil {
			e.Failed = len(failed)
		}
	}
	return e
}

func nullString(s string) sql.NullString { return sql.NullString{String: s, Valid: s != ""} }

func (r *Runner) itemSummary(ctx context.Context, t *task, ended *run, prefix string) string {
	left := 0
	if !t.items.Uncounted {
		var err error
		if left, err = t.items.pendingCount(ctx); err != nil {
			slog.ErrorContext(ctx, "tasks: read what's left", "task", t.Name, "err", err)
		}
	}
	s := fmt.Sprintf("%d done", ended.done)
	if left > 0 {
		s += fmt.Sprintf(", %d left", left)
	}
	if prefix != "" {
		s = prefix + ": " + s
	}
	return s
}
