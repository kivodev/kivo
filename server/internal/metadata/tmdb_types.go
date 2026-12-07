// TMDb's response types and their conversion to metadata.

package metadata

import (
	"cmp"
	"slices"
	"strconv"
	"strings"

	"github.com/mmcdole/kivo/internal/catalog"
)

type tmdbName struct {
	ID   int    `json:"id"`
	Name string `json:"name"`
}

type tmdbCast struct {
	ID          int    `json:"id"`
	Name        string `json:"name"`
	Character   string `json:"character"`
	Order       int    `json:"order"`
	ProfilePath string `json:"profile_path"`
}

type tmdbCrew struct {
	ID          int    `json:"id"`
	Name        string `json:"name"`
	Job         string `json:"job"`
	ProfilePath string `json:"profile_path"`
}

type tmdbCredits struct {
	Cast []tmdbCast `json:"cast"`
	Crew []tmdbCrew `json:"crew"`
}

type tmdbImage struct {
	FilePath string  `json:"file_path"`
	Lang     string  `json:"iso_639_1"`
	Vote     float64 `json:"vote_average"`
	Width    int     `json:"width"`
	Height   int     `json:"height"`
}

type tmdbImageSet struct {
	Posters   []tmdbImage `json:"posters"`
	Backdrops []tmdbImage `json:"backdrops"`
	Logos     []tmdbImage `json:"logos"`
	Stills    []tmdbImage `json:"stills"`
}

type tmdbTranslations struct {
	Translations []tmdbTranslation `json:"translations"`
}

type tmdbTranslation struct {
	Lang string `json:"iso_639_1"`
	Data struct {
		Title    string `json:"title"`
		Name     string `json:"name"`
		Overview string `json:"overview"`
	} `json:"data"`
}

type tmdbContentRating struct {
	Country string `json:"iso_3166_1"`
	Rating  string `json:"rating"`
}

type tmdbPart struct {
	ID          int    `json:"id"`
	ReleaseDate string `json:"release_date"`
}

// tmdbVideo is one of the videos TMDb lists for a movie or series.
type tmdbVideo struct {
	Key       string `json:"key"`
	Name      string `json:"name"`
	Site      string `json:"site"`
	Type      string `json:"type"`
	Official  bool   `json:"official"`
	Lang      string `json:"iso_639_1"`
	Published string `json:"published_at"` // RFC 3339 in one format, so the text sorts by time
}

// tmdbVideos is the videos a movie's or series' details append.
type tmdbVideos struct {
	Results []tmdbVideo `json:"results"`
}

type tmdbExternalIDs struct {
	IMDb string `json:"imdb_id"`
	TVDB int    `json:"tvdb_id"`
}

// tmdbRecommendations is the first page of the titles TMDb recommends for
// a movie or series, which its details append.
type tmdbRecommendations struct {
	Results []struct {
		ID int `json:"id"`
	} `json:"results"`
}

// ids returns the recommended titles' IDs, best first. It is never nil,
// because an empty list clears the work's recommendations.
func (r tmdbRecommendations) ids() []string {
	out := []string{}
	for _, x := range r.Results {
		if x.ID > 0 {
			out = append(out, strconv.Itoa(x.ID))
		}
	}
	return out
}

// tmdbVotes is TMDb's community rating of a movie, series or episode.
type tmdbVotes struct {
	VoteAverage float64 `json:"vote_average"`
	VoteCount   int     `json:"vote_count"`
}

// community converts the votes to catalog's form. It returns nil when there
// are no votes.
func (v tmdbVotes) community() *catalog.CommunityRating {
	if v.VoteCount <= 0 {
		return nil
	}
	return &catalog.CommunityRating{Rating: min(max(v.VoteAverage, 0), 10), Votes: v.VoteCount}
}

