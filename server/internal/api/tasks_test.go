package api

import (
	"context"
	"net/http"
	"slices"
	"testing"
	"time"

	"github.com/mmcdole/kivo/internal/catalog"
	"github.com/mmcdole/kivo/internal/downloads"
	"github.com/mmcdole/kivo/internal/id"
	"github.com/mmcdole/kivo/internal/identify"
	"github.com/mmcdole/kivo/internal/metadata"
	"github.com/mmcdole/kivo/internal/scan"
	"github.com/mmcdole/kivo/internal/store"
)

type taskList struct {
	Scheduled []map[string]any
	OnDemand  []map[string]any
}

func (e *env) activity(name string) map[string]any {
	e.t.Helper()
	for _, a := range decode[taskList](e.t, e.do("GET", "/api/v1/tasks", e.adminToken, nil)).OnDemand {
		if a["taskId"] == name {
			return a
		}
	}
	return nil
}

// task is a task's row from the Tasks page.
func (e *env) task(name string) map[string]any {
	e.t.Helper()
	rows := decode[taskList](e.t, e.do("GET", "/api/v1/tasks", e.adminToken, nil))
	i := slices.IndexFunc(rows.Scheduled, func(t map[string]any) bool { return t["id"] == name })
	if i < 0 {
		e.t.Fatalf("tasks %v: no %s", rows.Scheduled, name)
	}
	return rows.Scheduled[i]
}

// Each row of the Tasks page has its section and schedule. Only tasks that
// keep failures have a failure count. Progress and Stop appear only while
// a task runs. Run now and Stop answer 204, and Stop records the run's
// end.
func TestTasks(t *testing.T) {
	e := newEnv(t, serving{})
	rows := decode[taskList](t, e.do("GET", "/api/v1/tasks", e.adminToken, nil))
	var names []string
	for _, r := range rows.Scheduled {
		names = append(names, r["id"].(string))
	}
	if len(names) == 0 || names[0] != "scan-libraries" || slices.Contains(names, "library-changes") {
		t.Fatalf("tasks in the order %v", names)
	}

	scans := e.task("scan-libraries")
	if scans["section"] != "library" || scans["nightly"] != false || scans["everyMinutes"] != 720.0 || scans["nextRunAt"] == nil || scans["failedCount"] != 0.0 ||
		scans["running"] != false || scans["stoppable"] != false || scans["progress"] != nil || scans["lastRun"] != nil {
		t.Errorf("scans %v", scans)
	}
	if prune := e.task("prune-previews"); prune["section"] != "maintenance" || prune["nightly"] != true || prune["everyMinutes"] != nil || prune["nextRunAt"] == nil ||
		prune["failedCount"] != nil || prune["progress"] != nil {
		t.Errorf("previews cleanup %v", prune)
	}
	if subs := e.task("extract-subtitles"); subs["section"] != "library" || subs["nightly"] != true || subs["nextRunAt"] == nil || subs["failedCount"] != 0.0 {
		t.Errorf("subtitles %v", subs)
	}
	if len(rows.OnDemand) != 0 {
		t.Errorf("idle requests: %v", rows.OnDemand)
	}
	// The scan's interval is the rescan setting's.
	e.do("PATCH", "/api/v1/settings", e.adminToken, map[string]any{"rescanEveryMinutes": 30})
	if scans := e.task("scan-libraries"); scans["everyMinutes"] != 30.0 {
		t.Errorf("scans %v after the rescan setting is 30 minutes", scans)
	}

	// After Run now, the task is running, has progress, and can be
	// stopped.
	if w := e.do("POST", "/api/v1/tasks/prune-previews/run", e.adminToken, nil); w.Code != http.StatusNoContent || w.Body.Len() != 0 {
		t.Fatalf("run now: %d %s", w.Code, w.Body.String())
	}
	prune := e.task("prune-previews")
	if prune["running"] != true || prune["stoppable"] != true || prune["progress"] == nil {
		t.Errorf("running %v", prune)
	}
	if w := e.do("POST", "/api/v1/tasks/prune-previews/stop?scope=run", e.adminToken, nil); w.Code != http.StatusNoContent {
		t.Fatalf("stop: %d %s", w.Code, w.Body.String())
	}
	prune = e.task("prune-previews")
	last, _ := prune["lastRun"].(map[string]any)
	if prune["running"] != false || prune["stoppable"] != false || prune["progress"] != nil || last == nil || last["finishedAt"] == nil || last["summary"] != "Stopped" || last["error"] != nil {
		t.Errorf("stopped %v", prune)
	}

	// Work that always finishes runs without Stop.
	e.d.Tasks.Enqueue(downloads.TaskPrepareDownloads, id.New())
	downloads := e.activity("prepare-downloads")
	if p, _ := downloads["progress"].(map[string]any); downloads["itemCount"] != 1.0 || downloads["stoppable"] != false || p["total"] != 0.0 {
		t.Errorf("a download asked for %v", downloads)
	}
	for _, name := range []string{"prepare-downloads", "library-changes"} {
		if w := e.do("POST", "/api/v1/tasks/"+name+"/stop?scope=requests", e.adminToken, nil); w.Code != http.StatusConflict || problemCode(w) != "notStoppable" {
			t.Errorf("stop %s: %d %s", name, w.Code, problemCode(w))
		}
	}
	// An on-demand row has no runs.
	if w := e.do("POST", "/api/v1/tasks/library-changes/run", e.adminToken, nil); w.Code != http.StatusNotFound {
		t.Errorf("run an on-demand task: %d", w.Code)
	}
	if w := e.do("POST", "/api/v1/tasks/scan-libraries/run", e.nobodyToken, nil); w.Code != http.StatusForbidden {
		t.Errorf("run now as a viewer: %d", w.Code)
	}
}

