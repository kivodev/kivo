package api

import (
	"slices"

	"github.com/mmcdole/kivo/internal/api/internal/display"
	"github.com/mmcdole/kivo/internal/api/internal/gen"
	"github.com/mmcdole/kivo/internal/catalog"
	"github.com/mmcdole/kivo/internal/id"
	"github.com/mmcdole/kivo/internal/markers"
	"github.com/mmcdole/kivo/internal/media"
	"github.com/mmcdole/kivo/internal/mediaplan"
	"github.com/mmcdole/kivo/internal/metadata"
	"github.com/mmcdole/kivo/internal/query"
	"github.com/mmcdole/kivo/internal/users"
)

// workDetail is a detail page on the wire. For each version it carries the
// tracks the user's play would start with and the markers a play would have.
func workDetail(d query.WorkDetail, tracks mediaplan.Preferred, marks map[id.ID][]markers.Marker, v users.Viewer) gen.WorkDetail {
	out := gen.WorkDetail{
		WorkSummary:   summary(d.Summary),
		OriginalTitle: opt(d.OriginalTitle), SortTitle: opt(d.Summary.SortTitle), Overview: opt(d.Overview),
		Genres: nonNil(d.Genres), Studios: nonNil(d.Companies),
		Credits: []gen.Credit{}, ExternalIds: []gen.ExternalID{}, Versions: []gen.Version{},
		Extras: summaries(d.Extras), Collections: each(d.Collections, collectionSummary),
		ListIds: ptr(nonNil(d.ListIDs)),
	}
	// A season or episode without its own content rating takes its series'
	// rating.
	out.ContentRating = opt(d.ContentRating)
	for _, c := range d.Credits {
		out.Credits = append(out.Credits, gen.Credit{PersonID: c.Person, Name: c.Name, Role: c.Role, Character: opt(c.Character), Photo: imageRef(c.Photo)})
	}
	for _, e := range d.ExternalIDs {
		out.ExternalIds = append(out.ExternalIds, gen.ExternalID{Provider: gen.ExternalProvider(e.Provider), Kind: e.Kind, ID: e.ID})
	}
	if v.Admin() {
		locked := make([]string, 0, len(d.LockedFields))
		for _, f := range d.LockedFields {
			locked = append(locked, lockedFieldName(d.Summary.Kind, f))
		}
		slices.Sort(locked)
		out.LockedFields = &locked
	}
	out.Versions = versions(d, tracks, marks)
	if len(out.Versions) > 0 {
		out.CanSaveSeriesTracks, out.HasSavedSeriesTracks = &tracks.Remembers, &tracks.Remembered
	}
	if out.Series != nil {
		out.Series.SeasonCount = &d.Children
		if d.NextUp != nil {
			n := summary(*d.NextUp)
			out.Series.NextUp = &n
		}
	}
	if out.Season != nil {
		out.Season.EpisodeCount = &d.Children
	}
	if out.Episode != nil {
		out.Episode.PreviousID, out.Episode.NextID = opt(d.PreviousEpisode), opt(d.NextEpisode)
	}
	setTrailers(&out, d.Trailers)
	if len(d.Similar) > 0 {
		similar := summaries(d.Similar)
		out.Similar = &similar
	}
	if b := d.Book; b != nil && out.Book != nil {
		out.Book.Subtitle, out.Book.Publisher, out.Book.Language = opt(b.Subtitle), opt(b.Publisher), opt(b.Language)
		out.Book.ReleaseDate = opt(b.ReleaseDate)
	}
	return out
}

// setTrailers puts a movie's or series' trailers on its movie or series
// object. A work without trailers gets none.
func setTrailers(out *gen.WorkDetail, trailers []query.Trailer) {
	if len(trailers) == 0 {
		return
	}
	ts := make([]gen.LinkedTrailer, len(trailers))
	for i, t := range trailers {
		ts[i] = gen.LinkedTrailer{ID: t.ID, Title: t.Title, URL: t.URL, Image: imageRef(t.Image)}
	}
	if out.Series != nil {
		out.Series.Trailers = &ts
		return
	}
	if out.Movie == nil { // a summary has a movie's object only for its edition
		out.Movie = &gen.MovieInfo{}
	}
	out.Movie.Trailers = &ts
}

