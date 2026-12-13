package tasks

import (
	"context"
	"slices"

	"github.com/mmcdole/kivo/internal/id"
)

// RequestQueue holds one pending request per item, including repeats waiting
// for a worker to return. Runner.mu protects it and the ready list together.
type RequestQueue interface {
	bind(*Runner, *task)
	whole(id.ID)
	has(id.ID) bool
	take(id.ID) *item
	remove([]id.ID)
}

// Queue lets a feature accumulate details for a partial request. Register
// it on one Items task before calling Add. Ordinary tasks only enqueue IDs.
type Queue[T any] struct {
	r       *Runner
	t       *task
	pending map[id.ID]request[T]
	do      func(context.Context, id.ID, T, bool) error
}

type request[T any] struct {
	details T
	whole   bool
}

// NewQueue calls do with the accumulated details and whether the request
// must cover the whole item. A whole request retains any partial details.
func NewQueue[T any](do func(ctx context.Context, i id.ID, details T, whole bool) error) *Queue[T] {
	return &Queue[T]{do: do}
}

func (q *Queue[T]) bind(r *Runner, t *task) {
	if q.t != nil {
		panic("tasks: request queue already registered")
	}
	q.r, q.t = r, t
	q.pending = make(map[id.ID]request[T])
}

// Add updates the next request under the runner lock. The update must
// only change the supplied value and must not retain it or do I/O.
func (q *Queue[T]) Add(i id.ID, update func(*T)) {
	q.r.mu.Lock()
	defer q.r.mu.Unlock()
	req := q.pending[i]
	update(&req.details)
	q.putLocked(i, req)
	q.t.signal()
	q.r.changed()
}

func (q *Queue[T]) whole(i id.ID) {
	req := q.pending[i]
	req.whole = true
	q.putLocked(i, req)
}

// A busy ID joins the back of the line only when its worker returns.
func (q *Queue[T]) putLocked(i id.ID, req request[T]) {
	w := q.t.items
	if !q.has(i) && w.busy[i] == nil {
		w.ready = append(w.ready, i)
	}
	q.pending[i] = req
}

func (q *Queue[T]) has(i id.ID) bool {
	_, ok := q.pending[i]
	return ok
}

func (q *Queue[T]) take(i id.ID) *item {
	req := q.pending[i]
	delete(q.pending, i)
	it := &item{id: i, direct: true, partial: !req.whole}
	if q.do != nil {
		it.do = func(ctx context.Context, i id.ID) error { return q.do(ctx, i, req.details, req.whole) }
	}
	return it
}

func (q *Queue[T]) remove(ids []id.ID) {
	w := q.t.items
	if len(ids) == 0 {
		w.ready = nil
		clear(q.pending)
		return
	}
	before := len(q.pending)
	for _, i := range ids {
		delete(q.pending, i)
	}
	if len(q.pending) != before {
		w.ready = slices.DeleteFunc(w.ready, func(i id.ID) bool { return !q.has(i) })
	}
}