// Identification is a hidden task: it isn't a row of the Tasks page and can't
// be asked for by its name. Enqueuing it leaves the scan task row idle.
func TestScanRowMatching(t *testing.T) {
	e := newEnv(t, serving{})
	_, other := e.b.Library(catalog.Videos)
	fix := e.b.File(other, "Garden/Pond.mkv")
	e.b.Write(func(ctx context.Context, tx *store.Tx) error {
		_, err := tx.ExecContext(ctx, `UPDATE media_file SET probed = generation`)
		return err
	})
	scans := func() map[string]any {
		t.Helper()
		rows := decode[taskList](t, e.do("GET", "/api/v1/tasks", e.adminToken, nil))
		if slices.ContainsFunc(rows.Scheduled, func(r map[string]any) bool { return r["id"] == identify.TaskIdentifyMedia }) {
			t.Errorf("tasks list identify media: %v", rows.Scheduled)
		}
		return e.task(scan.TaskScanLibraries)
	}
	for _, req := range [][2]string{{"POST", "run"}, {"POST", "stop?scope=run"}, {"GET", "failures"}, {"POST", "retry"}} {
		if w := e.do(req[0], "/api/v1/tasks/identify-media/"+req[1], e.adminToken, nil); w.Code != http.StatusNotFound {
			t.Errorf("%s identify media: %d", req[1], w.Code)
		}
	}
	e.d.Tasks.Enqueue(identify.TaskIdentifyMedia, fix)
	if r := scans(); r["running"] != false || r["stoppable"] != false || r["progress"] != nil || r["pendingCount"] != 0.0 {
		t.Errorf("identifying what no scan asked for: %v", r)
	}
}

