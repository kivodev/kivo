package workquery

import (
	"errors"
	"testing"

	"github.com/mmcdole/kivo/internal/catalog"
	"github.com/mmcdole/kivo/internal/id"
)

func TestSavedQuery(t *testing.T) {
	q := Query{Kinds: []catalog.WorkKind{catalog.KindMovie}}
	raw, err := q.Saved()
	if err != nil || raw != `{"version":1,"kinds":["movie"]}` {
		t.Fatalf("saved %q, %v", raw, err)
	}
	parsed, problems := Parse(raw)
	if len(problems) > 0 || parsed.Version != 1 || len(parsed.Kinds) != 1 || parsed.Kinds[0] != catalog.KindMovie {
		t.Fatalf("parsed %+v, %v", parsed, problems)
	}
	q.LibraryIDs = []id.ID{id.New()}
	raw, err = q.Saved()
	parsed, problems = Parse(raw)
	if err != nil || len(problems) > 0 || parsed.Version != 2 || len(parsed.LibraryIDs) != 1 || parsed.LibraryIDs[0] != q.LibraryIDs[0] {
		t.Fatalf("lost library scope: %s %v %v", raw, err, problems)
	}
	var invalid *InvalidError
	if raw, err := (Query{}).Saved(); raw != "" || !errors.As(err, &invalid) || invalid.Problems[0].Pointer != "/kinds" {
		t.Errorf("invalid query saved as %q, %v", raw, err)
	}
}
