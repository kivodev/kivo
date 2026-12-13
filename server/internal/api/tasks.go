package api

import (
	"context"
	"time"

	"github.com/mmcdole/kivo/internal/api/internal/gen"
	"github.com/mmcdole/kivo/internal/id"
	"github.com/mmcdole/kivo/internal/scan"
	"github.com/mmcdole/kivo/internal/tasks"
)

func (h *libraryHandlers) ListTasks(ctx context.Context, _ gen.ListTasksRequestObject) (gen.ListTasksResponseObject, error) {
	all, err := h.tasks.Tasks(ctx)
	if err != nil {
		return nil, err
	}
	out := gen.TaskList{Items: make([]gen.Task, len(all))}
	for i, t := range all {
		out.Items[i] = task(t)
		if t.Name == scan.TaskScanLibraries && t.Requests != nil && t.Requests.Count == 1 {
			if l, err := h.catalog.Library(ctx, t.Requests.Item); err == nil {
				out.Items[i].Requests.LibraryName = &l.Name
			}
		}
	}
	return gen.ListTasks200JSONResponse(out), nil
}

// task puts a task on the wire.
func task(t tasks.Status) gen.Task {
	out := gen.Task{
		ID: gen.TaskName(t.Name), Section: gen.TaskSection(t.Section()), Nightly: t.Schedule.IsNightly(), PendingCount: t.PendingCount,
		Running: t.Running, Stoppable: t.Running && !t.Unstoppable,
	}
	if items, ok := t.Work.(tasks.Items); ok && items.Failed != nil {
		out.FailedCount = ptr(t.Failures)
	}
	if t.Last != nil {
		out.LastRun = &gen.TaskRun{FinishedAt: t.Last.At.UTC(), Summary: opt(t.Last.Summary), Error: opt(t.Last.Error)}
	}
	if t.Every > 0 {
		out.EveryMinutes = ptr(int(t.Every / time.Minute))
	}
	if !t.Next.IsZero() {
		out.NextRunAt = ptr(t.Next.UTC())
	}
	if req := t.Requests; req != nil {
		out.Requests = &gen.TaskRequests{Count: req.Count, Stoppable: !t.Unstoppable,
			Progress: gen.TaskProgress{Step: optAs[gen.TaskStep](req.Step), Done: req.Done, Total: req.Total}}
	}
	if t.Running {
		out.Progress = &gen.TaskProgress{Step: optAs[gen.TaskStep](t.Step), Done: t.Done, Total: t.Total}
	}
	return out
}

func (h *libraryHandlers) RunTask(ctx context.Context, req gen.RunTaskRequestObject) (gen.RunTaskResponseObject, error) {
	if err := h.tasks.Start(ctx, req.Task); err != nil {
		return nil, err
	}
	return gen.RunTask204Response{}, nil
}

func (h *libraryHandlers) StopTask(ctx context.Context, req gen.StopTaskRequestObject) (gen.StopTaskResponseObject, error) {
	var err error
	switch {
	case req.Params.Scope == nil:
		err = h.tasks.Stop(ctx, req.Task)
	case *req.Params.Scope == gen.StopTaskParamsScopeRequests:
		err = h.tasks.StopRequests(ctx, req.Task)
	case *req.Params.Scope == gen.StopTaskParamsScopeRun:
		err = h.tasks.StopRun(ctx, req.Task)
	default:
		return nil, invalid("unknown stop scope", field("scope", "invalid"))
	}
	if err != nil {
		return nil, err
	}
	return gen.StopTask204Response{}, nil
}

func (h *libraryHandlers) ListTaskFailures(ctx context.Context, req gen.ListTaskFailuresRequestObject) (gen.ListTaskFailuresResponseObject, error) {
	failed, err := h.tasks.Failed(ctx, req.Task)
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

func (h *libraryHandlers) RetryTask(ctx context.Context, req gen.RetryTaskRequestObject) (gen.RetryTaskResponseObject, error) {
	var items []id.ID
	if req.Body != nil {
		items = deref(req.Body.ItemIds)
	}
	if err := h.tasks.Retry(ctx, req.Task, items...); err != nil {
		return nil, err
	}
	return gen.RetryTask204Response{}, nil
}
