package mediaplan

import (
	"slices"
	"testing"

	"github.com/mmcdole/kivo/internal/catalog"
	"github.com/mmcdole/kivo/internal/id"
)

func TestMIMEType(t *testing.T) {
	for _, c := range []struct{ container, name, want string }{
		{"matroska,webm", "Heat.mkv", "video/x-matroska"},
		{"matroska,webm", "Heat.webm", "video/webm"},
		{"mov,mp4,m4a,3gp,3g2,mj2", "Heat.mp4", "video/mp4"},
		{"mpegts", "Heat.ts", "video/mp2t"},
		{"avi", "Heat.avi", "video/x-msvideo"},
		{"mov,mp4,m4a,3gp,3g2,mj2", "Dune.m4b", "audio/mp4"},
		{"mp3", "Dune 1 of 3.mp3", "audio/mpeg"},
		{"flac", "Dune.flac", "audio/flac"},
		{"flv", "Heat.flv", "application/octet-stream"},
	} {
		if got := MIMEType(c.container, c.name); got != c.want {
			t.Errorf("%s %s: %s, want %s", c.container, c.name, got, c.want)
		}
	}
}

// A play with no version or track chosen plays the version the user last
// played, while the work still has it, else the first in order.
func TestEditionVersions(t *testing.T) {
	first, second := id.New(), id.New()
	versions := []catalog.Version{{ID: first}, {ID: second, Edition: "Final Cut"}}
	for _, c := range []struct {
		name     string
		versions []catalog.Version
		last     id.ID
		want     []catalog.Version
	}{
		{"the last version", versions, second, versions[1:]},
		{"none played", versions, id.ID{}, versions[:1]},
		{"a last version that is gone", versions, id.New(), versions[:1]},
		{"no versions", nil, second, nil},
		{"same edition alternatives", []catalog.Version{{ID: first}, {ID: second}, {ID: id.New(), Edition: "Final Cut"}}, second, []catalog.Version{{ID: second}, {ID: first}}},
	} {
		got := editionVersions(slices.Clone(c.versions), c.last)
		if !slices.EqualFunc(got, c.want, func(a, b catalog.Version) bool { return a.ID == b.ID }) {
			t.Errorf("%s: %v, want %v", c.name, got, c.want)
		}
	}
}
