package identify

import (
	"slices"

	"github.com/mmcdole/kivo/internal/catalog"
	"github.com/mmcdole/kivo/internal/id"
	"github.com/mmcdole/kivo/internal/parse"
)

// file is one present media file of a snapshot.
type file struct {
	ID   id.ID
	Rel  string // relative to its folder, '/'-separated
	Size int64
	Gen  int64
	tags map[string]string // as probing read them; nil before probing
}

// entry is a version to be: its parts in order, and what its name says.
type entry struct {
	parts   []file
	guess   parse.Guess // parsed from the first part's name
	edition string      // a movie version's edition label, from its files' tag
	extra   parse.ExtraType
	title   string // an extra's or other video's own title
	season  int    // for a show's extra, its season folder, or -1 for the series
	dir     string // for another video, the folder that makes its collection
}

func (e *entry) ids() []id.ID {
	out := make([]id.ID, len(e.parts))
	for i, p := range e.parts {
		out[i] = p.ID
	}
	return out
}

// unit is what one decision covers, and it becomes one root work. A unit is a
// movie with its versions and extras, a series with its episodes
// and extras, a book, or one other video. A folder holds one unit, or
// several when loose movies share it.
//
// subject is the key the unit's root work is stored by, in its match row
// and its folder link. It is the folder, or for a loose movie the folder
// with the movie's name and year, or the file when there is neither.
type unit struct {
	subject  string
	kind     catalog.WorkKind // KindMovie, KindSeries, KindVideo or KindBook
	title    string
	year     int
	edition  string             // a movie's label, from its folder's edition tag
	country  string             // a country code the folder names, which breaks ties
	alts     []string           // other titles the names suggest, searched after title
	ids      []parse.ExternalID // from names, nearest first
	nfos     []string           // NFO files that may name it, nearest first
	search   bool               // false when nothing in the names is worth searching for
	versions []*entry
	extras   []*entry
}

// A series can consist entirely of extras.
func (u *unit) firstEntry() *entry {
	if len(u.versions) > 0 {
		return u.versions[0]
	}
	return u.extras[0]
}

func (u *unit) localTitle() string {
	if u.title != "" {
		return u.title
	}
	return stem(u.firstEntry().parts[0].Rel)
}

func (u *unit) entries() []*entry {
	if len(u.extras) == 0 {
		return u.versions
	}
	return slices.Concat(u.versions, u.extras)
}

func (u *unit) files(yield func(file) bool) {
	for _, e := range u.entries() {
		for _, f := range e.parts {
			if !yield(f) {
				return
			}
		}
	}
}

func (u *unit) fileIDs() []id.ID {
	ids := make([]id.ID, 0, len(u.versions)+len(u.extras))
	for f := range u.files {
		ids = append(ids, f.ID)
	}
	return ids
}

func (u *unit) has(file id.ID) bool {
	for f := range u.files {
		if f.ID == file {
			return true
		}
	}
	return false
}
