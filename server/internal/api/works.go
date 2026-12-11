package api

import (
	"context"
	"strings"
	"time"

	"github.com/mmcdole/kivo/internal/api/internal/gen"
	"github.com/mmcdole/kivo/internal/catalog"
	"github.com/mmcdole/kivo/internal/id"
	"github.com/mmcdole/kivo/internal/identify"
	"github.com/mmcdole/kivo/internal/markers"
	"github.com/mmcdole/kivo/internal/metadata"
	"github.com/mmcdole/kivo/internal/playback"
	"github.com/mmcdole/kivo/internal/users"
)

// ListWorkChildren lists a series' seasons or a season's episodes. The
// list is not paged.
func (h *workHandlers) ListWorkChildren(ctx context.Context, req gen.ListWorkChildrenRequestObject) (gen.ListWorkChildrenResponseObject, error) {
	items, err := h.query.Children(ctx, callerOf(ctx).viewer, req.ID)
	if err != nil {
		return nil, err
	}
	return gen.ListWorkChildren200JSONResponse{Items: summaries(items)}, nil
}

// GetCollection returns a collection with all of its root works. They are
// not paged.
func (h *workHandlers) GetCollection(ctx context.Context, req gen.GetCollectionRequestObject) (gen.GetCollectionResponseObject, error) {
	p, err := h.query.Collection(ctx, callerOf(ctx).viewer, req.ID)
	if err != nil {
		return nil, err
	}
	c := p.Collection
	return gen.GetCollection200JSONResponse{
		ID: c.ID, Name: c.Name, Source: collectionSource(c.Source), Items: summaries(p.Items),
		Images: gen.WorkImages{Poster: imageRef(c.Images.Poster), Backdrop: imageRef(c.Images.Backdrop)},
	}, nil
}

func (h *workHandlers) GetWork(ctx context.Context, req gen.GetWorkRequestObject) (gen.GetWorkResponseObject, error) {
	w, err := h.detail(ctx, callerOf(ctx).viewer, req.ID)
	if err != nil {
		return nil, err
	}
	return gen.GetWork200JSONResponse(w), nil
}

// detail returns a work's detail page as query builds it. For each version
// it adds the tracks the user's play would start with and the markers a
// play would have.
func (h *workHandlers) detail(ctx context.Context, v users.Viewer, w id.ID) (gen.WorkDetail, error) {
	d, err := h.query.Detail(ctx, v, w)
	if err != nil {
		return gen.WorkDetail{}, err
	}
	var tracks playback.Preferred
	var marks map[id.ID][]markers.Marker
	if len(d.Versions) > 0 {
		if tracks, err = h.playback.Preferred(ctx, v, w); err != nil {
			return gen.WorkDetail{}, err
		}
		if marks, err = h.markers.WorkMarkers(ctx, w); err != nil {
			return gen.WorkDetail{}, err
		}
	}
	return workDetail(d, tracks, marks, v), nil
}

func (h *workHandlers) UpdateWork(ctx context.Context, req gen.UpdateWorkRequestObject) (gen.UpdateWorkResponseObject, error) {
	v := callerOf(ctx).viewer
	if err := h.identify.EditWork(ctx, v, req.ID, parseWorkEdit(req.Body)); err != nil {
		return nil, err
	}
	w, err := h.detail(ctx, v, req.ID)
	if err != nil {
		return nil, err
	}
	return gen.UpdateWork200JSONResponse(w), nil
}

// maxBookEdit is the most books one batch edit takes. It matches maxItems
// of WorksUpdate.workIds in the spec.
const maxBookEdit = 500

func (h *workHandlers) UpdateWorks(ctx context.Context, req gen.UpdateWorksRequestObject) (gen.UpdateWorksResponseObject, error) {
	b := req.Body
	v := callerOf(ctx).viewer
	if len(b.WorkIds) > maxBookEdit {
		return nil, invalid("workIds lists too many works", field("/workIds", "tooLarge"))
	}
	e := catalog.BookEdit{Authors: deref(b.Authors), Narrators: deref(b.Narrators), Genres: deref(b.Genres)}
	if b.Authors != nil {
		e.Authors = nonNil(e.Authors)
	}
	if b.Narrators != nil {
		e.Narrators = nonNil(e.Narrators)
	}
	if b.Genres != nil {
		e.Genres = nonNil(e.Genres)
	}
	if s := b.Series; s != nil {
		e.Series = &catalog.SeriesEdit{Name: s.Name, KeepPosition: deref(s.KeepPosition)}
	}
	if err := h.catalog.EditBooks(ctx, v, b.WorkIds, e); err != nil {
		return nil, err
	}
	books, err := h.query.Summaries(ctx, v, b.WorkIds)
	if err != nil {
		return nil, err
	}
	return gen.UpdateWorks200JSONResponse(gen.WorkSummaryList{Items: summaries(books)}), nil
}

