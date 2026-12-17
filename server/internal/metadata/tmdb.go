package metadata

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/mmcdole/kivo/internal/catalog"
)

// BuiltinTMDbKey is Kivo's own TMDb API key, registered with TMDb for the
// project. It is built in so every server can match media with no setup. A
// server admin can set their own key with tmdb_key in server.toml or
// KIVO_TMDB_KEY.
const BuiltinTMDbKey = "5afcef223358863e223207a6f2ba14d6"

const (
	tmdbAPI    = "https://api.themoviedb.org/3"
	tmdbImages = "https://image.tmdb.org/t/p/original"
	// tmdbProfiles is the size people's photos are fetched at. It is TMDb's
	// smallest size that is at least as wide as a photo's widest encoding
	// (370).
	tmdbProfiles = "https://image.tmdb.org/t/p/h632"
)

// tmdb is the TMDb video provider. It reads movies, series, seasons, episode
// groups, collections, images and external IDs. Each is a single GET through
// the fetch pipeline, with the key as a bearer header, and the answer is
// mapped into this package's types.
type tmdb struct {
	f      *fetcher
	apiKey string
	fresh  freshness // of each request; set per call by with
}

// with returns a copy of t whose requests use cached answers only as fr
// allows.
func (t *tmdb) with(fr freshness) *tmdb {
	c := *t
	c.fresh = fr
	return &c
}

// newTMDb returns a provider that uses key. An empty key leaves TMDb off, so
// tests never reach it unless a key is passed explicitly.
func newTMDb(f *fetcher, key string) *tmdb {
	return &tmdb{f: f, apiKey: key}
}

// owns reports whether u is on TMDb's image server.
func (t *tmdb) owns(u string) bool { return strings.HasPrefix(u, "https://image.tmdb.org/") }

// Biography looks up a person only when their page is opened. A slow or
// unavailable provider should never prevent browsing their library credits.
func (s *Service) Biography(ctx context.Context, tmdbID string) string {
	id, err := strconv.ParseUint(tmdbID, 10, 64)
	if err != nil || id == 0 {
		return ""
	}
	ctx, cancel := context.WithTimeout(ctx, 1500*time.Millisecond)
	defer cancel()
	lang := s.language("")
	bio, err := s.video.biography(ctx, tmdbID, lang)
	if err == nil && bio == "" && lang != "en" {
		bio, _ = s.video.biography(ctx, tmdbID, "en")
	}
	return bio
}

func (t *tmdb) biography(ctx context.Context, id, lang string) (string, error) {
	var person struct {
		Biography string `json:"biography"`
	}
	if err := t.get(ctx, "/person/"+id, url.Values{"language": {lang}}, fixed(ttlPerson), &person); err != nil {
		return "", err
	}
	return clean(person.Biography, maxOverview), nil
}

// lookupID picks, from a movie's or series' IDs, the one to look it up by.
// It prefers TMDb's own ID, then one TMDb can find it by.
func lookupID(kind catalog.WorkKind, ids []catalog.ExternalID) (catalog.ExternalID, bool) {
	var other *catalog.ExternalID
	for _, x := range ids {
		if x.Kind != string(kind) {
			continue
		}
		switch x.Provider {
		case provTMDb:
			return x, true
		case provIMDb, provTVDB:
			if other == nil {
				other = &x
			}
		}
	}
	if other == nil {
		return catalog.ExternalID{}, false
	}
	return *other, true
}

// lookup returns the kind and TMDb ID of the movie or series r names. For a
// season or episode, it returns those of the series.
func (t *tmdb) lookup(ctx context.Context, r workRef) (catalog.WorkKind, string, error) {
	kind := r.Kind
	if kind == catalog.KindSeason || kind == catalog.KindEpisode {
		kind = catalog.KindSeries
	}
	x, ok := lookupID(kind, r.IDs)
	if !ok {
		return "", "", fmt.Errorf("%w: no %s ID to look up", ErrNotFound, kind)
	}
	tmdbID, err := t.tmdbID(ctx, x)
	return kind, tmdbID, err
}

