package tasks

import (
	"slices"

	"github.com/mmcdole/kivo/internal/id"
)

// itemQueue keeps direct requests in order, once per ID. Runner.mu guards it.
type itemQueue struct {
	ids     []id.ID
	present map[id.ID]bool
}

func (q *itemQueue) push(i id.ID) {
	if q.present[i] {
		return
	}
	if q.present == nil {
		q.present = make(map[id.ID]bool)
	}
	q.ids = append(q.ids, i)
	q.present[i] = true
}

func (q *itemQueue) pop() id.ID {
	i := q.ids[0]
	q.ids = q.ids[1:]
	delete(q.present, i)
	return i
}

// Skip the queue scan when Stop only targets running items.
func (q *itemQueue) remove(drop map[id.ID]bool) {
	before := len(q.present)
	for i := range drop {
		delete(q.present, i)
	}
	if len(q.present) != before {
		q.ids = slices.DeleteFunc(q.ids, func(i id.ID) bool { return drop[i] })
	}
}
