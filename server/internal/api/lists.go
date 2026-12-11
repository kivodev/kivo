package api

import (
	"context"
	"errors"

	"github.com/mmcdole/kivo/internal/api/internal/gen"
	"github.com/mmcdole/kivo/internal/catalog"
	"github.com/mmcdole/kivo/internal/query"
	"github.com/mmcdole/kivo/internal/userstate"
	"github.com/mmcdole/kivo/internal/workquery"
)

// listOf converts a list.
func listOf(l query.List) gen.WorkList {
	out := gen.WorkList{ID: l.ID, Name: l.Name, Kind: gen.ListKindManual, BuiltIn: l.BuiltIn, WorkCount: l.Works}
	if l.Items != nil {
		items := summaries(l.Items)
		out.Items = &items
	}
	if l.Smart == nil {
		sort := gen.ListSort(l.Sort)
		out.Sort = &sort
	} else {
		out.Kind = gen.ListKindSmart
		out.Smart = &gen.WorkListSmart{Query: wireQuery(l.Smart.Query)}
		if len(l.Smart.Errors) > 0 {
			errs := problemFields("/smart/query", l.Smart.Errors)
			out.Smart.Errors = &errs
		}
	}
	return out
}

// savedQuery checks a request's rules and returns them as stored JSON.
func savedQuery(smart *gen.SmartQuery) (*string, error) {
	if smart == nil {
		return nil, nil
	}
	saved, err := workQuery(smart.Query).Saved()
	var bad *workquery.InvalidError
	if errors.As(err, &bad) {
		return nil, invalid("invalid query", problemFields("/smart/query", bad.Problems)...)
	}
	if err != nil {
		return nil, err
	}
	return &saved, nil
}

func (h *handlers) ListLists(ctx context.Context, req gen.ListListsRequestObject) (gen.ListListsResponseObject, error) {
	ls, err := h.deps.Query.Lists(ctx, callerOf(ctx).viewer, deref(req.Params.Previews))
	if err != nil {
		return nil, err
	}
	return gen.ListLists200JSONResponse{Items: each(ls, listOf)}, nil
}

func (h *handlers) CreateList(ctx context.Context, req gen.CreateListRequestObject) (gen.CreateListResponseObject, error) {
	v := callerOf(ctx).viewer
	saved, err := savedQuery(req.Body.Smart)
	if err != nil {
		return nil, err
	}
	listID, err := h.deps.Userstate.CreateList(ctx, v, req.Body.Name, saved)
	if err != nil {
		return nil, err
	}
	l, err := h.deps.Query.List(ctx, v, listID)
	if err != nil {
		return nil, err
	}
	return gen.CreateList201JSONResponse(listOf(l)), nil
}

func (h *handlers) GetList(ctx context.Context, req gen.GetListRequestObject) (gen.GetListResponseObject, error) {
	l, err := h.deps.Query.List(ctx, callerOf(ctx).viewer, req.ID)
	if err != nil {
		return nil, err
	}
	return gen.GetList200JSONResponse(listOf(l)), nil
}

func (h *handlers) UpdateList(ctx context.Context, req gen.UpdateListRequestObject) (gen.UpdateListResponseObject, error) {
	v := callerOf(ctx).viewer
	saved, err := savedQuery(req.Body.Smart)
	if err != nil {
		return nil, err
	}
	if req.Body.Name != nil || saved != nil || req.Body.Sort != nil {
		if err := h.deps.Userstate.UpdateList(ctx, v, req.ID, req.Body.Name, saved, (*userstate.ListSort)(req.Body.Sort)); err != nil {
			return nil, err
		}
	}
	l, err := h.deps.Query.List(ctx, v, req.ID)
	if err != nil {
		return nil, err
	}
	return gen.UpdateList200JSONResponse(listOf(l)), nil
}

func (h *handlers) DeleteList(ctx context.Context, req gen.DeleteListRequestObject) (gen.DeleteListResponseObject, error) {
	if err := h.deps.Userstate.DeleteList(ctx, callerOf(ctx).viewer, req.ID); err != nil {
		return nil, err
	}
	return gen.DeleteList204Response{}, nil
}

func (h *handlers) ListListWorks(ctx context.Context, req gen.ListListWorksRequestObject) (gen.ListListWorksResponseObject, error) {
	var kinds []catalog.WorkKind
	for _, k := range deref(req.Params.Kind) {
		if !k.Valid() {
			return nil, invalid("unknown kind", field("kind", "invalid"))
		}
		kinds = append(kinds, catalog.WorkKind(k))
	}
	o, err := gridOptionsOf(req.Params.Offset, req.Params.Limit)
	if err != nil {
		return nil, err
	}
	sort := userstate.ListSort(deref(req.Params.Sort))
	if sort != "" && !sort.Valid() {
		return nil, invalid("unknown sort", field("sort", "invalid"))
	}
	page, err := h.deps.Query.ListWorks(ctx, callerOf(ctx).viewer, req.ID, kinds, sort, o)
	if err != nil {
		return nil, err
	}
	return gen.ListListWorks200JSONResponse(workPage(page, o.Offset == 0)), nil
}

func (h *handlers) AddListWork(ctx context.Context, req gen.AddListWorkRequestObject) (gen.AddListWorkResponseObject, error) {
	if err := h.deps.Userstate.AddToList(ctx, callerOf(ctx).viewer, req.ID, req.Body.WorkID); err != nil {
		return nil, err
	}
	return gen.AddListWork204Response{}, nil
}

func (h *handlers) MoveListWorks(ctx context.Context, req gen.MoveListWorksRequestObject) (gen.MoveListWorksResponseObject, error) {
	if n := len(req.Body.WorkIds); n < 1 || n > 100 {
		return nil, invalid("workIds: 1 to 100 works", field("/workIds", "outOfRange"))
	}
	if err := h.deps.Userstate.MoveInList(ctx, callerOf(ctx).viewer, req.ID, req.Body.WorkIds, deref(req.Body.After)); err != nil {
		return nil, err
	}
	return gen.MoveListWorks204Response{}, nil
}

func (h *handlers) RemoveListWork(ctx context.Context, req gen.RemoveListWorkRequestObject) (gen.RemoveListWorkResponseObject, error) {
	if err := h.deps.Userstate.RemoveFromList(ctx, callerOf(ctx).viewer, req.ID, req.WorkID); err != nil {
		return nil, err
	}
	return gen.RemoveListWork204Response{}, nil
}
