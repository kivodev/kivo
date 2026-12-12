package api

import (
	"context"

	"github.com/mmcdole/kivo/internal/api/internal/gen"
	"github.com/mmcdole/kivo/internal/userstate"
)

func (h *personalHandlers) UpdateWorkUserState(ctx context.Context, req gen.UpdateWorkUserStateRequestObject) (gen.UpdateWorkUserStateResponseObject, error) {
	c, err := parseUserStateChange(req.Body)
	if err != nil {
		return nil, err
	}
	v := callerOf(ctx).viewer
	if err := h.userstate.Update(ctx, v, req.ID, c); err != nil {
		return nil, err
	}
	st, err := h.query.Userstate(ctx, v, req.ID)
	if err != nil {
		return nil, err
	}
	return gen.UpdateWorkUserState200JSONResponse(userState(st)), nil
}

func (h *personalHandlers) RemoveFromContinue(ctx context.Context, req gen.RemoveFromContinueRequestObject) (gen.RemoveFromContinueResponseObject, error) {
	if err := h.userstate.RemoveFromContinue(ctx, callerOf(ctx).viewer, req.ID); err != nil {
		return nil, err
	}
	return gen.RemoveFromContinue204Response{}, nil
}

// parseUserStateChange reads a change to the user's state for a work. It
// can set played and an offline position. An offline position
// needs its position, time and version.
func parseUserStateChange(b *gen.UpdateWorkUserStateJSONRequestBody) (userstate.Change, error) {
	c := userstate.Change{Played: b.Played}
	if b.PositionMs == nil && b.PlayedAt == nil && b.VersionID == nil {
		return c, nil
	}
	var missing []gen.FieldError
	for _, f := range []struct {
		name string
		set  bool
	}{{"/positionMs", b.PositionMs != nil}, {"/playedAt", b.PlayedAt != nil}, {"/versionId", b.VersionID != nil}} {
		if !f.set {
			missing = append(missing, field(f.name, "required"))
		}
	}
	if len(missing) > 0 {
		return userstate.Change{}, invalid("an offline position needs positionMs, playedAt and versionId", missing...)
	}
	if *b.PositionMs < 0 {
		return userstate.Change{}, invalid("positionMs is negative", field("/positionMs", "outOfRange"))
	}
	c.Offline = &userstate.Offline{Version: *b.VersionID, Position: duration(*b.PositionMs), At: *b.PlayedAt}
	return c, nil
}
