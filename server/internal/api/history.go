package api

import (
	"context"

	"github.com/mmcdole/kivo/internal/api/internal/gen"
	"github.com/mmcdole/kivo/internal/query"
)

func (h *personalHandlers) ListCurrentUserPlaybackHistory(ctx context.Context, req gen.ListCurrentUserPlaybackHistoryRequestObject) (gen.ListCurrentUserPlaybackHistoryResponseObject, error) {
	pg, err := pagingOf(req.Params.After, req.Params.Limit)
	if err != nil {
		return nil, err
	}
	v := callerOf(ctx).viewer
	p, err := h.query.History(ctx, v, v.User(), query.Cursor(pg.after), pg.limit)
	if err != nil {
		return nil, err
	}
	return gen.ListCurrentUserPlaybackHistory200JSONResponse(playEventFeed(p)), nil
}

func (h *personalHandlers) ListPlaybackHistory(ctx context.Context, req gen.ListPlaybackHistoryRequestObject) (gen.ListPlaybackHistoryResponseObject, error) {
	pg, err := pagingOf(req.Params.After, req.Params.Limit)
	if err != nil {
		return nil, err
	}
	p, err := h.query.History(ctx, callerOf(ctx).viewer, deref(req.Params.UserID), query.Cursor(pg.after), pg.limit)
	if err != nil {
		return nil, err
	}
	return gen.ListPlaybackHistory200JSONResponse(playEventFeed(p)), nil
}

func playEventFeed(p query.Page[query.PlayEvent]) gen.PlaybackHistoryFeed {
	out := gen.PlaybackHistoryFeed{Items: []gen.PlaybackHistoryEntry{}, Next: opt(string(p.Next))}
	for _, e := range p.Items {
		out.Items = append(out.Items, gen.PlaybackHistoryEntry{
			ID: e.ID, Work: summary(e.Work), UserID: e.User, Username: e.Username,
			StartedAt: e.Started, PositionMs: ms(e.Position), Completed: e.Completed,
		})
	}
	return out
}