type tmdbMovie struct {
	ID                  int        `json:"id"`
	Title               string     `json:"title"`
	OriginalTitle       string     `json:"original_title"`
	OriginalLanguage    string     `json:"original_language"`
	Overview            string     `json:"overview"`
	ReleaseDate         string     `json:"release_date"`
	Genres              []tmdbName `json:"genres"`
	ProductionCompanies []tmdbName `json:"production_companies"`
	BelongsToCollection *tmdbName  `json:"belongs_to_collection"`
	AlternativeTitles   struct {
		Titles []struct {
			Title string `json:"title"`
		} `json:"titles"`
	} `json:"alternative_titles"`
	ReleaseDates struct {
		Results []struct {
			Country      string `json:"iso_3166_1"`
			ReleaseDates []struct {
				ContentRating string `json:"certification"`
				ReleaseDate   string `json:"release_date"`
			} `json:"release_dates"`
		} `json:"results"`
	} `json:"release_dates"`
	Credits  tmdbCredits `json:"credits"`
	Keywords struct {
		Keywords []tmdbName `json:"keywords"`
	} `json:"keywords"`
	ExternalIDs     tmdbExternalIDs     `json:"external_ids"`
	Images          tmdbImageSet        `json:"images"`
	Translations    tmdbTranslations    `json:"translations"`
	Videos          tmdbVideos          `json:"videos"`
	Recommendations tmdbRecommendations `json:"recommendations"`
	tmdbVotes
}

type tmdbSeries struct {
	ID               int        `json:"id"`
	Name             string     `json:"name"`
	OriginalName     string     `json:"original_name"`
	OriginalLanguage string     `json:"original_language"`
	Overview         string     `json:"overview"`
	FirstAirDate     string     `json:"first_air_date"`
	Status           string     `json:"status"`
	Genres           []tmdbName `json:"genres"`
	Networks         []tmdbName `json:"networks"`
	Seasons          []struct {
		SeasonNumber int `json:"season_number"`
	} `json:"seasons"`
	AlternativeTitles struct {
		Results []struct {
			Title string `json:"title"`
		} `json:"results"`
	} `json:"alternative_titles"`
	ContentRatings struct {
		Results []tmdbContentRating `json:"results"`
	} `json:"content_ratings"`
	Credits  tmdbCredits `json:"credits"`
	Keywords struct {
		Results []tmdbName `json:"results"`
	} `json:"keywords"`
	ExternalIDs     tmdbExternalIDs     `json:"external_ids"`
	Images          tmdbImageSet        `json:"images"`
	Translations    tmdbTranslations    `json:"translations"`
	Videos          tmdbVideos          `json:"videos"`
	Recommendations tmdbRecommendations `json:"recommendations"`
	tmdbVotes
}

// ended reports whether a series will get no new episodes, so its data can
// be cached for longer.
func (s *tmdbSeries) ended() bool { return s.Status == "Ended" || s.Status == "Canceled" }

type tmdbSeason struct {
	SeasonNumber int           `json:"season_number"`
	Name         string        `json:"name"`
	Overview     string        `json:"overview"`
	AirDate      string        `json:"air_date"`
	PosterPath   string        `json:"poster_path"`
	Episodes     []tmdbEpisode `json:"episodes"`
}

type tmdbEpisode struct {
	ID            int        `json:"id"`
	Name          string     `json:"name"`
	Overview      string     `json:"overview"`
	AirDate       string     `json:"air_date"`
	StillPath     string     `json:"still_path"`
	SeasonNumber  int        `json:"season_number"`
	EpisodeNumber int        `json:"episode_number"`
	Crew          []tmdbCrew `json:"crew"`
	GuestStars    []tmdbCast `json:"guest_stars"`
	tmdbVotes
}

type tmdbCollection struct {
	PosterPath   string     `json:"poster_path"`
	BackdropPath string     `json:"backdrop_path"`
	Parts        []tmdbPart `json:"parts"`
}

// tmdbPreview maps an artwork kind to the TMDb size its preview is made
// from. Each is the smallest TMDb size that is about as wide as the kind's
// smallest width, or wider.
var tmdbPreview = map[string]string{artworkPoster: "w342", artworkBackdrop: "w780", artworkLogo: "w500", artworkStill: "w300"}

// imagesOf converts a TMDb image set to providerImages, keeping only images with a
// path. Each image's preview is the same image at its kind's preview size.
func imagesOf(set tmdbImageSet, original string) providerImages {
	list := func(imgs []tmdbImage, kind string) []providerImage {
		var out []providerImage
		for _, img := range imgs {
			if strings.HasPrefix(img.FilePath, "/") {
				out = append(out, providerImage{
					URL: tmdbImages + img.FilePath, Preview: strings.TrimSuffix(tmdbImages, "original") + tmdbPreview[kind] + img.FilePath,
					Language: img.Lang, Score: img.Vote, Width: img.Width, Height: img.Height,
				})
			}
		}
		return out
	}
	return providerImages{
		Original: original, Posters: list(set.Posters, artworkPoster), Backdrops: list(set.Backdrops, artworkBackdrop),
		Logos: list(set.Logos, artworkLogo), Stills: list(set.Stills, artworkStill),
	}
}

