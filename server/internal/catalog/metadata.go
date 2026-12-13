// A work's metadata and the fields an admin can lock.

package catalog

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"net/url"
	"slices"
	"strings"
	"time"

	"github.com/mmcdole/kivo/internal/catalog/dbq"
	"github.com/mmcdole/kivo/internal/id"
	"github.com/mmcdole/kivo/internal/store"
)

// WorkMetadata is a work's descriptive data. UpdateMetadata replaces each
// field unless an admin locked it. An empty Title is never written.
type WorkMetadata struct {
	Title, SortTitle, OriginalTitle string
	// OriginalLanguage is the language the work was made in, as the
	// provider gives it ("en", "ja"). Seasons and episodes use their
	// series' language.
	OriginalLanguage string
	AltTitles        []string
	Year             int
	Overview         string
	// ReleaseDate is when the work came out, as YYYY, YYYY-MM or
	// YYYY-MM-DD. It is a movie's release date, an episode's air date or a
	// book's publication date. A book's Year is derived from it.
	ReleaseDate string
	// ContentRating is the rating in the server's content rating country,
	// such as "PG-13" or "TV-MA". ContentRatingAge is the minimum age the
	// rating means. Both are empty when the work is unrated. They are
	// written together as one field.
	ContentRating    string
	ContentRatingAge *int
	Community        *CommunityRating // nil when the provider has no votes
	Trailers         []Trailer        // a movie's or series' trailers, in the order shown; nil leaves them alone
	// Recommendations are the TMDb IDs of the titles of the work's own
	// kind that TMDb recommends for a movie or series, best first. nil
	// leaves them alone.
	Recommendations []string
	Genres, Tags    []string
	Companies       []string // studios, networks or a book's publisher
	Credits         []Credit
	Collection      *CollectionRef // nil leaves collections alone
	Book            *BookMetadata  // nil for any kind but a book
}

// Trailer is a movie's or series' trailer on YouTube.
type Trailer struct {
	Key   string // YouTube's ID of the video
	Title string
}

// URL returns the address of the trailer's page on YouTube.
func (t Trailer) URL() string {
	return "https://www.youtube.com/watch?v=" + url.QueryEscape(t.Key)
}

// CommunityRating is a provider's audience rating. Rating is the average
// vote, from 0 to 10, and Votes is how many votes it averages.
type CommunityRating struct {
	Rating float64
	Votes  int
}

// Credit is a person's role in a work. Credits of the same role are ordered
// by their place in the slice. The credited person is the one named by any
// of ExternalIDs. Failing that, it is the oldest person with that name whose
// IDs don't conflict, and failing that, a new person.
type Credit struct {
	Name, Role, Character string
	ExternalIDs           []ExternalID
}

// CollectionRef puts a work in a collection, keyed like "tmdb:1234".
type CollectionRef struct {
	Key, Name string
	Order     int
}

// Fields an admin can edit, which then lock against automatic updates.
const (
	FieldTitle         = "title"
	FieldSortTitle     = "sort_title"
	FieldOriginalTitle = "original_title"
	FieldYear          = "year"
	FieldOverview      = "overview"
	FieldReleaseDate   = "release_date" // a book's year too
	FieldContentRating = "content_rating"
	FieldGenres        = "genres"
	FieldTags          = "tags"
	FieldCompanies     = "companies" // studios, networks, a book's publisher
	FieldCredits       = "credits"

	// FieldCommunityRating, FieldOriginalLanguage and FieldTrailers are
	// written only by providers. No admin edit names them, so they never
	// lock.
	FieldCommunityRating  = "community_rating"
	FieldOriginalLanguage = "original_language"
	FieldTrailers         = "trailers"
)

// UpdateMetadata writes metadata from a provider or from local files. It
// leaves alone the fields an admin edited.
func (c *Catalog) UpdateMetadata(ctx context.Context, tx *store.Tx, work id.ID, m WorkMetadata) error {
	q := dbq.New(tx)
	cur, err := q.GetWork(ctx, work)
	if err != nil {
		return notFound(err)
	}
	locked := lockedFields(cur)
	take := func(f string) bool { return !slices.Contains(locked, f) }
	return c.writeMetadata(ctx, tx, cur, m, take, locked)
}

