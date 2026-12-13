package tasks

import (
	"slices"

	"github.com/mmcdole/kivo/internal/id"
)

// Request describes the work queued for one item. A whole request keeps
// explicit paths too, since their timestamps may hide changes.
type Request struct {
	Whole bool
	Paths map[id.ID]map[string]bool
}

// AddPath records one changed path under its root.
func (r *Request) AddPath(root id.ID, path string) {
	if r.Paths == nil {
		r.Paths = make(map[id.ID]map[string]bool)
	}
	if r.Paths[root] == nil {
		r.Paths[root] = make(map[string]bool)
	}
	r.Paths[root][path] = true
}

// pending includes repeats. Only IDs ready to run go into ids.
type itemQueue struct {
	ids     []id.ID
	pending map[id.ID]Request
}

func (q *itemQueue) push(i id.ID, busy bool, req Request) {
	if q.pending == nil {
		q.pending = make(map[id.ID]Request)
	}
	if _, exists := q.pending[i]; !exists && !busy {
		q.ids = append(q.ids, i)
	}
	q.pending[i] = req
}

func (q *itemQueue) pop() *item {
	i := q.ids[0]
	q.ids = q.ids[1:]
	req := q.pending[i]
	delete(q.pending, i)
	return &item{id: i, direct: true, request: req}
}

// No IDs means drop every request. Avoid scanning the queue when
// none of the selected items is waiting.
func (q *itemQueue) remove(ids []id.ID) {
	if len(ids) == 0 {
		*q = itemQueue{}
		return
	}
	before := len(q.pending)
	for _, i := range ids {
		delete(q.pending, i)
	}
	if len(q.pending) != before {
		q.ids = slices.DeleteFunc(q.ids, func(i id.ID) bool { _, ok := q.pending[i]; return !ok })
	}
}
