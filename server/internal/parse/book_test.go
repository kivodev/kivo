package parse

import (
	"reflect"
	"testing"
)

func TestBookFolder(t *testing.T) {
	for rel, want := range map[string]string{
		"Andy Weir/Project Hail Mary/Project Hail Mary.m4b": "Andy Weir/Project Hail Mary",
		"Michael J. Sullivan/Heir of Novron/CD1/01.mp3":     "Michael J. Sullivan/Heir of Novron",
		"Michael J. Sullivan/Heir of Novron/Disc 2/01.mp3":  "Michael J. Sullivan/Heir of Novron",
		"Michael J. Sullivan/Heir of Novron/Disk3/01.mp3":   "Michael J. Sullivan/Heir of Novron",
		"Stephen King/11.22.63/Bonus/01.mp3":                "Stephen King/11.22.63/Bonus",
		"Sphere.m4b":                                        "",
		"CD1/01.mp3":                                        "",
	} {
		if got := BookFolder(rel); got != want {
			t.Errorf("BookFolder(%q) = %q, want %q", rel, got, want)
		}
	}
	if Disc("Heir of Novron/Disc 2/01.mp3") != 2 || Disc("Heir of Novron/CD10/01.mp3") != 10 || Disc("Heir/01.mp3") != 0 {
		t.Error("disc numbers")
	}
}

func TestParseBookPath(t *testing.T) {
	for _, tc := range []struct {
		folder string
		want   BookPath
	}{
		{"Andy Weir/Project Hail Mary", BookPath{Title: "Project Hail Mary", Authors: []string{"Andy Weir"}}},
		{"James S. A. Corey/The Expanse/Book 1 - Leviathan Wakes",
			BookPath{Title: "Leviathan Wakes", Series: "The Expanse", Position: "1", Authors: []string{"James S. A. Corey"}}},
		{"James S. A. Corey/The Expanse/Book 1.5 - The Churn",
			BookPath{Title: "The Churn", Series: "The Expanse", Position: "1.5", Authors: []string{"James S. A. Corey"}}},
		{"Brandon Sanderson/Mistborn/Vol. 3 - The Hero of Ages",
			BookPath{Title: "The Hero of Ages", Series: "Mistborn", Position: "3", Authors: []string{"Brandon Sanderson"}}},
		{"Jason Anspach & Nick Cole/Galaxy's Edge/Part 1 - Legionnaire & Galactic Outlaws",
			BookPath{Title: "Legionnaire & Galactic Outlaws", Series: "Galaxy's Edge", Position: "1", Authors: []string{"Jason Anspach", "Nick Cole"}}},
		{"Kyle Kirrin/Vainqueur the Dragon/1-3 - The Complete Series",
			BookPath{Title: "The Complete Series", Series: "Vainqueur the Dragon", Position: "1-3", Authors: []string{"Kyle Kirrin"}}},
		{"Terry Pratchett/Discworld/01. The Colour of Magic",
			BookPath{Title: "The Colour of Magic", Series: "Discworld", Position: "1", Authors: []string{"Terry Pratchett"}}},
		{"Joe Abercrombie/First Law World/Best Served Cold",
			BookPath{Title: "Best Served Cold", Series: "First Law World", Authors: []string{"Joe Abercrombie"}}},
		// A bare number before more words is a title, not a position.
		{"Dodie Smith/Dalmatians/101 Dalmatians",
			BookPath{Title: "101 Dalmatians", Series: "Dalmatians", Authors: []string{"Dodie Smith"}}},
		{"Andy Weir/2014 - The Martian {R. C. Bray} [B00B5HZGUG]",
			BookPath{Title: "The Martian", Narrator: "R. C. Bray", ASIN: "B00B5HZGUG", Year: 2014, Authors: []string{"Andy Weir"}}},
		{"Stephen King/The Dark Tower/Book 2 - (1987) - The Drawing of the Three",
			BookPath{Title: "The Drawing of the Three", Series: "The Dark Tower", Position: "2", Year: 1987, Authors: []string{"Stephen King"}}},
		// Only the three folders nearest the files are read.
		{"Audio/Fantasy/Michael J. Sullivan/Riyria Revelations/Heir of Novron",
			BookPath{Title: "Heir of Novron", Series: "Riyria Revelations", Authors: []string{"Michael J. Sullivan"}}},
		// Without a series folder, "Book N - " is part of the title.
		{"Andy Weir/Book 1 - Artemis", BookPath{Title: "Book 1 - Artemis", Authors: []string{"Andy Weir"}}},
		{"Sphere", BookPath{Title: "Sphere"}},
	} {
		if got := ParseBookPath(tc.folder); !reflect.DeepEqual(got, tc.want) {
			t.Errorf("%s:\n got  %+v\n want %+v", tc.folder, got, tc.want)
		}
	}
}
