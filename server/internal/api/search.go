package api

import (
	"context"

	"github.com/mmcdole/kivo/internal/api/internal/gen"
	"github.com/mmcdole/kivo/internal/query"
)

func (h *personalHandlers) SearchCatalog(ctx context.Context, req gen.SearchCatalogRequestObject) (gen.SearchCatalogResponseObject, error) {
	pg, err := pagingOf(nil, req.Params.Limit)
	if err != nil {
		return nil, err
	}
	r, err := h.query.Search(ctx, callerOf(ctx).viewer, req.Params.Q, query.SearchOptions{
		Kind: string(deref(req.Params.Kind)), Offset: deref(req.Params.Offset), Limit: pg.limit,
	})
	if err != nil {
		return nil, err
	}
	out := gen.SearchResults{
		Sections: each(r.Sections, func(s query.SearchSection) gen.SearchSection {
			return gen.SearchSection{Kind: gen.SearchKind(s.Kind), HasMore: s.HasMore}
		}),
		Works:       summaries(r.Works),
		People:      make([]gen.PersonSummary, len(r.People)),
		Collections: each(r.Collections, collectionSummary),
	}
	for i, p := range r.People {
		out.People[i] = gen.PersonSummary{ID: p.ID, Name: p.Name, Photo: imageRef(p.Photo), Role: p.Role, WorkCount: p.Roots}
	}
	return gen.SearchCatalog200JSONResponse(out), nil
}