// UpdateWorkTracks sets the caller's track choice for an episode's
// series and returns the episode's detail, which now starts with it.
func (h *workHandlers) UpdateWorkTracks(ctx context.Context, req gen.UpdateWorkTracksRequestObject) (gen.UpdateWorkTracksResponseObject, error) {
	var pick playback.TrackPick
	if a := req.Body.AudioTrackID; a != nil {
		if *a == "default" {
			pick.ForgetAudio = true
		} else {
			t, err := id.Parse(*a)
			if err != nil {
				return nil, invalid("audioTrackId: a track ID or default", field("/audioTrackId", "invalid"))
			}
			pick.Audio = &t
		}
	}
	if s := req.Body.SubtitleTrackID; s != nil {
		if *s == "default" {
			pick.ForgetSubtitle = true
		} else {
			var err error
			if pick.Subtitle, err = parseSubtitleChoice(s); err != nil {
				return nil, err
			}
		}
	}
	v := callerOf(ctx).viewer
	if err := h.playback.ChooseTracks(ctx, v, req.ID, pick); err != nil {
		return nil, err
	}
	w, err := h.detail(ctx, v, req.ID)
	if err != nil {
		return nil, err
	}
	return gen.UpdateWorkTracks200JSONResponse(w), nil
}

func (h *workHandlers) ListWorkMatches(ctx context.Context, req gen.ListWorkMatchesRequestObject) (gen.ListWorkMatchesResponseObject, error) {
	p := req.Params
	s := identify.MatchSearch{Provider: optAs[string](deref(p.Provider)), Query: p.Query, Year: p.Year, Author: p.Author}
	matches, err := h.identify.SearchMatches(ctx, callerOf(ctx).viewer, req.ID, s)
	if err != nil {
		return nil, err
	}
	return gen.ListWorkMatches200JSONResponse{Items: each(matches, match)}, nil
}

func (h *workHandlers) MatchWork(ctx context.Context, req gen.MatchWorkRequestObject) (gen.MatchWorkResponseObject, error) {
	b := req.Body
	x, ok := parseMatchID(b.MatchID)
	if !ok {
		return nil, invalid("unknown match", field("/matchId", "invalid"))
	}
	v := callerOf(ctx).viewer
	matched, err := h.identify.FixMatch(ctx, v, req.ID, x)
	if err != nil {
		return nil, err
	}
	w, err := h.detail(ctx, v, matched)
	if err != nil {
		return nil, err
	}
	return gen.MatchWork200JSONResponse(w), nil
}

func (h *workHandlers) UnmatchWork(ctx context.Context, req gen.UnmatchWorkRequestObject) (gen.UnmatchWorkResponseObject, error) {
	v := callerOf(ctx).viewer
	work, err := h.identify.Unmatch(ctx, v, req.ID)
	if err != nil {
		return nil, err
	}
	w, err := h.detail(ctx, v, work)
	if err != nil {
		return nil, err
	}
	return gen.UnmatchWork200JSONResponse(w), nil
}

func (h *workHandlers) RefreshWorkMetadata(ctx context.Context, req gen.RefreshWorkMetadataRequestObject) (gen.RefreshWorkMetadataResponseObject, error) {
	if err := h.identify.Refresh(ctx, callerOf(ctx).viewer, req.ID); err != nil {
		return nil, err
	}
	return gen.RefreshWorkMetadata202JSONResponse{}, nil
}

