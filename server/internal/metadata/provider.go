package metadata

import (
	"time"

	"github.com/mmcdole/kivo/internal/catalog"
)

// freshness says which cached answers a provider call may use. The zero
// value uses the cache as it is, and an expired answer while the provider
// is down.
type freshness struct {
	MaxAge time.Duration // refetch anything cached longer ago than this; zero relies on the cache's lifetime alone
	Strict bool          // never use an expired answer or one older than MaxAge, even while the provider is down
}

// workRef names a work for a video provider by its external IDs. The provider
// uses the IDs it knows.
//
// A movie or series is named by its own IDs. A season is named by its
// series' IDs and its number. An episode is named by its series' IDs, its
// season and number in the library, and its own IDs, which are the same in
// every ordering.
type workRef struct {
	Kind       catalog.WorkKind
	IDs        []catalog.ExternalID // a movie's or series' own IDs; for a season or episode, its series' IDs
	Season     int                  // a season's number, or the season an episode is numbered in
	Episode    int                  // an episode's number in Season
	EpisodeIDs []catalog.ExternalID // an episode's own IDs
}

// description is what a video provider says about a movie, series, season
// or episode, as the provider gives it. A season sets its title, overview,
// release date and poster. An episode sets those, plus its still, credits
// and community rating. A movie or series can set every field.
type description struct {
	Title, OriginalTitle string
	OriginalLanguage     string // the provider's language code
	ReleaseDate          string // YYYY-MM-DD; a movie's release, a series' first air date, or a season's or episode's air date
	Overview             string
	AltTitles            []string
	Genres               []string
	Companies            []string // a movie's production companies, or a series' networks
	Tags                 []string
	ContentRatings       map[string]string // keyed by ISO 3166-1 country
	Cast                 []providerPerson  // in billing order
	Crew                 []providerPerson  // directors and writers
	Community            *catalog.CommunityRating
	Collection           *providerCollection // set only for a movie
	Trailers             []catalog.Trailer   // a movie's or series', best first
	Recommendations      []string            // a movie's or series': the TMDb IDs of the titles TMDb recommends, best first
	Images               providerImages
}

// providerCollection is the collection a movie is in, as a video provider gives it.
// Ref holds the movie's place in it, ordered by release. Images holds the
// collection's own posters and backdrops.
type providerCollection struct {
	Ref    catalog.CollectionRef
	Images providerImages
}

// providerPerson is someone a work credits. Role is roleActor, roleDirector or
// roleWriter.
type providerPerson struct {
	IDs       []catalog.ExternalID // the provider's IDs for them; none when it has no ID
	Name      string
	Role      string
	Character string // set only for an actor
	Photo     string // the photo's URL; empty for none
}

// providerImages holds a work's artwork by kind, each list in the provider's order.
// Original is the language the work was made in, which is used to rank
// them.
type providerImages struct {
	Original                          string
	Posters, Backdrops, Logos, Stills []providerImage
}

// providerImage is one image a provider offers.
type providerImage struct {
	URL           string
	Preview       string  // a smaller copy's URL, which a preview is made from; empty for none
	Language      string  // ISO 639-1; empty, or "00", when textless
	Score         float64 // the provider's rating of the image; higher is better
	Width, Height int
}

// BookQuery is a book search by title and author. Either may be empty.
type BookQuery struct{ Title, Author string }

// providerBook is what a provider says about a book. An optional field is nil when
// the provider doesn't say, and empty when it says there is none. This tells
// missing data apart from empty data.
type providerBook struct {
	ID          string // the provider's ID, an ASIN
	Title       string
	Subtitle    *string
	Authors     []bookAuthor
	Narrators   []string
	Description *string // plain text
	Publisher   *string
	ReleaseDate *string      // YYYY-MM-DD
	Genres      []string     // broad categories, such as Science Fiction & Fantasy
	Tags        []string     // finer categories, such as Space Opera
	Series      []bookSeries // the primary series first
	Duration    *time.Duration
	Cover       *string // the cover's URL, which never reaches a client
}

// bookAuthor is a book's author as a provider names them, with the
// provider's ID.
type bookAuthor struct{ ID, Name string }

// bookSeries is a book's place in a series, as a provider gives it.
type bookSeries struct {
	ID, Name string
	Position string // as written, such as "1" or "1.5"; empty for none
}

// providerAuthor is an author as a provider describes them.
type providerAuthor struct {
	ID, Name string
	Bio      *string // plain text
	Image    *string // the photo's URL, which never reaches a client
}
