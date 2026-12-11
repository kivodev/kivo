package mediaplan_test

import (
	"slices"
	"testing"

	"github.com/mmcdole/kivo/internal/delivery"
	"github.com/mmcdole/kivo/internal/mediaplan"
	"github.com/mmcdole/kivo/internal/mediaplan/plantest"
	"github.com/mmcdole/kivo/internal/transcode"
)

// The transcode must receive the exact index used to plan a remux.
func TestRemuxPreservesKeyframes(t *testing.T) {
	f := plantest.New(t, 0)
	movie := f.Movie("Remux", "mkv", 8_000_000)
	planner := f.Planner()
	plan, err := planner.Plan(t.Context(), mediaplan.Request{
		User: f.Caller.User, Selection: mediaplan.Selection{Work: movie.Work},
		Input: delivery.Input{Caps: plantest.Browser},
	})
	if err != nil {
		t.Fatal(err)
	}
	var spec transcode.Spec
	err = mediaplan.RunTranscode(t.Context(), planner, plan, f.Activity, func(s transcode.Spec) error { spec = s; return nil })
	if err != nil {
		t.Fatal(err)
	}
	want, _, _ := plantest.Every2s{}.Keyframes(t.Context(), "")
	if !slices.Equal(spec.File.Keyframes, want) {
		t.Errorf("transcode got %d keyframes, want %d matching the index", len(spec.File.Keyframes), len(want))
	}
}