// EditMetadata applies an admin's edit. It writes the named fields and
// locks them against automatic updates. identify.EditWork calls it, with
// SetOrdering, in one transaction.
func (c *Catalog) EditMetadata(ctx context.Context, tx *store.Tx, work id.ID, m WorkMetadata, fields ...string) error {
	cur, err := dbq.New(tx).GetWork(ctx, work)
	if err != nil {
		return notFound(err)
	}
	return c.edit(ctx, tx, cur, m, fields)
}

// SetASIN writes a book's ASIN as an admin's edit, which locks it.
func (c *Catalog) SetASIN(ctx context.Context, tx *store.Tx, book id.ID, asin string) error {
	return c.EditMetadata(ctx, tx, book, WorkMetadata{Book: &BookMetadata{ASIN: asin}}, FieldASIN)
}

// edit writes the named fields of an admin's edit and locks them.
func (c *Catalog) edit(ctx context.Context, tx *store.Tx, cur dbq.Work, m WorkMetadata, fields []string) error {
	// A manual ASIN selects a different provider record for the book.
	if slices.Contains(fields, FieldASIN) {
		if err := dbq.New(tx).BumpMatchRev(ctx, id.Set(cur.ID)); err != nil {
			return err
		}
	}
	locked, err := lockFields(ctx, dbq.New(tx), cur, fields...)
	if err != nil {
		return err
	}
	take := func(f string) bool { return slices.Contains(fields, f) }
	return c.writeMetadata(ctx, tx, cur, m, take, locked)
}

// writeMetadata applies the selected fields, then updates search and browsing
// from the finished work, including its credits.
func (c *Catalog) writeMetadata(ctx context.Context, tx *store.Tx, cur dbq.Work, m WorkMetadata, take func(string) bool, locked []string) error {
	if m.Book != nil && WorkKind(cur.Kind) != KindBook {
		return fmt.Errorf("%w: a book's fields are for books only", ErrInvalid)
	}
	q := dbq.New(tx)
	if err := q.UpdateWorkMetadata(ctx, m.workRow(cur, take, locked)); err != nil {
		return err
	}
	for _, l := range []struct {
		field string
		names []string
		lookup
	}{
		{FieldGenres, m.Genres, lookup{q.DeleteWorkGenres, q.UpsertGenre, func(ctx context.Context, w id.ID, v int64) error {
			return q.InsertWorkGenre(ctx, dbq.InsertWorkGenreParams{WorkID: w, GenreID: v})
		}}},
		{FieldTags, m.Tags, lookup{q.DeleteWorkTags, q.UpsertTag, func(ctx context.Context, w id.ID, v int64) error {
			return q.InsertWorkTag(ctx, dbq.InsertWorkTagParams{WorkID: w, TagID: v})
		}}},
		{FieldCompanies, m.Companies, lookup{q.DeleteWorkCompanies, q.UpsertCompany, func(ctx context.Context, w id.ID, v int64) error {
			return q.InsertWorkCompany(ctx, dbq.InsertWorkCompanyParams{WorkID: w, CompanyID: v})
		}}},
	} {
		if take(l.field) && l.names != nil {
			if err := l.set(ctx, cur.ID, l.names); err != nil {
				return err
			}
		}
	}
	if take(FieldCredits) && m.Credits != nil {
		if err := setCredits(ctx, q, cur.ID, m.Credits); err != nil {
			return err
		}
	}
	if take(FieldTrailers) && m.Trailers != nil {
		if err := setTrailers(ctx, q, cur.ID, m.Trailers); err != nil {
			return err
		}
	}
	if m.Recommendations != nil {
		if err := setRecommendations(ctx, q, cur.ID, m.Recommendations); err != nil {
			return err
		}
	}
	if m.Collection != nil {
		if err := joinCollection(ctx, tx, cur.ID, *m.Collection); err != nil {
			return err
		}
	}
	if m.Book != nil {
		if err := writeBook(ctx, q, cur.ID, m.Book, take); err != nil {
			return err
		}
	}
	if err := reindexSearch(ctx, tx, cur.ID); err != nil {
		return err
	}
	return c.rebuildWork(ctx, tx, cur.ID)
}

