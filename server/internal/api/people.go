package api

import (
	"context"

	"github.com/mmcdole/kivo/internal/api/internal/gen"
	"github.com/mmcdole/kivo/internal/query"
)

func (h *catalogHandlers) GetPerson(ctx context.Context, req gen.GetPersonRequestObject) (gen.GetPersonResponseObject, error) {
	p, err := h.query.Person(ctx, callerOf(ctx).viewer, req.ID)
	if err != nil {
		return nil, err
	}
	return gen.GetPerson200JSONResponse(person(p)), nil
}

func (h *catalogHandlers) UpdatePerson(ctx context.Context, req gen.UpdatePersonRequestObject) (gen.UpdatePersonResponseObject, error) {
	v := callerOf(ctx).viewer
	if _, err := h.query.Person(ctx, v, req.ID); err != nil {
		return nil, err
	}
	into, err := h.catalog.RenamePerson(ctx, req.ID, req.Body.Name)
	if err != nil {
		return nil, err
	}
	p, err := h.query.Person(ctx, v, into)
	if err != nil {
		return nil, err
	}
	return gen.UpdatePerson200JSONResponse(person(p)), nil
}

func (h *catalogHandlers) GetPersonBiography(ctx context.Context, req gen.GetPersonBiographyRequestObject) (gen.GetPersonBiographyResponseObject, error) {
	overview, tmdbID, err := h.query.PersonBiography(ctx, callerOf(ctx).viewer, req.ID)
	if err != nil {
		return nil, err
	}
	if overview == "" && tmdbID != "" {
		overview = h.metadata.Biography(ctx, tmdbID)
	}
	return gen.GetPersonBiography200JSONResponse{Overview: opt(overview)}, nil
}

func person(p query.Person) gen.Person {
	out := gen.Person{
		CanLoadBiography: opt(p.Overview == "" && p.TMDbID != ""),
		ID:               p.ID, Name: p.Name, Overview: opt(p.Overview), Photo: imageRef(p.Photo), Works: summaries(p.Roots),
		BookSeries: []gen.BookSeries{}, Standalone: summaries(p.Standalone), Narrated: summaries(p.Narrated),
	}
	for _, s := range p.Series {
		out.BookSeries = append(out.BookSeries, bookSeries(s))
	}
	return out
}