func (t *tmdb) describe(ctx context.Context, r workRef, lang string, fr freshness) (*description, error) {
	t = t.with(fr)
	kind, tmdbID, err := t.lookup(ctx, r)
	if err != nil {
		return nil, err
	}
	if kind == catalog.KindMovie {
		return t.describeMovie(ctx, tmdbID, lang)
	}
	sr, err := t.series(ctx, tmdbID, lang)
	if err != nil {
		return nil, err
	}
	switch r.Kind {
	case catalog.KindSeries:
		return t.describeSeries(ctx, sr, lang)
	case catalog.KindSeason:
		sn, err := t.season(ctx, sr, r.Season, lang)
		if err != nil {
			return nil, err
		}
		d := &description{Title: sn.Name, Overview: sn.Overview, ReleaseDate: sn.AirDate}
		if sn.PosterPath != "" {
			d.Images.Posters = []providerImage{{URL: tmdbImages + sn.PosterPath}}
		}
		return d, nil
	}
	_, e, err := t.episodeOf(ctx, sr, r, lang)
	if err != nil {
		return nil, err
	}
	d := &description{
		Title: e.Name, Overview: e.Overview, ReleaseDate: e.AirDate,
		Cast: castOf(e.GuestStars), Crew: crewOf(e.Crew), Community: e.community(),
	}
	if e.StillPath != "" {
		d.Images.Stills = []providerImage{{URL: tmdbImages + e.StillPath}}
	}
	return d, nil
}

func (t *tmdb) describeMovie(ctx context.Context, tmdbID, lang string) (*description, error) {
	m, err := t.movie(ctx, tmdbID, lang)
	if err != nil {
		return nil, err
	}
	imgs, err := t.movieImages(ctx, m, lang)
	if err != nil {
		return nil, err
	}
	tr := translated(m.Translations, m.OriginalLanguage)
	d := &description{
		Title:         cmp.Or(m.Title, tr.Data.Title, m.OriginalTitle),
		OriginalTitle: m.OriginalTitle, OriginalLanguage: m.OriginalLanguage,
		ReleaseDate: m.ReleaseDate, Overview: cmp.Or(m.Overview, tr.Data.Overview),
		Genres: tmdbNames(m.Genres), Companies: tmdbNames(m.ProductionCompanies), Tags: tmdbNames(m.Keywords.Keywords),
		ContentRatings: map[string]string{},
		Cast:           castOf(m.Credits.Cast), Crew: crewOf(m.Credits.Crew),
		Community: m.community(), Images: imagesOf(imgs, m.OriginalLanguage),
		Trailers: trailersOf(m.Videos.Results, lang), Recommendations: m.Recommendations.ids(),
	}
	for _, a := range m.AlternativeTitles.Titles {
		d.AltTitles = append(d.AltTitles, a.Title)
	}
	for _, r := range m.ReleaseDates.Results {
		for _, rd := range r.ReleaseDates {
			if rd.ContentRating != "" && d.ContentRatings[r.Country] == "" {
				d.ContentRatings[r.Country] = rd.ContentRating // from the first release that has one
			}
		}
	}
	if c := m.BelongsToCollection; c != nil && c.Name != "" {
		d.Collection = &providerCollection{Ref: catalog.CollectionRef{Key: provTMDb + ":" + strconv.Itoa(c.ID), Name: c.Name}}
		coll, err := t.collection(ctx, c.ID, lang)
		switch {
		case err == nil:
			d.Collection.Ref.Order = collectionOrder(coll, m.ID)
			if coll.PosterPath != "" {
				d.Collection.Images.Posters = []providerImage{{URL: tmdbImages + coll.PosterPath}}
			}
			if coll.BackdropPath != "" {
				d.Collection.Images.Backdrops = []providerImage{{URL: tmdbImages + coll.BackdropPath}}
			}
		case !errors.Is(err, ErrNotFound):
			return nil, err
		}
	}
	return d, nil
}

func (t *tmdb) describeSeries(ctx context.Context, sr *tmdbSeries, lang string) (*description, error) {
	imgs, err := t.seriesImages(ctx, sr, lang)
	if err != nil {
		return nil, err
	}
	tr := translated(sr.Translations, sr.OriginalLanguage)
	d := &description{
		Title:         cmp.Or(sr.Name, tr.Data.Name, sr.OriginalName),
		OriginalTitle: sr.OriginalName, OriginalLanguage: sr.OriginalLanguage,
		ReleaseDate: sr.FirstAirDate, Overview: cmp.Or(sr.Overview, tr.Data.Overview),
		Genres: tmdbNames(sr.Genres), Companies: tmdbNames(sr.Networks), Tags: tmdbNames(sr.Keywords.Results),
		ContentRatings: map[string]string{},
		Cast:           castOf(sr.Credits.Cast), Crew: crewOf(sr.Credits.Crew),
		Community: sr.community(), Images: imagesOf(imgs, sr.OriginalLanguage),
		Trailers: trailersOf(sr.Videos.Results, lang), Recommendations: sr.Recommendations.ids(),
	}
	for _, a := range sr.AlternativeTitles.Results {
		d.AltTitles = append(d.AltTitles, a.Title)
	}
	for _, r := range sr.ContentRatings.Results {
		if r.Rating != "" && d.ContentRatings[r.Country] == "" {
			d.ContentRatings[r.Country] = r.Rating
		}
	}
	return d, nil
}