// workRow applies metadata to the work itself, preserving unselected fields.
func (m WorkMetadata) workRow(cur dbq.Work, take func(string) bool, locked []string) dbq.UpdateWorkMetadataParams {
	p := dbq.UpdateWorkMetadataParams{
		ID: cur.ID, Title: cur.Title, SortTitle: cur.SortTitle, OriginalTitle: cur.OriginalTitle, OriginalLanguage: cur.OriginalLanguage,
		AltTitles: cur.AltTitles, Year: cur.Year, Overview: cur.Overview, ReleaseDate: cur.ReleaseDate,
		ContentRating: cur.ContentRating, ContentRatingAge: cur.ContentRatingAge,
		CommunityRating: cur.CommunityRating, CommunityVotes: cur.CommunityVotes,
	}
	if take(FieldTitle) {
		p.Title, p.SortTitle = updatedTitles(cur, m.Title, locked)
	}
	if take(FieldSortTitle) && m.SortTitle != "" {
		p.SortTitle = m.SortTitle
	}
	if take(FieldOriginalTitle) {
		p.OriginalTitle = nullString(m.OriginalTitle)
	}
	if take(FieldOriginalLanguage) {
		p.OriginalLanguage = nullString(m.OriginalLanguage)
	}
	if take(FieldTitle) && m.AltTitles != nil {
		b, _ := json.Marshal(m.AltTitles)
		p.AltTitles = nullString(string(b))
	}
	if take(FieldOverview) {
		p.Overview = nullString(m.Overview)
	}
	if take(FieldReleaseDate) {
		p.ReleaseDate = nullString(strings.TrimSpace(m.ReleaseDate))
	}
	// A book's year follows its release date unless explicitly edited.
	if WorkKind(cur.Kind) == KindBook && !slices.Contains(locked, FieldYear) {
		if take(FieldReleaseDate) {
			p.Year = nullInt(releaseYear(p.ReleaseDate.String))
		}
	} else if take(FieldYear) {
		p.Year = nullInt(m.Year)
	}
	if take(FieldContentRating) {
		p.ContentRating, p.ContentRatingAge = nullString(m.ContentRating), nullIntPtr(m.ContentRatingAge)
	}
	if take(FieldCommunityRating) {
		p.CommunityRating, p.CommunityVotes = sql.NullFloat64{}, sql.NullInt64{}
		if c := m.Community; c != nil && c.Votes > 0 {
			p.CommunityRating = sql.NullFloat64{Float64: c.Rating, Valid: true}
			p.CommunityVotes = nullInt(c.Votes)
		}
	}
	return p
}

// A new title supplies the sort title unless an admin chose one separately.
func updatedTitles(cur dbq.Work, title string, locked []string) (string, string) {
	if title == "" {
		return cur.Title, cur.SortTitle
	}
	if slices.Contains(locked, FieldSortTitle) {
		return title, cur.SortTitle
	}
	return title, SortTitle(title)
}

// lookup links a work to names that are kept in a table of their own, such
// as its genres, tags or companies.
type lookup struct {
	clear  func(ctx context.Context, work id.ID) error
	upsert func(ctx context.Context, name string) (int64, error)
	link   func(ctx context.Context, work id.ID, name int64) error
}

// set replaces a work's names, skipping blank ones.
func (l lookup) set(ctx context.Context, work id.ID, names []string) error {
	if err := l.clear(ctx, work); err != nil {
		return err
	}
	for _, n := range names {
		if n = strings.TrimSpace(n); n == "" {
			continue
		}
		v, err := l.upsert(ctx, n)
		if err != nil {
			return err
		}
		if err := l.link(ctx, work, v); err != nil {
			return err
		}
	}
	return nil
}

