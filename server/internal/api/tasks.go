package api

import (
	"bytes"
	"context"
	"slices"
	"time"

	"github.com/mmcdole/kivo/internal/api/internal/gen"
	"github.com/mmcdole/kivo/internal/id"
	"github.com/mmcdole/kivo/internal/scan"
	"github.com/mmcdole/kivo/internal/tasks"
)

func (h *libraryHandlers) GetTaskOverview(ctx context.Context, _ gen.GetTaskOverviewRequestObject) (gen.GetTaskOverviewResponseObject, error) {
	all, err := h.tasks.Tasks(ctx, scan.TaskScanLibraries)
	if err != nil {
		return nil, err
	}
	out := gen.TaskOverview{Scheduled: []gen.Task{}, OnDemand: []gen.TaskRequestGroup{}}
	for _, t := range all {
		if t.Section() != tasks.SectionOnDemand {
			out.Scheduled = append(out.Scheduled, task(t))
		}
		names, err := h.scanNames(ctx, t)
		if err != nil {
			return nil, err
		}
		for _, r := range t.Requests {
			activity := gen.TaskRequestGroup{TaskID: gen.TaskID(t.Name), ItemCount: r.Count, Stoppable: !t.Unstoppable,
				Progress: gen.TaskProgress{Step: optAs[gen.TaskStep](r.Step), Done: r.Done, Total: r.Total}}
			if t.Name == scan.TaskScanLibraries {
				activity.LibraryID = &r.Item
				activity.LibraryName = opt(names[r.Item])
			}
			out.OnDemand = append(out.OnDemand, activity)
		}
	}
	return gen.GetTaskOverview200JSONResponse(out), nil
}

// Keep scan rows stable between updates and resolve all library names in one read.
func (h *libraryHandlers) scanNames(ctx context.Context, t tasks.Status) (map[id.ID]string, error) {
	if t.Name != scan.TaskScanLibraries || len(t.Requests) == 0 {
		return nil, nil
	}
	slices.SortFunc(t.Requests, func(a, b tasks.RequestStatus) int { return bytes.Compare(a.Item[:], b.Item[:]) })
	ids := make([]id.ID, len(t.Requests))
	for i, r := range t.Requests {
		ids[i] = r.Item
	}
	return h.catalog.Subjects(ctx, ids)
}

// task puts a task on the wire.
func task(t tasks.Status) gen.Task {
	out := gen.Task{
		ID: gen.TaskID(t.Name), Section: gen.TaskSection(t.Section()), Nightly: t.Schedule.IsNightly(), PendingCount: t.PendingCount,
		Running: t.Running, Stoppable: t.Running && !t.Unstoppable,
	}
	if items, ok := t.Work.(tasks.Items); ok && items.Failed != nil {
		out.FailedCount = ptr(t.Failures)
	}
	if t.Last != nil {
		out.LastRun = &gen.TaskRunSummary{FinishedAt: t.Last.At.UTC(), Summary: opt(t.Last.Summary), Error: opt(t.Last.Error)}
	}
	if t.Every > 0 {
		out.EveryMinutes = ptr(int(t.Every / time.Minute))
	}
	if !t.Next.IsZero() {
		out.NextRunAt = ptr(t.Next.UTC())
	}
	if t.Running {
		out.Progress = &gen.TaskProgress{Step: optAs[gen.TaskStep](t.Step), Done: t.Done, Total: t.Total}
	}
	return out
}

func (h *libraryHandlers) RunTask(ctx context.Context, req gen.RunTaskRequestObject) (gen.RunTaskResponseObject, error) {
	if err := h.tasks.Start(ctx, string(req.ID)); err != nil {
		return nil, err
	}
	return gen.RunTask204Response{}, nil
}

func (h *libraryHandlers) StopTask(ctx context.Context, req gen.StopTaskRequestObject) (gen.StopTaskResponseObject, error) {
	taskID := string(req.ID)
	var err error
	switch {
	case req.Params.LibraryID != nil:
		if taskID != scan.TaskScanLibraries || req.Params.Scope != gen.StopTaskParamsScopeRequests {
			return nil, invalid("libraryId requires a requested scan", field("libraryId", "invalid"))
		}
		err = h.tasks.StopRequests(taskID, *req.Params.LibraryID)
	case req.Params.Scope == gen.StopTaskParamsScopeRequests:
		err = h.tasks.StopRequests(taskID)
	case req.Params.Scope == gen.StopTaskParamsScopeRun:
		err = h.tasks.StopRun(ctx, taskID)
	default:
		return nil, invalid("unknown stop scope", field("scope", "invalid"))
	}
	if err != nil {
		return nil, err
	}
	return gen.StopTask204Response{}, nil
}

func (h *libraryHandlers) ListTaskFailures(ctx context.Context, req gen.ListTaskFailuresRequestObject) (gen.ListTaskFailuresResponseObject, error) {
	failed, err := h.tasks.Failed(ctx, string(req.ID))
	if err != nil {
		return nil, err
	}
	ids := make([]id.ID, len(failed))
	for i, f := range failed {
		ids[i] = f.Item
	}
	names, err := h.catalog.Subjects(ctx, ids)
	if err != nil {
		return nil, err
	}
	out := gen.TaskFailureList{Items: make([]gen.TaskFailure, len(failed))}
	for i, f := range failed {
		out.Items[i] = gen.TaskFailure{ItemID: f.Item, Title: opt(names[f.Item]), Reason: f.Reason, FailedAt: f.At.UTC()}
	}
	return gen.ListTaskFailures200JSONResponse(out), nil
}

func (h *libraryHandlers) RetryFailedItems(ctx context.Context, req gen.RetryFailedItemsRequestObject) (gen.RetryFailedItemsResponseObject, error) {
	var items []id.ID
	if req.Body != nil {
		items = deref(req.Body.ItemIds)
	}
	if err := h.tasks.Retry(ctx, string(req.ID), items...); err != nil {
		return nil, err
	}
	return gen.RetryFailedItems204Response{}, nil
}