func (t *tmdb) images(ctx context.Context, r workRef, lang string) (providerImages, error) {
	kind, tmdbID, err := t.lookup(ctx, r)
	if err != nil {
		return providerImages{}, err
	}
	if kind == catalog.KindMovie {
		m, err := t.movie(ctx, tmdbID, lang)
		if err != nil {
			return providerImages{}, err
		}
		set, err := t.movieImages(ctx, m, lang)
		return imagesOf(set, m.OriginalLanguage), err
	}
	sr, err := t.series(ctx, tmdbID, lang)
	if err != nil {
		return providerImages{}, err
	}
	var set tmdbImageSet
	switch r.Kind {
	case catalog.KindSeries:
		set, err = t.seriesImages(ctx, sr, lang)
	case catalog.KindSeason:
		set, err = t.childImages(ctx, sr, fmt.Sprintf("/tv/%d/season/%d/images", sr.ID, r.Season), lang)
	default:
		sn, e, ferr := t.episodeOf(ctx, sr, r, lang)
		if ferr != nil {
			return providerImages{}, ferr
		}
		set, err = t.childImages(ctx, sr, fmt.Sprintf("/tv/%d/season/%d/episode/%d/images", sr.ID, sn.SeasonNumber, e.EpisodeNumber), lang)
	}
	return imagesOf(set, sr.OriginalLanguage), err
}

// get fetches path through the pipeline and decodes it into v. Query
// parameters are encoded sorted, so the cache key is stable.
func (t *tmdb) get(ctx context.Context, path string, params url.Values, ttl func([]byte) time.Duration, v any) error {
	apiKey := t.apiKey
	if apiKey == "" {
		return fmt.Errorf("%w: no TMDb API key", ErrUnavailable)
	}
	key := path
	if len(params) > 0 {
		key += "?" + params.Encode()
	}
	// A v4 read access token goes in a header. An older v3 API key can only
	// go in the query string. So it is kept out of the cache key, and it is
	// scrubbed from any error, which would otherwise carry the URL into
	// logs.
	u, header := tmdbAPI+key, http.Header{"Accept": {"application/json"}}
	if v3Key(apiKey) {
		sep := "?"
		if len(params) > 0 {
			sep = "&"
		}
		u += sep + "api_key=" + url.QueryEscape(apiKey)
	} else {
		header.Set("Authorization", "Bearer "+apiKey)
	}
	body, err := t.f.fetch(ctx, request{provider: provTMDb, url: u, key: key, ttl: ttl, fresh: t.fresh, header: header})
	if err != nil {
		return scrub(err, apiKey)
	}
	if err := json.Unmarshal(body, v); err != nil {
		return fmt.Errorf("decode tmdb %s: %w", path, err)
	}
	return nil
}

func (t *tmdb) search(ctx context.Context, kind catalog.WorkKind, q Query, lang string) ([]Match, error) {
	p := url.Values{"query": {q.Title}, "language": {lang}, "include_adult": {"false"}}
	path := "/search/movie"
	if kind == catalog.KindSeries {
		path = "/search/tv"
		if q.Year > 0 {
			p.Set("first_air_date_year", strconv.Itoa(q.Year))
		}
	} else if q.Year > 0 {
		p.Set("year", strconv.Itoa(q.Year))
	}
	var res struct {
		Results []struct {
			ID            int      `json:"id"`
			Title         string   `json:"title"`
			Name          string   `json:"name"`
			OriginalTitle string   `json:"original_title"`
			OriginalName  string   `json:"original_name"`
			ReleaseDate   string   `json:"release_date"`
			FirstAirDate  string   `json:"first_air_date"`
			OriginCountry []string `json:"origin_country"`
		} `json:"results"`
	}
	if err := t.get(ctx, path, p, fixed(ttlSearch), &res); err != nil {
		return nil, err
	}
	out := make([]Match, 0, len(res.Results))
	for _, r := range res.Results {
		out = append(out, Match{
			ID:            catalog.ExternalID{Provider: provTMDb, Kind: string(kind), ID: strconv.Itoa(r.ID)},
			Title:         clean(cmp.Or(r.Title, r.Name), maxTitle),
			OriginalTitle: clean(cmp.Or(r.OriginalTitle, r.OriginalName), maxTitle),
			Year:          year(cmp.Or(r.ReleaseDate, r.FirstAirDate)),
			Countries:     r.OriginCountry,
		})
	}
	return out, nil
}

