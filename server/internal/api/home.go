package api

import (
	"context"

	"github.com/mmcdole/kivo/internal/api/internal/gen"
	"github.com/mmcdole/kivo/internal/query"
	"github.com/mmcdole/kivo/internal/userstate"
)

func (h *personalHandlers) GetHome(ctx context.Context, req gen.GetHomeRequestObject) (gen.GetHomeResponseObject, error) {
	var kinds []query.RowKind
	if req.Params.Kind != nil {
		for _, k := range *req.Params.Kind {
			if !k.Valid() {
				return nil, invalid("unknown kind", field("kind", "invalid"))
			}
			kinds = append(kinds, query.RowKind(k))
		}
	}
	rows, allHidden, err := h.query.Home(ctx, callerOf(ctx).viewer, kinds...)
	if err != nil {
		return nil, err
	}
	out := gen.Home{Rows: each(rows, homeRow)}
	if allHidden {
		out.AllHidden = ptr(true)
	}
	return gen.GetHome200JSONResponse(out), nil
}

// homeRow converts a Home row.
func homeRow(r query.HomeRow) gen.HomeRow {
	return gen.HomeRow{ID: r.ID, Kind: gen.HomeRowKind(r.Kind), Items: summaries(r.Items), Library: libraryRef(r.Library), List: listRef(r.List)}
}

// listRef is a row's list, for a list's row.
func listRef(l query.ListRef) *gen.ListRef {
	if l.ID.IsZero() {
		return nil
	}
	kind := gen.ListKindManual
	if l.Smart {
		kind = gen.ListKindSmart
	}
	return &gen.ListRef{ID: l.ID, Name: l.Name, Kind: kind}
}

// libraryRef is a row's library, for a Recently Added row.
func libraryRef(l query.Library) *gen.LibraryRef {
	if l.ID.IsZero() {
		return nil
	}
	return &gen.LibraryRef{ID: l.ID, Name: l.Name, Kind: gen.LibraryKind(l.Kind)}
}

func (h *personalHandlers) GetHomeLayout(ctx context.Context, _ gen.GetHomeLayoutRequestObject) (gen.GetHomeLayoutResponseObject, error) {
	rows, err := h.homeRowInfos(ctx)
	if err != nil {
		return nil, err
	}
	return gen.GetHomeLayout200JSONResponse(rows), nil
}

func (h *personalHandlers) UpdateHomeLayout(ctx context.Context, req gen.UpdateHomeLayoutRequestObject) (gen.UpdateHomeLayoutResponseObject, error) {
	v := callerOf(ctx).viewer
	changes := make([]userstate.HomeRow, len(req.Body.Items))
	for i, c := range req.Body.Items {
		changes[i] = userstate.HomeRow{ID: c.RowID, Shown: c.Shown}
	}
	if err := h.userstate.SetHomeRows(ctx, v, changes); err != nil {
		return nil, err
	}
	infos, err := h.homeRowInfos(ctx)
	if err != nil {
		return nil, err
	}
	return gen.UpdateHomeLayout200JSONResponse(infos), nil
}

func (h *personalHandlers) ResetHomeLayout(ctx context.Context, _ gen.ResetHomeLayoutRequestObject) (gen.ResetHomeLayoutResponseObject, error) {
	v := callerOf(ctx).viewer
	if err := h.userstate.ResetHomeRows(ctx, v); err != nil {
		return nil, err
	}
	infos, err := h.homeRowInfos(ctx)
	if err != nil {
		return nil, err
	}
	return gen.ResetHomeLayout200JSONResponse(infos), nil
}

// homeRowInfos reads the caller's Home layout.
func (h *personalHandlers) homeRowInfos(ctx context.Context) (gen.HomeLayout, error) {
	rows, err := h.query.HomeRows(ctx, callerOf(ctx).viewer)
	if err != nil {
		return gen.HomeLayout{}, err
	}
	return gen.HomeLayout{Items: each(rows, homeRowInfo)}, nil
}

// homeRowInfo converts a row of the layout.
func homeRowInfo(r query.HomeRowInfo) gen.HomeLayoutRow {
	return gen.HomeLayoutRow{ID: r.ID, Kind: gen.HomeRowKind(r.Kind), Shown: r.Shown, Library: libraryRef(r.Library), List: listRef(r.List), Broken: opt(r.Broken())}
}
