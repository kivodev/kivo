package parse

import (
	"cmp"
	"path"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// discFolder matches a CD or disc folder. Its files belong to the book in
// the folder above it.
var discFolder = regexp.MustCompile(`(?i)^(?:cd|dis[ck])\s*\d{1,3}$`)

// asinPattern matches an ASIN: ten capital letters and digits.
const asinPattern = `[A-Z0-9]{10}`

var (
	asinRe = regexp.MustCompile(`^` + asinPattern + `$`)
	// bracketedASIN matches an ASIN in brackets, alone or between spaces,
	// such as "[B0CTKSG1VB]".
	bracketedASIN = regexp.MustCompile(`(?:^| )\[(` + asinPattern + `)\](?: |$)`)
	// narratorSuffix matches a narrator in braces at the end, such as
	// "Title {Ray Porter}".
	narratorSuffix = regexp.MustCompile(`^(.*) \{(.*)\}$`)
	// positionPart matches one " - " part of a title folder that gives a
	// series position, such as "Book 2", "Vol. 3", "Volume 12. Title",
	// "Part 1", "6. Title", "1.5" or "1-3". A bare number followed by more
	// words needs a label or a dot, so "101 Dalmatians" stays a title.
	positionPart = regexp.MustCompile(`(?i)^(vol\.? |volume |book |part )?(\d{1,3}(?:\.\d{1,2})?(?:-\d{1,3}(?:\.\d{1,2})?)?)(\.?)(?: (.*))?$`)
	// leadingYear matches a leading year, such as "1999 - Title" or
	// "(1999) - Title".
	leadingYear = regexp.MustCompile(`^ *\(?([0-9]{4})\)? * - *(.+)`)
)

// IsASIN reports whether s is an ASIN.
func IsASIN(s string) bool { return asinRe.MatchString(s) }

// BracketedASIN returns an ASIN in brackets inside s, such as "[B0CTKSG1VB]",
// or empty when none is present.
func BracketedASIN(s string) string {
	if m := bracketedASIN.FindStringSubmatch(s); m != nil {
		return m[1]
	}
	return ""
}

// BookFolder returns the folder a book's file belongs to. That is the folder
// the file is in, or the one above it when the file is in a CD or disc
// folder. It returns "" for a file directly in the library folder, which is
// a book of its own.
func BookFolder(rel string) string {
	dir := path.Dir(rel)
	if discFolder.MatchString(path.Base(dir)) {
		dir = path.Dir(dir)
	}
	if dir == "." {
		return ""
	}
	return dir
}

// Disc returns the number of the disc folder a book's file is in, or zero.
func Disc(rel string) int {
	d := path.Base(path.Dir(rel))
	if !discFolder.MatchString(d) {
		return 0
	}
	n, _ := strconv.Atoi(strings.TrimLeft(d, "cdiskCDISK \t"))
	return n
}

// BookPath holds what a book's folder names say about it.
type BookPath struct {
	Title, Series, Position, Narrator, ASIN string
	Authors                                 []string
	Year                                    int
}

// ParseBookPath reads a book's folder, relative to the library folder. The
// last folder is the title. With one folder above it, that folder is the
// author. With two or more above, they are the series and then the
// author.
func ParseBookPath(folder string) BookPath {
	var b BookPath
	if folder == "" {
		return b
	}
	dirs := strings.Split(folder, "/")
	title := dirs[len(dirs)-1]
	dirs = dirs[:len(dirs)-1]
	if len(dirs) > 1 {
		b.Series = dirs[len(dirs)-1]
		dirs = dirs[:len(dirs)-1]
	}
	if len(dirs) > 0 {
		b.Authors = SplitAuthors(dirs[len(dirs)-1])
	}

	if m := bracketedASIN.FindStringSubmatchIndex(title); m != nil {
		b.ASIN = title[m[2]:m[3]]
		title = strings.TrimSpace(title[:m[0]] + " " + title[m[1]:])
	}
	if m := narratorSuffix.FindStringSubmatch(title); m != nil {
		title, b.Narrator = m[1], m[2]
	}
	if b.Series != "" {
		title, b.Position = bookPosition(title)
	}
	if m := leadingYear.FindStringSubmatch(title); m != nil {
		b.Year, _ = strconv.Atoi(m[1])
		title = m[2]
	}
	b.Title = strings.TrimSpace(title)
	return b
}

// BookTitle returns a book's title from its folder, else its album tag,
// else its file name.
func BookTitle(rel string, tags map[string]string) string {
	p := ParseBookPath(BookFolder(rel))
	stem := strings.TrimSuffix(path.Base(rel), path.Ext(rel))
	return cmp.Or(p.Title, strings.TrimSpace(tags["album"]), strings.TrimSpace(stem))
}

// bookPosition takes a series position out of a title folder. The position
// comes from the first " - " part that gives one.
func bookPosition(title string) (rest, pos string) {
	parts := strings.Split(title, " - ")
	for i, p := range parts {
		m := positionPart.FindStringSubmatch(p)
		if m == nil || m[4] != "" && m[1] == "" && m[3] == "" {
			continue
		}
		parts = slices.Delete(parts, i, i+1)
		if m[4] != "" {
			parts = slices.Insert(parts, i, m[4])
		}
		return strings.Join(parts, " - "), PositionLabel(m[2])
	}
	return title, ""
}

// PositionLabel normalizes a single number ("01" becomes "1", "1.50"
// becomes "1.5"). A range is returned unchanged.
func PositionLabel(s string) string {
	if n, err := strconv.ParseFloat(s, 64); err == nil {
		return strconv.FormatFloat(n, 'f', -1, 64)
	}
	return s
}

// SplitAuthors splits a string naming several authors on " & " and ";". It
// doesn't split on commas, since an author folder may be "Last, First".
func SplitAuthors(s string) []string { return splitNames(s, " & ", ";") }

// SplitNarrators splits a string naming several narrators on " & ", ";"
// and commas ("Kevin R. Free, Jane Doe").
func SplitNarrators(s string) []string { return splitNames(s, " & ", ";", ",") }

// splitNames splits s on each separator, keeping each name once.
func splitNames(s string, seps ...string) []string {
	parts := []string{s}
	for _, sep := range seps {
		var next []string
		for _, p := range parts {
			next = append(next, strings.Split(p, sep)...)
		}
		parts = next
	}
	var out []string
	for _, p := range parts {
		if p = strings.TrimSpace(p); p != "" && !slices.Contains(out, p) {
			out = append(out, p)
		}
	}
	return out
}