// resolve turns any supported ID into a match that carries the TMDb ID.
func (t *tmdb) resolve(ctx context.Context, x catalog.ExternalID, lang string) (Match, error) {
	tmdbID, err := t.tmdbID(ctx, x)
	if err != nil {
		return Match{}, err
	}
	switch catalog.WorkKind(x.Kind) {
	case catalog.KindMovie:
		m, err := t.movie(ctx, tmdbID, lang)
		if err != nil {
			return Match{}, err
		}
		c := Match{
			ID:    catalog.ExternalID{Provider: provTMDb, Kind: string(catalog.KindMovie), ID: tmdbID},
			Title: clean(m.Title, maxTitle), OriginalTitle: clean(m.OriginalTitle, maxTitle), Year: year(m.ReleaseDate),
		}
		for _, a := range m.AlternativeTitles.Titles {
			c.AltTitles = appendNew(c.AltTitles, clean(a.Title, maxTitle))
		}
		for _, r := range m.ReleaseDates.Results {
			for _, d := range r.ReleaseDates {
				if y := year(d.ReleaseDate); y != 0 && y != c.Year && !slices.Contains(c.OtherYears, y) {
					c.OtherYears = append(c.OtherYears, y)
				}
			}
		}
		slices.Sort(c.OtherYears)
		return c, nil
	case catalog.KindSeries:
		s, err := t.series(ctx, tmdbID, lang)
		if err != nil {
			return Match{}, err
		}
		c := Match{
			ID:    catalog.ExternalID{Provider: provTMDb, Kind: string(catalog.KindSeries), ID: tmdbID},
			Title: clean(s.Name, maxTitle), OriginalTitle: clean(s.OriginalName, maxTitle), Year: year(s.FirstAirDate),
		}
		for _, a := range s.AlternativeTitles.Results {
			c.AltTitles = appendNew(c.AltTitles, clean(a.Title, maxTitle))
		}
		return c, nil
	}
	return Match{}, fmt.Errorf("%w: %s %s %s", ErrNotFound, x.Provider, x.Kind, x.ID)
}

// tmdbID returns TMDb's ID for x, looking IMDb and TVDB IDs up through
// TMDb's find endpoint.
func (t *tmdb) tmdbID(ctx context.Context, x catalog.ExternalID) (string, error) {
	var source string
	switch x.Provider {
	case provTMDb:
		if _, err := strconv.Atoi(x.ID); err != nil {
			return "", fmt.Errorf("%w: TMDb ID %q", ErrNotFound, x.ID) // an ID from a filename must never shape the URL
		}
		return x.ID, nil
	case provIMDb:
		source = "imdb_id"
	case provTVDB:
		source = "tvdb_id"
	default:
		return "", fmt.Errorf("%w: %s ID", ErrNotFound, x.Provider)
	}
	var res struct {
		Movies []tmdbName `json:"movie_results"`
		Series []tmdbName `json:"tv_results"`
	}
	err := t.get(ctx, "/find/"+url.PathEscape(x.ID), url.Values{"external_source": {source}}, fixed(ttlSearch), &res)
	if err != nil {
		return "", err
	}
	found := res.Movies
	if x.Kind == string(catalog.KindSeries) {
		found = res.Series
	}
	if len(found) == 0 {
		return "", fmt.Errorf("%w: %s %s %s on TMDb", ErrNotFound, x.Provider, x.Kind, x.ID)
	}
	return strconv.Itoa(found[0].ID), nil
}

func detailParams(lang string, appends ...string) url.Values {
	return url.Values{
		"language":               {lang},
		"append_to_response":     {strings.Join(appends, ",")},
		"include_image_language": {imageLangs(lang)},
	}
}

// imageLangs returns the image languages a request includes: the metadata
// language, English, and textless.
func imageLangs(lang string) string {
	base, _, _ := strings.Cut(lang, "-")
	return strings.Join(slices.Compact([]string{base, "en", "null"}), ",")
}

// videoLangs returns the video languages a movie's request includes: the
// metadata language and English.
func videoLangs(lang string) string {
	base, _, _ := strings.Cut(lang, "-")
	return strings.Join(slices.Compact([]string{base, "en"}), ",")
}

// allLanguages reports whether a work's images are fetched in every
// language. That is so for a work made in a language other than the
// metadata language and English, because images in its own language may be
// the only ones it has.
func allLanguages(lang, original string) bool {
	base, _, _ := strings.Cut(lang, "-")
	return original != "" && original != base && original != "en"
}

