package tasks

import (
	"context"
	"log/slog"
	"time"

	"github.com/mmcdole/kivo/internal/config"
)

// Check at startup and once a minute so settings changes take effect live.
func (r *Runner) schedule(ctx context.Context) {
	ticker := time.NewTicker(tick)
	defer ticker.Stop()
	for {
		r.checkSchedule(ctx, time.Now())
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

// checkSchedule uses the same settings for every task on this tick.
// Record results outside the lock, after all cancellations have been sent.
func (r *Runner) checkSchedule(ctx context.Context, now time.Time) {
	r.mu.Lock()
	st := r.settings.Get()
	windowOpen := maintenanceWindow(st).Contains(now)
	var begun []*task
	closed := map[*task]*run{}
	for _, t := range r.tasks {
		switch {
		case t.windowLimitedLocked() && !windowOpen:
			closed[t] = t.cancelRunLocked()
			continue
		case t.Schedule.kind == onDemand:
			if t.items.pass != nil || now.Before(t.items.nextLook) {
				continue
			}
			t.items.nextLook = now.Add(onDemandRun)
		case t.open == nil:
			if !t.canStartLocked() || !r.dueLocked(t, now, st) {
				continue
			}
			t.open = &run{started: now}
			begun = append(begun, t)
		}
		// Wake open runs too. A worker may have seen the window close
		// and paused before the admin reopened it between ticks.
		r.wakeLocked(t)
	}
	r.mu.Unlock()

	for _, t := range begun {
		slog.InfoContext(ctx, "tasks: run began", "task", t.Name)
	}
	for t, ended := range closed {
		if t.items == nil {
			r.end(ctx, t, ended, Outcome{Summary: "Stopped at the window's close"}, true)
		} else {
			r.endItems(ctx, t, ended, "")
		}
	}
}

func (r *Runner) dueLocked(t *task, now time.Time, st config.Settings) bool {
	switch t.Schedule.kind {
	case nightly:
		// Starting inside the window catches up only if no run finished in it.
		w := maintenanceWindow(st)
		return w.Contains(now) && (t.last == nil || t.last.At.Before(w.Opened(now)))
	case periodic:
		return !now.Before(r.nextIntervalLocked(t, now, t.Schedule.interval(st)))
	default:
		return false
	}
}

// Count from startup if there is no previous run or the clock moved back.
// An overdue run is due now, including after a restart or interval change.
func (r *Runner) nextIntervalLocked(t *task, now time.Time, interval time.Duration) time.Time {
	from := r.boot
	if t.last != nil && !t.last.At.After(now) {
		from = t.last.At
	}
	if next := from.Add(interval); next.After(now) {
		return next
	}
	return now
}

// wakeLocked starts a pass for an open run or an hourly on-demand check.
// Direct requests wake the worker independently of the schedule.
func (r *Runner) wakeLocked(t *task) {
	if t.items != nil && t.items.pass == nil {
		t.items.preparePassLocked()
		r.changed()
	}
	t.signal()
}

// Only automatic nightly runs stop at the close. Run now lets an existing
// run finish even when the admin later changes the window.
func (t *task) windowLimitedLocked() bool {
	return t.open != nil && t.Schedule.IsNightly() && !t.open.manual
}

// Workers recheck the window between ticks before starting more work.
func (r *Runner) canWorkLocked(t *task, now time.Time) bool {
	if t.windowLimitedLocked() {
		return maintenanceWindow(r.settings.Get()).Contains(now)
	}
	return t.open != nil || t.Schedule.kind == onDemand
}

func maintenanceWindow(st config.Settings) window {
	return window{Start: st.MaintenanceStart, End: st.MaintenanceEnd}
}

// cancelRunLocked leaves direct requests alone when the window closes.
func (t *task) cancelRunLocked() *run {
	if t.call != nil {
		t.call.cancel()
	}
	if t.items != nil {
		for _, it := range t.items.busy {
			if it.pass != nil {
				it.cancel()
			}
		}
		t.items.endPassLocked()
	}
	return t.endOpenLocked()
}
