package metadata

import (
	"cmp"
	"context"
	"encoding/json"
	"path"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/mmcdole/kivo/internal/catalog"
	"github.com/mmcdole/kivo/internal/metadata/dbq"
	"github.com/mmcdole/kivo/internal/parse"
)

// tagDate matches a release date as tags write it: a year, optionally
// followed by a month and day.
var tagDate = regexp.MustCompile(`^\d{4}(?:-\d{2}(?:-\d{2})?)?`)

// bookOf describes a book from its first file's path and tags.
//
// The folders come first, laid out as Author/Title, Author/Series/Title or
// Author/Series/Book N - Title. The tags fill in what the folders don't say.
// The narrator, description, year and publisher can always come from tags.
// The series comes from tags only when there is no series folder. Names are
// used as written.
func bookOf(rel string, tags map[string]string) catalog.WorkMetadata {
	folder := parse.BookFolder(rel)
	p := parse.ParseBookPath(folder)
	b := &catalog.BookMetadata{Series: []catalog.SeriesRef{}}
	m := catalog.WorkMetadata{Book: b, Overview: clean(tags["description"], maxOverview), Companies: []string{}}
	if pub := clean(tags["publisher"], maxName); pub != "" {
		m.Companies = []string{pub} // the publisher
	}

	stem := strings.TrimSuffix(path.Base(rel), path.Ext(rel))
	m.Title = clean(cmp.Or(p.Title, tags["album"], stem), maxTitle)

	b.Authors = p.Authors
	if len(b.Authors) == 0 {
		b.Authors = parse.SplitAuthors(cmp.Or(tags["album_artist"], tags["artist"]))
	}
	b.Narrators = parse.SplitNarrators(cmp.Or(p.Narrator, tags["composer"]))

	date := tagDate.FindString(tags["date"])
	if p.Year != 0 && year(date) != p.Year {
		date = strconv.Itoa(p.Year)
	}
	m.ReleaseDate, m.Year = date, year(date)

	b.ASIN = cmp.Or(p.ASIN, parse.BracketedASIN(stem), tags["asin"])

	author := ""
	if len(b.Authors) > 0 {
		author = b.Authors[0]
	}
	series, pos := p.Series, p.Position
	if series == "" {
		series = cmp.Or(tags["series"], tags["grouping"])
		if slices.Contains(b.Authors, series) {
			series = "" // a grouping tag that names the author isn't a series
		}
		if series != "" {
			pos = parse.PositionLabel(tags["part"])
		}
	}
	if series != "" {
		b.Series = append(b.Series, catalog.SeriesRef{
			Key: catalog.LocalSeriesKey(author, series), Name: clean(series, maxTitle), Position: pos, Primary: true,
		})
	}
	return m
}

// fromBook describes a book from its files. The description comes from the
// first file's folders and tags. cover is the picture embedded in the first
// file that has one, which is used when the folder has no cover image. d is
// the files' total running time.
func (s *Service) fromBook(ctx context.Context, w catalog.Work) (m *catalog.WorkMetadata, cover *embeddedCover, d time.Duration, err error) {
	rows, err := s.q.BookFiles(ctx, w.ID)
	if err != nil {
		return nil, nil, 0, err
	}
	if len(rows) == 0 {
		return nil, nil, 0, nil // none of the book's files are present
	}
	var tags map[string]string
	if rows[0].Tags.Valid {
		if err := json.Unmarshal([]byte(rows[0].Tags.String), &tags); err != nil {
			return nil, nil, 0, err
		}
	}
	for _, r := range rows {
		d += time.Duration(r.DurationMs) * time.Millisecond
	}
	book := bookOf(rows[0].RelPath, tags)
	if i := slices.IndexFunc(rows, func(r dbq.BookFilesRow) bool { return r.CoverWidth > 0 }); i >= 0 {
		r := rows[i]
		cover = &embeddedCover{
			file:  localFile{folder: r.FolderPath, rel: r.RelPath, mtime: time.UnixMilli(r.Mtime)},
			width: int(r.CoverWidth), height: int(r.CoverHeight),
		}
	}
	return &book, cover, d, nil
}

// embeddedCover is a cover picture embedded in a book's file.
type embeddedCover struct {
	file          localFile
	width, height int
}
