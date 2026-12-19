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
		out.PreviewWorks = &items
	}
	if l.Smart == nil {
		sort := gen.ListSort(l.Sort)
		out.Sort = &sort
	} else {
		out.Kind = gen.ListKindSmart
		out.Smart = &gen.SmartListRules{Query: wireQuery(l.Smart.Query)}
		if len(l.Smart.Errors) > 0 {
			errs := problemFields("/smart/query", l.Smart.Errors)
			out.Smart.Errors = &errs
		}
	}
	return out
}

// savedQuery checks a request's rules and returns them as stored JSON.
func savedQuery(smart *gen.SmartListRulesInput) (*string, error) {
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

func (h *personalHandlers) ListLists(ctx context.Context, req gen.ListListsRequestObject) (gen.ListListsResponseObject, error) {
	ls, err := h.query.Lists(ctx, callerOf(ctx).viewer, deref(req.Params.Previews))
	if err != nil {
		return nil, err
	}
	return gen.ListLists200JSONResponse{Items: each(ls, listOf)}, nil
}

func (h *personalHandlers) CreateList(ctx context.Context, req gen.CreateListRequestObject) (gen.CreateListResponseObject, error) {
	v := callerOf(ctx).viewer
	saved, err := savedQuery(req.Body.Smart)
	if err != nil {
		return nil, err
	}
	listID, err := h.userstate.CreateList(ctx, v, req.Body.Name, saved)
	if err != nil {
		return nil, err
	}
	l, err := h.query.List(ctx, v, listID)
	if err != nil {
		return nil, err
	}
	return gen.CreateList201JSONResponse(listOf(l)), nil
}

func (h *personalHandlers) GetList(ctx context.Context, req gen.GetListRequestObject) (gen.GetListResponseObject, error) {
	l, err := h.query.List(ctx, callerOf(ctx).viewer, req.ID)
	if err != nil {
		return nil, err
	}
	return gen.GetList200JSONResponse(listOf(l)), nil
}

func (h *personalHandlers) UpdateList(ctx context.Context, req gen.UpdateListRequestObject) (gen.UpdateListResponseObject, error) {
	v := callerOf(ctx).viewer
	saved, err := savedQuery(req.Body.Smart)
	if err != nil {
		return nil, err
	}
	if req.Body.Name != nil || saved != nil || req.Body.Sort != nil {
		if err := h.userstate.UpdateList(ctx, v, req.ID, req.Body.Name, saved, (*userstate.ListSort)(req.Body.Sort)); err != nil {
			return nil, err
		}
	}
	l, err := h.query.List(ctx, v, req.ID)
	if err != nil {
		return nil, err
	}
	return gen.UpdateList200JSONResponse(listOf(l)), nil
}

func (h *personalHandlers) DeleteList(ctx context.Context, req gen.DeleteListRequestObject) (gen.DeleteListResponseObject, error) {
	if err := h.userstate.DeleteList(ctx, callerOf(ctx).viewer, req.ID); err != nil {
		return nil, err
	}
	return gen.DeleteList204Response{}, nil
}

func (h *personalHandlers) ListWorksInList(ctx context.Context, req gen.ListWorksInListRequestObject) (gen.ListWorksInListResponseObject, error) {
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
	page, err := h.query.ListWorks(ctx, callerOf(ctx).viewer, req.ID, kinds, sort, o)
	if err != nil {
		return nil, err
	}
	return gen.ListWorksInList200JSONResponse(workPage(page, o.Offset == 0)), nil
}

func (h *personalHandlers) AddWorkToList(ctx context.Context, req gen.AddWorkToListRequestObject) (gen.AddWorkToListResponseObject, error) {
	if err := h.userstate.AddToList(ctx, callerOf(ctx).viewer, req.ID, req.Body.WorkID); err != nil {
		return nil, err
	}
	return gen.AddWorkToList204Response{}, nil
}

func (h *personalHandlers) MoveWorksInList(ctx context.Context, req gen.MoveWorksInListRequestObject) (gen.MoveWorksInListResponseObject, error) {
	if n := len(req.Body.WorkIds); n < 1 || n > 100 {
		return nil, invalid("workIds: 1 to 100 works", field("/workIds", "outOfRange"))
	}
	if err := h.userstate.MoveInList(ctx, callerOf(ctx).viewer, req.ID, req.Body.WorkIds, deref(req.Body.AfterWorkID)); err != nil {
		return nil, err
	}
	return gen.MoveWorksInList204Response{}, nil
}

func (h *personalHandlers) RemoveWorkFromList(ctx context.Context, req gen.RemoveWorkFromListRequestObject) (gen.RemoveWorkFromListResponseObject, error) {
	if err := h.userstate.RemoveFromList(ctx, callerOf(ctx).viewer, req.ID, req.WorkID); err != nil {
		return nil, err
	}
	return gen.RemoveWorkFromList204Response{}, nil
}