func (h *catalogHandlers) ListContentRatings(ctx context.Context, req gen.ListContentRatingsRequestObject) (gen.ListContentRatingsResponseObject, error) {
	ratings, err := h.contentRatings(ctx, req.Params.WorkID)
	if err != nil {
		return nil, err
	}
	out := gen.ListContentRatings200JSONResponse{Items: []gen.ContentRating{}}
	for _, r := range ratings {
		out.Items = append(out.Items, gen.ContentRating{Name: r.Name, Age: r.Age})
	}
	return out, nil
}

// contentRatings lists the content ratings of a work's content rating
// country. Without a work it uses the server's country.
func (h *catalogHandlers) contentRatings(ctx context.Context, work *id.ID) ([]metadata.ContentRating, error) {
	if work == nil {
		return h.metadata.ContentRatings(""), nil
	}
	return h.metadata.WorkContentRatings(ctx, callerOf(ctx).viewer, *work)
}

// match is a "Fix match" result on the wire. A book's result also carries
// its authors, narrators, subtitle, overview and running time.
func match(m metadata.Match) gen.Match {
	out := gen.Match{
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

// matchID is a match's opaque ID. It encodes the provider, the kind and
// the provider's ID.
func matchID(x catalog.ExternalID) string { return x.Provider + ":" + x.Kind + ":" + x.ID }

func parseMatchID(s string) (catalog.ExternalID, bool) {
	parts := strings.SplitN(s, ":", 3)
	if len(parts) != 3 || parts[0] == "" || parts[1] == "" || parts[2] == "" {
		return catalog.ExternalID{}, false
	}
	return catalog.ExternalID{Provider: parts[0], Kind: parts[1], ID: parts[2]}, true
}

// parseWorkEdit reads an admin's edit of a work, keeping only the fields
// the request sets. A movie's or series' studios and a book's publisher
// are its companies. An episode's air date and a book's release date are
// its release date.
func parseWorkEdit(b *gen.UpdateWorkJSONRequestBody) identify.WorkEdit {
	var e identify.WorkEdit
	m, fields := &e.Metadata, &e.Fields
	setField(fields, catalog.FieldTitle, &m.Title, b.Title)
	setField(fields, catalog.FieldSortTitle, &m.SortTitle, b.SortTitle)
	setField(fields, catalog.FieldOriginalTitle, &m.OriginalTitle, b.OriginalTitle)
	setField(fields, catalog.FieldYear, &m.Year, b.Year)
	setField(fields, catalog.FieldOverview, &m.Overview, b.Overview)
	setField(fields, catalog.FieldGenres, &m.Genres, b.Genres)
	setField(fields, catalog.FieldCompanies, &m.Companies, b.Studios)
	e.ContentRating = b.ContentRating
	if b.Episode != nil && b.Episode.AirDate != nil {
		m.ReleaseDate = b.Episode.AirDate.Format(time.DateOnly)
		*fields = append(*fields, catalog.FieldReleaseDate)
	}
	if b.Series != nil {
		e.Ordering = b.Series.Ordering
	}
	if bk := b.Book; bk != nil {
		m.Book = &catalog.BookMetadata{}
		setField(fields, catalog.FieldSubtitle, &m.Book.Subtitle, bk.Subtitle)
		if bk.Publisher != nil {
			m.Companies = []string{}
			if p := strings.TrimSpace(*bk.Publisher); p != "" {
				m.Companies = []string{p}
			}
			*fields = append(*fields, catalog.FieldCompanies)
		}
		setField(fields, catalog.FieldReleaseDate, &m.ReleaseDate, bk.ReleaseDate)
		setField(fields, catalog.FieldASIN, &m.Book.ASIN, bk.Asin)
		setField(fields, catalog.FieldAuthors, &m.Book.Authors, bk.Authors)
		setField(fields, catalog.FieldNarrators, &m.Book.Narrators, bk.Narrators)
		if bk.Series != nil {
			m.Book.Series = []catalog.SeriesRef{}
			for _, s := range *bk.Series {
				m.Book.Series = append(m.Book.Series, catalog.SeriesRef{Name: s.Name, Position: deref(s.Position), Primary: deref(s.Primary)})
			}
			*fields = append(*fields, catalog.FieldSeries)
		}
	}
	return e
}

// setField copies *v to *dst and adds field to fields when the request
// sets the value.
func setField[T any](fields *[]string, field string, dst, v *T) {
	if v != nil {
		*dst = *v
		*fields = append(*fields, field)
	}
}
