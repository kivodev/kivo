package workquery

import (
	"errors"
	"testing"

	"github.com/mmcdole/kivo/internal/catalog"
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
	var invalid *InvalidError
	if raw, err := (Query{}).Saved(); raw != "" || !errors.As(err, &invalid) || invalid.Problems[0].Pointer != "/kinds" {
		t.Errorf("invalid query saved as %q, %v", raw, err)
	}
}
