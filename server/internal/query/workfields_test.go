package query

import (
	"testing"

	"github.com/mmcdole/kivo/internal/workquery"
)

func TestFieldBindings(t *testing.T) {
	fields := workquery.Fields()
	if len(fields) != len(fieldsByKey) {
		t.Fatalf("%d fields but %d SQL bindings", len(fields), len(fieldsByKey))
	}
	for key, f := range fieldsByKey {
		if f.Key != key || f.Sortable != (f.sort != "") {
			t.Errorf("%s: SQL binding disagrees with field catalog", key)
		}
		if f.bits != nil {
			for _, value := range f.Inline {
				if f.bits[value.Value] == 0 {
					t.Errorf("%s: missing bit for %q", key, value.Value)
				}
			}
		}
	}
}