// translated returns the translation into the original language, or else
// into English. These are the fallbacks for text missing in the metadata
// language.
func translated(t tmdbTranslations, original string) tmdbTranslation {
	for _, want := range []string{original, "en"} {
		for _, tr := range t.Translations {
			if tr.Lang == want && (tr.Data.Overview != "" || tr.Data.Title != "" || tr.Data.Name != "") {
				return tr
			}
		}
	}
	return tmdbTranslation{}
}

// collectionOrder returns a movie's place in its collection by release
// date, counting from 1. It returns zero if the movie isn't listed.
func collectionOrder(c *tmdbCollection, movie int) int {
	parts := slices.Clone(c.Parts)
	slices.SortStableFunc(parts, func(a, b tmdbPart) int {
		switch {
		case a.ReleaseDate == b.ReleaseDate:
			return 0
		case a.ReleaseDate == "": // unreleased last
			return 1
		case b.ReleaseDate == "":
			return -1
		}
		return strings.Compare(a.ReleaseDate, b.ReleaseDate)
	})
	for i, p := range parts {
		if p.ID == movie {
			return i + 1
		}
	}
	return 0
}

// tmdbNames returns the names of TMDb genres, companies, networks or
// keywords.
func tmdbNames(ns []tmdbName) []string {
	out := make([]string, len(ns))
	for i, n := range ns {
		out[i] = n.Name
	}
	return out
}

// castOf converts TMDb's cast to people, in billing order.
func castOf(cast []tmdbCast) []providerPerson {
	cast = slices.Clone(cast)
	slices.SortStableFunc(cast, func(a, b tmdbCast) int { return a.Order - b.Order })
	out := make([]providerPerson, len(cast))
	for i, c := range cast {
		out[i] = providerPerson{IDs: tmdbPerson(c.ID), Name: c.Name, Role: roleActor, Character: c.Character, Photo: profile(c.ProfilePath)}
	}
	return out
}

// crewOf returns the directors and writers in TMDb's crew.
func crewOf(crew []tmdbCrew) []providerPerson {
	var out []providerPerson
	for _, c := range crew {
		if role := map[string]string{"Director": roleDirector, "Writer": roleWriter, "Screenplay": roleWriter}[c.Job]; role != "" {
			out = append(out, providerPerson{IDs: tmdbPerson(c.ID), Name: c.Name, Role: role, Photo: profile(c.ProfilePath)})
		}
	}
	return out
}

// tmdbPerson returns a person's TMDb external ID, or nil when id is zero.
func tmdbPerson(id int) []catalog.ExternalID {
	if id == 0 {
		return nil
	}
	return []catalog.ExternalID{{Provider: provTMDb, Kind: "person", ID: strconv.Itoa(id)}}
}

// profile returns the URL of a person's photo, or empty when there is none.
func profile(path string) string {
	if path == "" {
		return ""
	}
	return tmdbProfiles + path
}

// maxTrailers is how many of a movie's or series' trailers are kept. Its
// page shows them in one row, and the best few are the ones worth a place
// in it.
const maxTrailers = 5

// trailersOf returns a movie's or series' trailers on YouTube, best first, and at most
// maxTrailers of them. Official trailers come first, then the metadata
// language, then English, then the newest. Teasers, clips and featurettes
// are left out.
func trailersOf(videos []tmdbVideo, lang string) []catalog.Trailer {
	base, _, _ := strings.Cut(lang, "-")
	rank := func(v tmdbVideo) int {
		switch v.Lang {
		case base:
			return 0
		case "en":
			return 1
		}
		return 2
	}
	videos = slices.DeleteFunc(slices.Clone(videos), func(v tmdbVideo) bool {
		return v.Site != "YouTube" || v.Type != "Trailer" || v.Key == ""
	})
	slices.SortStableFunc(videos, func(a, b tmdbVideo) int {
		if a.Official != b.Official {
			if a.Official {
				return -1
			}
			return 1
		}
		return cmp.Or(cmp.Compare(rank(a), rank(b)), cmp.Compare(b.Published, a.Published))
	})
	out := []catalog.Trailer{} // non-nil, because an empty list clears the work's trailers
	for _, v := range videos {
		if len(out) == maxTrailers {
			break
		}
		if slices.ContainsFunc(out, func(t catalog.Trailer) bool { return t.Key == v.Key }) {
			continue
		}
		out = append(out, catalog.Trailer{Key: v.Key, Title: v.Name})
	}
	return out
}
