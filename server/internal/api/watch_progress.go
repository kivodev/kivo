package api

import (
	"context"

	"github.com/mmcdole/kivo/internal/api/internal/gen"
	"github.com/mmcdole/kivo/internal/userstate"
)

func (h *personalHandlers) SetPlayed(ctx context.Context, req gen.SetPlayedRequestObject) (gen.SetPlayedResponseObject, error) {
	if req.Body.Played == nil {
		return nil, invalid("played is required", field("/played", "required"))
	}
	v := callerOf(ctx).viewer
	if err := h.userstate.SetPlayed(ctx, v, req.ID, *req.Body.Played); err != nil {
		return nil, err
	}
	st, err := h.query.Userstate(ctx, v, req.ID)
	if err != nil {
		return nil, err
	}
	return gen.SetPlayed200JSONResponse(userState(st)), nil
}

func (h *personalHandlers) ReportOfflineProgress(ctx context.Context, req gen.ReportOfflineProgressRequestObject) (gen.ReportOfflineProgressResponseObject, error) {
	b := req.Body
	var missing []gen.FieldError
	if b.PositionMs == nil {
		missing = append(missing, field("/positionMs", "required"))
	}
	if b.PlayedAt.IsZero() {
		missing = append(missing, field("/playedAt", "required"))
	}
	if b.VersionID.IsZero() {
		missing = append(missing, field("/versionId", "required"))
	}
	if len(missing) > 0 {
		return nil, invalid("an offline position needs positionMs, playedAt and versionId", missing...)
	}
	if *b.PositionMs < 0 {
		return nil, invalid("positionMs is negative", field("/positionMs", "outOfRange"))
	}
	v := callerOf(ctx).viewer
	report := userstate.Offline{
		Version: b.VersionID, Position: duration(*b.PositionMs), At: b.PlayedAt,
		BaseRevision: req.Params.BaseRevision, Play: deref(req.Params.PlayID),
	}
	saved, err := h.userstate.ReportOffline(ctx, v, req.ID, report)
	if err != nil {
		return nil, err
	}
	return gen.ReportOfflineProgress200JSONResponse(progressSnapshot(saved)), nil
}

func (h *personalHandlers) DismissResumeItem(ctx context.Context, req gen.DismissResumeItemRequestObject) (gen.DismissResumeItemResponseObject, error) {
	if err := h.userstate.RemoveFromContinue(ctx, callerOf(ctx).viewer, req.ID); err != nil {
		return nil, err
	}
	return gen.DismissResumeItem204Response{}, nil
}

func progressSnapshot(s userstate.Snapshot) gen.WorkUserState {
	return gen.WorkUserState{Played: s.Played, PositionMs: opt(int(s.PositionMs)), VersionID: opt(s.Version), ProgressRevision: &s.Revision, LastPlayedAt: optTime(s.LastPlayed)}
}