// versions converts a detail page's versions. For an episode or a movie,
// each version carries the tracks the user's play would start with and the
// markers a play would have.
func versions(d query.WorkDetail, tracks mediaplan.Preferred, marks map[id.ID][]markers.Marker) []gen.Version {
	out := []gen.Version{}
	for _, ver := range d.Versions {
		gv := version(ver, d.OriginalLanguage)
		if k := d.Summary.Kind; k == catalog.KindEpisode || k == catalog.KindMovie {
			gv.Markers = ptr(markerList(marks[ver.ID]))
		}
		if t, ok := tracks.Versions[ver.ID]; ok {
			gv.InitialAudioTrackID, gv.InitialSubtitleTrackID = opt(t.Audio), opt(t.Subtitle)
		}
		if t, ok := tracks.Defaults[ver.ID]; ok {
			gv.AutomaticAudioTrackID, gv.AutomaticSubtitleTrackID = opt(t.Audio), opt(t.Subtitle)
		}
		out = append(out, gv)
	}
	return out
}

// version is a technical version on the wire. It lists the works it
// covers, its name and its video's resolution and HDR format. Audio tracks in the
// work's original language are marked as original.
func version(v query.Version, original string) gen.Version {
	out := gen.Version{
		ID: v.ID, Edition: opt(v.Edition), Available: !v.Unavailable, LibraryID: opt(v.Library),
		DurationMs: ms(v.Duration), SizeBytes: v.Size, Parts: []gen.VersionPart{}, Tracks: []gen.Track{},
		WorkIds: nonNil(v.Works), ChapterCount: opt(v.Chapters),
	}
	if len(v.Parts) > 0 {
		out.Container = opt(v.Parts[0].Container)
		out.BitrateBps = opt(int64(v.Parts[0].Bitrate))
	}
	for _, p := range v.Parts {
		out.Parts = append(out.Parts, gen.VersionPart{FileID: p.File, Name: p.Name, DurationMs: ms(p.Duration), SizeBytes: p.Size})
	}
	probed := each(v.Tracks, func(t query.Track) media.Track { return t.Media })
	originals := media.OriginalAudio(probed, original)
	for i, t := range v.Tracks {
		gt := track(t.ID, probed[i], t.Source)
		gt.Original = opt(originals[i])
		if gt.Video != nil && out.Resolution == nil {
			out.Resolution, out.Hdr = gt.Video.Resolution, gt.Video.Hdr
		}
		out.Tracks = append(out.Tracks, gt)
	}
	named(out.Tracks)
	out.Name = display.VersionName(out)
	if len(v.ChapterList) > 0 {
		out.Chapters = ptr(each(v.ChapterList, func(c query.Chapter) gen.Chapter {
			return gen.Chapter{StartMs: ms(c.Start), EndMs: ms(c.End), Title: opt(c.Title)}
		}))
	}
	return out
}

// lockedFields maps catalog's snake_case locked field names to the API's
// camelCase ones. Catalog's release date is an episode's air date or a
// book's release date. Its companies are a work's studios or a book's
// publisher.
var lockedFields = map[string]string{
	catalog.FieldTitle: "title", catalog.FieldSortTitle: "sortTitle", catalog.FieldOriginalTitle: "originalTitle",
	catalog.FieldYear: "year", catalog.FieldOverview: "overview", catalog.FieldReleaseDate: "episode.airDate",
	catalog.FieldContentRating: "contentRating", catalog.FieldGenres: "genres", catalog.FieldTags: "tags",
	catalog.FieldCompanies: "studios", catalog.FieldCredits: "credits",
	catalog.FieldAuthors: "book.authors", catalog.FieldNarrators: "book.narrators", catalog.FieldSeries: "book.series",
	catalog.FieldSubtitle: "book.subtitle", catalog.FieldASIN: "book.asin",
}

var bookLockedFields = map[string]string{catalog.FieldReleaseDate: "book.releaseDate", catalog.FieldCompanies: "book.publisher"}

func lockedFieldName(kind catalog.WorkKind, f string) string {
	if n, ok := bookLockedFields[f]; ok && kind == catalog.KindBook {
		return n
	}
	if n, ok := lockedFields[f]; ok {
		return n
	}
	return f
}

// match is a "Fix match" result on the wire. A book's result also carries
// its authors, narrators, subtitle, overview and running time.
func match(m metadata.Match) gen.MatchCandidate {
	out := gen.MatchCandidate{
		ID: matchID(m.ID), Provider: gen.ExternalProvider(m.ID.Provider), Kind: gen.MatchKind(m.ID.Kind), Title: m.Title,
		OriginalTitle: opt(m.OriginalTitle), Year: opt(m.Year),
	}
	if m.ID.Provider == catalog.ASIN.Provider {
		out.Subtitle, out.Overview = m.Subtitle, m.Overview
		out.Authors, out.Narrators = &m.Authors, &m.Narrators
		out.DurationMs = opt(int(m.Duration.Milliseconds()))
	}
	return out
}