func setCredits(ctx context.Context, q *dbq.Queries, work id.ID, credits []Credit) error {
	if err := q.DeleteCredits(ctx, work); err != nil {
		return err
	}
	order := map[string]int{}
	for _, cr := range credits {
		if cr.Name == "" || cr.Role == "" {
			continue
		}
		person, err := resolvePerson(ctx, q, cr.Name, cr.ExternalIDs)
		if err != nil {
			return err
		}
		order[cr.Role]++
		err = q.InsertCredit(ctx, dbq.InsertCreditParams{
			WorkID: work, PersonID: person, Role: cr.Role, Ord: int64(order[cr.Role]), Character: nullString(cr.Character),
		})
		if err != nil {
			return err
		}
	}
	return nil
}

// setTrailers replaces a work's trailers. A video listed before keeps its
// row, and with it the thumbnail that row owns.
func setTrailers(ctx context.Context, q *dbq.Queries, work id.ID, trailers []Trailer) error {
	old, err := q.TrailerKeys(ctx, work)
	if err != nil {
		return err
	}
	for _, o := range old {
		if slices.ContainsFunc(trailers, func(t Trailer) bool { return t.Key == o }) {
			continue
		}
		if err := q.DeleteTrailer(ctx, dbq.DeleteTrailerParams{WorkID: work, Key: o}); err != nil {
			return err
		}
	}
	for i, t := range trailers {
		err := q.PutTrailer(ctx, dbq.PutTrailerParams{ID: id.New(), WorkID: work, Ord: int64(i), Key: t.Key, Title: t.Title})
		if err != nil {
			return err
		}
	}
	return nil
}

// setRecommendations replaces a work's recommendations.
func setRecommendations(ctx context.Context, q *dbq.Queries, work id.ID, ids []string) error {
	if err := q.DeleteRecommendations(ctx, work); err != nil {
		return err
	}
	for i, x := range ids {
		if err := q.InsertRecommendation(ctx, dbq.InsertRecommendationParams{WorkID: work, Ord: int64(i), ExtID: x}); err != nil {
			return err
		}
	}
	return nil
}

// joinCollection puts a work in a collection. The work leaves any other
// collection from the same source. The collection's row in the search index
// is rewritten from its name.
func joinCollection(ctx context.Context, tx *store.Tx, work id.ID, ref CollectionRef) error {
	source, _, ok := strings.Cut(ref.Key, ":")
	if !ok || ref.Name == "" {
		return fmt.Errorf("%w: collection key %q", ErrInvalid, ref.Key)
	}
	q := dbq.New(tx)
	if err := q.LeaveCollections(ctx, dbq.LeaveCollectionsParams{WorkID: work, Prefix: sql.NullString{String: source + ":", Valid: true}}); err != nil {
		return err
	}
	coll, err := q.UpsertCollection(ctx, dbq.UpsertCollectionParams{
		ID: id.New(), Key: ref.Key, Name: ref.Name, SortName: SortTitle(ref.Name), CreatedAt: time.Now().UnixMilli(),
	})
	if err != nil {
		return err
	}
	if err := reindexCollection(ctx, tx, coll, ref.Name); err != nil {
		return err
	}
	return q.JoinCollection(ctx, dbq.JoinCollectionParams{CollectionID: coll, WorkID: work, Ord: int64(ref.Order)})
}

// lockField locks one field of a work, as an admin's edit of it does.
func lockField(ctx context.Context, q *dbq.Queries, work id.ID, field string) error {
	cur, err := q.GetWork(ctx, work)
	if err != nil {
		return notFound(err)
	}
	_, err = lockFields(ctx, q, cur, field)
	return err
}

// lockFields adds only new locks. Refreshes never write locked_fields.
func lockFields(ctx context.Context, q *dbq.Queries, cur dbq.Work, fields ...string) ([]string, error) {
	locked := lockedFields(cur)
	before := len(locked)
	for _, field := range fields {
		if !slices.Contains(locked, field) {
			locked = append(locked, field)
		}
	}
	if len(locked) == before {
		return locked, nil
	}
	slices.Sort(locked)
	data, _ := json.Marshal(locked)
	return locked, q.SetLockedFields(ctx, dbq.SetLockedFieldsParams{ID: cur.ID, LockedFields: nullString(string(data))})
}

func lockedFields(w dbq.Work) []string {
	var out []string
	if w.LockedFields.Valid {
		_ = json.Unmarshal([]byte(w.LockedFields.String), &out)
	}
	return out
}
