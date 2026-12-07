package query

import (
	"fmt"
	"math"
	"strconv"
	"strings"

	"github.com/mmcdole/kivo/internal/id"
)

// Page is one page of a listing that is read in order by cursor: History and
// Missing files. A grid is read by position instead (see GridPage).
type Page[T any] struct {
	Items []T
	Next  Cursor // empty on the last page
	Total int    // the listing's size, set only on the first page (no cursor)
}

// Cursor marks where the next page of a listing starts. It is opaque, so
// pass back what Page.Next returned. The empty Cursor asks for the first
// page.
type Cursor string

// Page sizes: the default when a request asks for none, and the most a
// request may ask for.
const (
	defaultLimit = 60
	maxLimit     = 200
)

// pageLimit checks a requested page size. Zero asks for the default.
func pageLimit(n int) (int, error) {
	switch {
	case n == 0:
		return defaultLimit, nil
	case n < 0 || n > maxLimit:
		return 0, invalid("limit", "outOfRange", fmt.Sprintf("limit %d", n))
	}
	return n, nil
}

// position is the sort key of the last item a page returned. The page's
// Cursor carries it as "<list>.<at>.<id>", so the next page starts after
// that item (keyset paging). A position names its listing, so a cursor from
// one listing can't be replayed against another.
type position struct {
	List string
	At   int64
	ID   id.ID
}

func (p position) cursor() Cursor {
	return Cursor(fmt.Sprintf("%s.%d.%s", p.List, p.At, p.ID))
}

// decode reads c, which must belong to list. The empty cursor asks for the
// first page, and decode reports it with ok false.
func (c Cursor) decode(list string) (position, bool, error) {
	if c == "" {
		return position{}, false, nil
	}
	l, rest, ok := strings.Cut(string(c), ".")
	atStr, idStr, ok2 := strings.Cut(rest, ".")
	if !ok || !ok2 || l != list {
		return position{}, false, invalid("after", "invalid", "cursor")
	}
	at, err := strconv.ParseInt(atStr, 10, 64)
	if err != nil {
		return position{}, false, invalid("after", "invalid", "cursor")
	}
	uid, err := id.Parse(idStr)
	if err != nil {
		return position{}, false, invalid("after", "invalid", "cursor")
	}
	return position{List: l, At: at, ID: uid}, true, nil
}

// page trims the one extra row each listing fetches to learn whether there
// is a next page. It makes the cursor from the last item kept.
func page[T any](items []T, limit int, total int, key func(T) position) Page[T] {
	p := Page[T]{Items: items, Total: total}
	if len(items) > limit {
		p.Items = items[:limit]
		p.Next = key(p.Items[limit-1]).cursor()
	}
	if p.Items == nil {
		p.Items = []T{}
	}
	return p
}

// startDesc is the key at the start of a listing by a descending numeric
// key, before every real key.
const startDesc = math.MaxInt64