// A task has no next run when every library is set never to do its work.
// The other tasks keep their next runs.
func TestTasksWithEveryLibrarySetToNever(t *testing.T) {
	e := newEnv(t, serving{})
	err := e.b.DB.Write(context.Background(), func(ctx context.Context, tx *store.Tx) error {
		_, err := tx.ExecContext(ctx, `UPDATE library SET previews = 'never', markers = 'never', refresh_days = 0`)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	tasks := decode[taskList](t, e.do("GET", "/api/v1/tasks", e.adminToken, nil))
	for _, task := range tasks.Scheduled {
		switch never := slices.Contains([]string{"refresh-metadata", "make-previews", "find-markers"}, task["id"].(string)); {
		case never && task["nextRunAt"] != nil:
			t.Errorf("%v runs next with every library set to never", task["id"])
		case !never && task["nextRunAt"] == nil:
			t.Errorf("%v has no next run", task["id"])
		}
	}
}

// A task's failures are listed by what each item is. Retry forgets the
// failures of the named items, or of every item, and has them done now.
func TestTaskFailures(t *testing.T) {
	e := newEnv(t, serving{})
	failed := func(work id.ID, reason string, at time.Time) {
		e.b.Write(func(ctx context.Context, tx *store.Tx) error {
			_, err := tx.ExecContext(ctx, `UPDATE work SET refresh_error = ?, refreshed_at = ? WHERE id = ?`, reason, at.UnixMilli(), work)
			return err
		})
	}
	failed(e.heat.Work, "TMDb has no such movie", time.Now().Add(-time.Hour))
	failed(e.episode.Work, "TMDb timed out", time.Now())

	path := "/api/v1/tasks/" + metadata.TaskRefreshMetadata
	before := e.task(metadata.TaskRefreshMetadata)
	if before["failedCount"] != 2.0 {
		t.Errorf("refreshes %v", before)
	}
	got := decode[list](t, e.do("GET", path+"/failures", e.adminToken, nil))
	if len(got.Items) != 2 {
		t.Fatalf("failures %v", got.Items)
	}
	ep, heat := got.Items[0], got.Items[1] // newest first
	if ep["itemId"] != e.episode.Work.String() || ep["title"] != "Seeded Series · S1 · E1" || ep["reason"] != "TMDb timed out" || ep["failedAt"] == nil {
		t.Errorf("the episode's failure %v", ep)
	}
	if heat["itemId"] != e.heat.Work.String() || heat["title"] != "Heatwave Seeded" || heat["reason"] != "TMDb has no such movie" {
		t.Errorf("the movie's failure %v", heat)
	}

	// Retry one.
	if w := e.do("POST", path+"/retry", e.adminToken, map[string]any{"itemIds": []string{e.heat.Work.String()}}); w.Code != http.StatusNoContent {
		t.Fatalf("retry one: %d %s", w.Code, w.Body.String())
	}
	if got := decode[list](t, e.do("GET", path+"/failures", e.adminToken, nil)); len(got.Items) != 1 || got.Items[0]["itemId"] != e.episode.Work.String() {
		t.Errorf("after retrying the movie: %v", got.Items)
	}
	if task := e.task(metadata.TaskRefreshMetadata); task["failedCount"] != 1.0 || task["running"] != false || e.activity(metadata.TaskRefreshMetadata)["progress"].(map[string]any)["total"] != 0.0 {
		t.Errorf("refreshes after retrying the movie %v", task)
	}

	// Retry every one.
	if w := e.do("POST", path+"/retry", e.adminToken, nil); w.Code != http.StatusNoContent {
		t.Fatalf("retry all: %d %s", w.Code, w.Body.String())
	}
	if got := decode[list](t, e.do("GET", path+"/failures", e.adminToken, nil)); len(got.Items) != 0 {
		t.Errorf("after retrying all: %v", got.Items)
	}
	if task := e.task(metadata.TaskRefreshMetadata); task["failedCount"] != 0.0 || task["running"] != false || e.activity(metadata.TaskRefreshMetadata)["itemCount"] != 2.0 || task["pendingCount"] != before["pendingCount"].(float64)+2 {
		t.Errorf("refreshes after retrying all %v", task)
	}

	// A task that keeps no failures has none to list or retry.
	if w := e.do("GET", "/api/v1/tasks/prune-previews/failures", e.adminToken, nil); w.Code != http.StatusNotFound {
		t.Errorf("failures of a cleanup: %d", w.Code)
	}
	if w := e.do("POST", "/api/v1/tasks/prepare-downloads/retry", e.adminToken, nil); w.Code != http.StatusNotFound {
		t.Errorf("retry downloads: %d", w.Code)
	}
}

func TestTaskStopScope(t *testing.T) {
	e := newEnv(t, serving{})
	const path = "/api/v1/tasks/scan-libraries"
	post := func(action string, want int) {
		t.Helper()
		if w := e.do("POST", path+action, e.adminToken, nil); w.Code != want {
			t.Fatalf("%s: %d %s", action, w.Code, w.Body.String())
		}
	}
	e.d.Tasks.Enqueue(scan.TaskScanLibraries, e.lib)
	post("/run", http.StatusNoContent)
	post("/stop", http.StatusBadRequest)
	post("/stop?scope=unknown", http.StatusBadRequest)
	post("/stop?scope=run", http.StatusNoContent)
	if s := e.task(scan.TaskScanLibraries); s["running"] != false || e.activity(scan.TaskScanLibraries) == nil {
		t.Fatalf("stopping run affected requests: %v", s)
	}
	post("/run", http.StatusNoContent)
	other, _ := e.b.Library(catalog.Videos)
	e.d.Tasks.Enqueue(scan.TaskScanLibraries, other)
	post("/stop?scope=run&libraryId="+other.String(), http.StatusBadRequest)
	post("/stop?scope=requests&libraryId="+e.lib.String(), http.StatusNoContent)
	if a := e.activity(scan.TaskScanLibraries); a["libraryId"] != other.String() {
		t.Fatalf("expected other scan: %v", a)
	}
	post("/stop?scope=requests", http.StatusNoContent)
	if s := e.task(scan.TaskScanLibraries); s["running"] != true || e.activity(scan.TaskScanLibraries) != nil {
		t.Fatalf("stopping requests affected run: %v", s)
	}
}
