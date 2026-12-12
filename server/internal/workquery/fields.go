package workquery

import (
	"slices"

	"github.com/mmcdole/kivo/internal/catalog"
)

// FieldType is what a field's values are, which decides its operators.
type FieldType string

// The field types.
const (
	FieldChoice FieldType = "choice"
	FieldSet    FieldType = "set"
	FieldPerson FieldType = "person"
	FieldNumber FieldType = "number"
	FieldDate   FieldType = "date"
	FieldText   FieldType = "text"
)

// FieldOp is an operator a field takes, with how many values: Arity is
// exact, or -1 for one or more.
type FieldOp struct {
	Op    string
	Arity int
}

// fieldOps are each field type's operators.
var fieldOps = map[FieldType][]FieldOp{
	FieldChoice: {{"anyOf", -1}, {"noneOf", -1}},
	FieldSet:    {{"anyOf", -1}, {"allOf", -1}, {"noneOf", -1}, {"isSet", 0}, {"isNotSet", 0}},
	FieldPerson: {{"anyOf", -1}, {"allOf", -1}, {"noneOf", -1}, {"isSet", 0}, {"isNotSet", 0}},
	FieldNumber: {{"eq", 1}, {"gte", 1}, {"lte", 1}, {"between", 2}, {"isSet", 0}, {"isNotSet", 0}},
	FieldDate:   {{"gte", 1}, {"lte", 1}, {"between", 2}, {"within", 1}, {"notWithin", 1}, {"isSet", 0}, {"isNotSet", 0}},
	FieldText:   {{"contains", 1}, {"notContains", 1}, {"startsWith", 1}},
}

// Field is a field rules can use, as the catalog lists it.
type Field struct {
	IDs              bool         // Values identify records by ID.
	Inline           []FieldValue // Fixed choices, independent of the library.
	Key              string
	Name             string
	Type             FieldType
	Ops              []FieldOp
	Kinds            []catalog.WorkKind
	Sortable         bool
	DefaultDirection string // "asc" or "desc", for a sortable field
	Unit             string
	ValueSource      string // "inline" or "search", for a field with values to choose from
}

// FieldValue is a value a field can take, with what to call it.
type FieldValue struct {
	Value string
	Name  string
}

var (
	allKinds    = []catalog.WorkKind{catalog.KindMovie, catalog.KindSeries, catalog.KindSeason, catalog.KindEpisode, catalog.KindVideo, catalog.KindBook}
	videoKinds  = []catalog.WorkKind{catalog.KindMovie, catalog.KindSeries, catalog.KindSeason, catalog.KindEpisode, catalog.KindVideo}
	versioned   = []catalog.WorkKind{catalog.KindMovie, catalog.KindEpisode, catalog.KindVideo}
	booksOnly   = []catalog.WorkKind{catalog.KindBook}
	rangeValues = []FieldValue{{string(HDR), "HDR"}, {string(DolbyVision), "Dolby Vision"}}
	resolutions = []FieldValue{{string(Resolution4K), "4K"}, {string(Resolution1080p), "1080p"}, {string(Resolution720p), "720p"}, {string(ResolutionSD), "SD"}}
)

// Kinds returns the kinds a work query can select.
func Kinds() []catalog.WorkKind { return slices.Clone(allKinds) }

// fields are in the order clients offer them, common fields first.
var fields = []Field{
	{Key: "genre", Name: "Genre", Type: FieldSet, Kinds: allKinds, ValueSource: "inline"},
	{Key: "year", Name: "Year", Type: FieldNumber, Kinds: allKinds, Sortable: true, DefaultDirection: "desc"},
	{Key: "playState", Name: "Play state", Type: FieldChoice, Kinds: allKinds, ValueSource: "inline", Inline: []FieldValue{{"unplayed", "Unplayed"}, {"inProgress", "In progress"}, {"played", "Played"}}},
	{Key: "rating", Name: "Rating", Type: FieldNumber, Kinds: allKinds, Sortable: true, DefaultDirection: "desc"},
	{Key: "releaseDate", Name: "Release date", Type: FieldDate, Kinds: allKinds, Sortable: true, DefaultDirection: "desc"},
	{Key: "addedAt", Name: "Date added", Type: FieldDate, Kinds: allKinds, Sortable: true, DefaultDirection: "desc"},
	{Key: "actor", Name: "Actor", Type: FieldPerson, Kinds: videoKinds, ValueSource: "search", IDs: true},
	{Key: "director", Name: "Director", Type: FieldPerson, Kinds: videoKinds, ValueSource: "search", IDs: true},
	{Key: "library", Name: "Library", Type: FieldChoice, Kinds: allKinds, ValueSource: "inline", IDs: true},
	{Key: "contentRating", Name: "Content rating", Type: FieldChoice, Kinds: allKinds, ValueSource: "inline"},
	{Key: "tag", Name: "Tag", Type: FieldSet, Kinds: allKinds, ValueSource: "search"},
	{Key: "company", Name: "Company", Type: FieldSet, Kinds: allKinds, ValueSource: "search"},
	{Key: "resolution", Name: "Resolution", Type: FieldSet, Kinds: versioned, ValueSource: "inline", Inline: resolutions},
	{Key: "dynamicRange", Name: "Dynamic range", Type: FieldSet, Kinds: versioned, ValueSource: "inline", Inline: rangeValues},
	{Key: "collection", Name: "Collection", Type: FieldSet, Kinds: []catalog.WorkKind{catalog.KindMovie, catalog.KindSeries, catalog.KindVideo}, ValueSource: "search", IDs: true},
	{Key: "bookSeries", Name: "Book series", Type: FieldSet, Kinds: booksOnly, ValueSource: "search", IDs: true},
	{Key: "inList", Name: "In list", Type: FieldSet, Kinds: allKinds, ValueSource: "inline", IDs: true},
	{Key: "rootWork", Name: "Show or movie", Type: FieldSet, Kinds: allKinds, ValueSource: "search", IDs: true},
	{Key: "author", Name: "Author", Type: FieldPerson, Kinds: booksOnly, Sortable: true, DefaultDirection: "asc", ValueSource: "search", IDs: true},
	{Key: "narrator", Name: "Narrator", Type: FieldPerson, Kinds: booksOnly, ValueSource: "search", IDs: true},
	{Key: "runtimeMs", Name: "Runtime", Type: FieldNumber, Kinds: append(slices.Clone(versioned), catalog.KindBook), Sortable: true, DefaultDirection: "asc", Unit: "ms"},
	{Key: "lastEpisodeAddedAt", Name: "Latest addition", Type: FieldDate, Kinds: allKinds, Sortable: true, DefaultDirection: "desc"},
	{Key: "lastPlayedAt", Name: "Last played", Type: FieldDate, Kinds: allKinds, Sortable: true, DefaultDirection: "desc"},
	{Key: "title", Name: "Title", Type: FieldText, Kinds: allKinds, Sortable: true, DefaultDirection: "asc"},
}

var fieldsByKey = func() map[string]Field {
	out := make(map[string]Field, len(fields))
	for i, f := range fields {
		f.Ops = fieldOps[f.Type]
		fields[i] = f
		out[f.Key] = f
	}
	return out
}()

// Fields returns the field catalog in display order.
func Fields() []Field { return slices.Clone(fields) }
