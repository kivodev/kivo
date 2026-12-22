package api

import (
	"strings"
	"testing"

	"github.com/mmcdole/kivo/internal/api/internal/gen"
)

func TestFailReportLimitsDetail(t *testing.T) {
	// The limit counts characters, not bytes.
	if _, err := failReport(0, gen.PlayerErrorCodeMediaDecodeError, ptr(strings.Repeat("é", 1000))); err != nil {
		t.Errorf("1000 characters: %v", err)
	}
	_, err := failReport(0, gen.PlayerErrorCodeMediaDecodeError, ptr(strings.Repeat("é", 1001)))
	if p, ok := problemFor(err); !ok || len(p.fields) != 1 || p.fields[0].Field != "/detail" {
		t.Errorf("1001 characters: %v", err)
	}
}
