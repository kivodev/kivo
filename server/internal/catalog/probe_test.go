package catalog_test

import (
	"encoding/json"
	"testing"

	"github.com/mmcdole/kivo/internal/catalog"
	"github.com/mmcdole/kivo/internal/media"
)

// A stored track's columns win over its probe JSON, whose flags may be
// older, and describe the track alone when the JSON doesn't parse.
func TestTrackMedia(t *testing.T) {
	stored := catalog.Track{Index: 3, Type: "subtitle", Codec: "subrip", Language: "en", Title: "English SDH", HearingImpaired: true}
	basics := media.Track{Index: 3, Kind: media.Subtitle, Codec: "subrip", Language: "en", Title: "English SDH", HearingImpaired: true}
	probed := basics
	probed.HearingImpaired, probed.Width = false, 1920
	info, err := json.Marshal(probed)
	if err != nil {
		t.Fatal(err)
	}
	full := basics
	full.Width = 1920
	for _, c := range []struct {
		info string
		want media.Track
	}{{string(info), full}, {"", basics}, {`{"Width": 1920, "Height": "bad"}`, basics}} {
		stored.Info = json.RawMessage(c.info)
		if got := stored.Media(); got != c.want {
			t.Errorf("with %q: %+v, want %+v", c.info, got, c.want)
		}
	}
}