func (t *tmdb) movie(ctx context.Context, tmdbID, lang string) (*tmdbMovie, error) {
	ttl := func(b []byte) time.Duration {
		var m struct {
			ReleaseDate string `json:"release_date"`
		}
		_ = json.Unmarshal(b, &m)
		return movieTTL(m.ReleaseDate, time.Now())
	}
	var m tmdbMovie
	p := detailParams(lang, "alternative_titles", "credits", "external_ids", "images", "keywords", "recommendations", "release_dates", "translations", "videos")
	p.Set("include_video_language", videoLangs(lang)) // without it TMDb lists only videos in the request's language
	if err := t.get(ctx, "/movie/"+tmdbID, p, ttl, &m); err != nil {
		return nil, err
	}
	return &m, nil
}

// tmdbImagesFor returns a movie's or series' images. Usually these are the
// images in its details. For a work made in another language (see
// allLanguages), it fetches every image TMDb has, cached with ttl.
func (t *tmdb) tmdbImagesFor(ctx context.Context, path, lang, origLang string, embedded tmdbImageSet, ttl time.Duration) (tmdbImageSet, error) {
	if !allLanguages(lang, origLang) {
		return embedded, nil
	}
	var out tmdbImageSet
	err := t.get(ctx, path, nil, fixed(ttl), &out)
	return out, err
}

func (t *tmdb) movieImages(ctx context.Context, m *tmdbMovie, lang string) (tmdbImageSet, error) {
	return t.tmdbImagesFor(ctx, "/movie/"+strconv.Itoa(m.ID)+"/images", lang, m.OriginalLanguage, m.Images, movieTTL(m.ReleaseDate, time.Now()))
}

func (t *tmdb) series(ctx context.Context, tmdbID, lang string) (*tmdbSeries, error) {
	ttl := func(b []byte) time.Duration {
		var s tmdbSeries
		_ = json.Unmarshal(b, &s)
		return seriesTTL(s.ended())
	}
	var s tmdbSeries
	p := detailParams(lang, "alternative_titles", "content_ratings", "credits", "external_ids", "images", "keywords", "recommendations", "translations", "videos")
	p.Set("include_video_language", videoLangs(lang))
	if err := t.get(ctx, "/tv/"+tmdbID, p, ttl, &s); err != nil {
		return nil, err
	}
	return &s, nil
}

func (t *tmdb) seriesImages(ctx context.Context, s *tmdbSeries, lang string) (tmdbImageSet, error) {
	return t.tmdbImagesFor(ctx, fmt.Sprintf("/tv/%d/images", s.ID), lang, s.OriginalLanguage, s.Images, seriesTTL(s.ended()))
}

func (t *tmdb) season(ctx context.Context, s *tmdbSeries, n int, lang string) (*tmdbSeason, error) {
	var out tmdbSeason
	path := fmt.Sprintf("/tv/%d/season/%d", s.ID, n)
	if err := t.get(ctx, path, url.Values{"language": {lang}}, fixed(seriesTTL(s.ended())), &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// childImages lists a season's posters or an episode's stills from path. It
// asks for the same languages the series' own images are fetched in.
func (t *tmdb) childImages(ctx context.Context, s *tmdbSeries, path, lang string) (tmdbImageSet, error) {
	var out tmdbImageSet
	var p url.Values
	if !allLanguages(lang, s.OriginalLanguage) {
		p = url.Values{"include_image_language": {imageLangs(lang)}}
	}
	err := t.get(ctx, path, p, fixed(seriesTTL(s.ended())), &out)
	return out, err
}

func (t *tmdb) collection(ctx context.Context, collID int, lang string) (*tmdbCollection, error) {
	var out tmdbCollection
	if err := t.get(ctx, "/collection/"+strconv.Itoa(collID), url.Values{"language": {lang}}, fixed(ttlOlder), &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// v3Key reports whether k is a TMDb v3 API key (32 hex digits) rather than
// a v4 read access token (a JWT).
func v3Key(k string) bool {
	if len(k) != 32 {
		return false
	}
	for _, c := range k {
		if !strings.ContainsRune("0123456789abcdef", c) {
			return false
		}
	}
	return true
}

// scrub removes a secret from an error's text.
func scrub(err error, secret string) error {
	if secret == "" || !strings.Contains(err.Error(), secret) {
		return err
	}
	return &scrubbed{err: err, msg: strings.ReplaceAll(err.Error(), secret, "REDACTED")}
}

type scrubbed struct {
	err error
	msg string
}

func (s *scrubbed) Error() string { return s.msg }
func (s *scrubbed) Unwrap() error { return s.err }
