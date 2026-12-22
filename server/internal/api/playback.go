package api

import (
	"bytes"
	"context"
	"errors"
	"io"
	"math/rand/v2"
	"net/http"
	"slices"
	"unicode/utf8"

	"github.com/mmcdole/kivo/internal/api/internal/gen"
	"github.com/mmcdole/kivo/internal/id"
	"github.com/mmcdole/kivo/internal/playback"
	"github.com/mmcdole/kivo/internal/query"
	"github.com/mmcdole/kivo/internal/users"
)

func (h *playbackHandlers) StartPlay(ctx context.Context, req gen.StartPlayRequestObject) (gen.StartPlayResponseObject, error) {
	r, err := parseStartRequest(req.Body, requestOf(ctx))
	if err != nil {
		return nil, err
	}
	c := callerOf(ctx)
	st, err := h.playback.Start(ctx, c.Caller, c.viewer, r)
	if err != nil {
		return nil, h.playbackError(ctx, c.viewer, err)
	}
	return gen.StartPlay201JSONResponse(playStarted(st)), nil
}

// playbackError adds the user's plays to a stream-limit refusal, so the
// client can offer to stop one.
func (h *playbackHandlers) playbackError(ctx context.Context, v users.Viewer, err error) error {
	limit, ok := errors.AsType[*playback.StreamLimitError](err)
	if !ok {
		return err
	}
	p, _ := problemFor(err)
	titles, _ := h.query.Titles(ctx, v, playWorkIDs(limit.Plays)) // best effort, on an error path
	for _, pl := range limit.Plays {
		p.plays = append(p.plays, gen.ActivePlaySummary{
			ID: pl.ID, WorkID: pl.Work, Title: titles[pl.Work], ClientName: opt(pl.Client), StartedAt: pl.Started.UTC(),
		})
	}
	return p
}

// playWorkIDs returns one work ID per play, including repeats.
func playWorkIDs(plays []playback.Play) []id.ID {
	out := make([]id.ID, len(plays))
	for i, pl := range plays {
		out[i] = pl.Work
	}
	return out
}

func (h *playbackHandlers) ListActivePlays(ctx context.Context, _ gen.ListActivePlaysRequestObject) (gen.ListActivePlaysResponseObject, error) {
	plays := h.playback.Plays()
	byWork, err := h.playSummaries(ctx, plays)
	if err != nil {
		return nil, err
	}
	items := []gen.ActivePlay{}
	for _, pl := range plays {
		items = append(items, playInfo(pl, byWork[pl.Work]))
	}
	return gen.ListActivePlays200JSONResponse(gen.ActivePlays{Items: items}), nil
}

// playSummaries reads the summaries of the played works that the admin may
// see.
func (h *playbackHandlers) playSummaries(ctx context.Context, plays []playback.Play) (map[id.ID]query.WorkSummary, error) {
	ws := slices.Compact(slices.SortedFunc(slices.Values(playWorkIDs(plays)), func(a, b id.ID) int { return bytes.Compare(a[:], b[:]) }))
	found, err := h.query.Summaries(ctx, callerOf(ctx).viewer, ws)
	if err != nil {
		return nil, err
	}
	out := make(map[id.ID]query.WorkSummary, len(found))
	for _, c := range found {
		out[c.ID] = c
	}
	return out, nil
}

// SendPlayHeartbeat is the play's heartbeat. It reports the position, which also
// keeps the play alive.
func (h *playbackHandlers) SendPlayHeartbeat(ctx context.Context, req gen.SendPlayHeartbeatRequestObject) (gen.SendPlayHeartbeatResponseObject, error) {
	b := req.Body
	sub, err := parseSubtitleChoice(b.SubtitleTrackID)
	if err != nil {
		return nil, err
	}
	hb := playback.Heartbeat{
		Position: duration(b.PositionMs), State: playback.PlayState(b.State), Subtitle: sub, Audio: b.AudioTrackID, SaveForSeries: deref(b.SaveForSeries),
		SeekToFirstFrame: duration(deref(b.SeekToFirstFrameMs)), Bandwidth: int(deref(b.BandwidthBps)),
	}
	if err := h.playback.Heartbeat(ctx, callerOf(ctx).Caller, req.ID, hb); err != nil {
		return nil, err
	}
	return gen.SendPlayHeartbeat204Response{}, nil
}

// StopPlay stops a play, with a message of at most 500 characters for its
// viewer.
func (h *playbackHandlers) StopPlay(ctx context.Context, req gen.StopPlayRequestObject) (gen.StopPlayResponseObject, error) {
	b := req.Body
	if utf8.RuneCountInString(deref(b.Message)) > 500 {
		return nil, invalid("message: at most 500 characters", field("/message", "tooLarge"))
	}
	c := callerOf(ctx)
	failure, err := stopFailure(b, c)
	if err != nil {
		return nil, err
	}
	r := playback.StopRequest{Message: deref(b.Message), Failure: failure}
	if b.PositionMs != nil {
		r.Position = ptr(duration(*b.PositionMs))
	}
	if err := h.playback.Stop(ctx, c.Caller, c.viewer, req.ID, r); err != nil {
		return nil, err
	}
	return gen.StopPlay204Response{}, nil
}

// stopFailure is the failure a stop reports, if it has a code. Only the
// play's own player reports one, with the position it failed at: not the
// Cast receiver, whose failures are its sender's to report, and not an
// admin stopping someone else's play, which the service refuses.
func stopFailure(b *gen.StopPlayJSONRequestBody, c caller) (*playback.FailReport, error) {
	if b.Code == nil {
		if b.Detail != nil {
			return nil, invalid("detail goes with a code", field("/code", "required"))
		}
		return nil, nil
	}
	if !c.CastToken.IsZero() {
		return nil, problem{status: http.StatusForbidden, code: codeForbidden, detail: "only the play's owner reports its failure"}
	}
	if b.PositionMs == nil {
		return nil, invalid("a code needs the position playback failed at", field("/positionMs", "required"))
	}
	f, err := failReport(*b.PositionMs, *b.Code, b.Detail)
	if err != nil {
		return nil, err
	}
	return &f, nil
}

// failReport is what a player says failed, with a detail of at most 1000
// characters.
func failReport(positionMs int, code gen.PlayerErrorCode, detail *string) (playback.FailReport, error) {
	if utf8.RuneCountInString(deref(detail)) > 1000 {
		return playback.FailReport{}, invalid("detail: at most 1000 characters", field("/detail", "tooLarge"))
	}
	return playback.FailReport{Position: duration(positionMs), Code: string(code), Detail: deref(detail)}, nil
}

func (h *playbackHandlers) RetryPlayWithTranscoding(ctx context.Context, req gen.RetryPlayWithTranscodingRequestObject) (gen.RetryPlayWithTranscodingResponseObject, error) {
	c := callerOf(ctx)
	b := req.Body
	failed, err := failReport(b.PositionMs, b.Code, b.Detail)
	if err != nil {
		return nil, err
	}
	st, err := h.playback.Fallback(ctx, c.Caller, c.viewer, req.ID, failed)
	if err != nil {
		return nil, h.playbackError(ctx, c.viewer, err)
	}
	return gen.RetryPlayWithTranscoding201JSONResponse(playStarted(st)), nil
}

// maxBandwidthTest is the most a bandwidth test sends. That is a few
// seconds at the rates where remote quality matters.
const maxBandwidthTest = 10_000_000

// GetBandwidthTest sends bytes for a remote client to time its download
// rate. A local client needs no measurement.
func (h *playbackHandlers) GetBandwidthTest(ctx context.Context, req gen.GetBandwidthTestRequestObject) (gen.GetBandwidthTestResponseObject, error) {
	size := req.Params.Size
	if size < 1 || size > maxBandwidthTest {
		return nil, invalid("size is out of range", field("size", "outOfRange"))
	}
	if h.settings.Get().IsLocal(requestOf(ctx).ip) {
		return gen.GetBandwidthTest204Response{}, nil
	}
	// Random bytes, so nothing on the way can compress them.
	var seed [32]byte
	body := io.LimitReader(rand.NewChaCha8(seed), int64(size))
	return gen.GetBandwidthTest200ApplicationOctetStreamResponse{Body: body, ContentLength: int64(size)}, nil
}

// parseStartRequest is a request to play a work, from the client that
// sent req.
func parseStartRequest(b *gen.StartPlayJSONRequestBody, req *request) (playback.StartRequest, error) {
	r := playback.StartRequest{
		Work: b.WorkID, Version: deref(b.VersionID), AudioTrack: b.AudioTrackID, Caps: parseCapabilities(b.Capabilities),
		SaveForSeries: deref(b.SaveForSeries), Settings: parseSettings(b.Settings), DialogueBoost: deref(b.DialogueBoost), Device: req.device, ClientIP: req.ip,
	}
	var err error
	if r.SubtitleTrack, err = parseSubtitleChoice(b.SubtitleTrackID); err != nil {
		return playback.StartRequest{}, err
	}
	if b.PositionMs != nil {
		r.Position = ptr(duration(*b.PositionMs))
	}
	var local, remote *gen.QualityRequest
	if s := b.Settings; s != nil {
		local, remote = s.LocalQuality, s.RemoteQuality
	}
	if r.Quality, err = parseQuality(local, "/settings/localQuality"); err != nil {
		return playback.StartRequest{}, err
	}
	if remote != nil {
		q, err := parseQuality(remote, "/settings/remoteQuality")
		if err != nil {
			return playback.StartRequest{}, err
		}
		r.RemoteQuality = &q
	}
	return r, nil
}

// parseQuality reads a quality the user picked. An absent quality means
// auto.
func parseQuality(q *gen.QualityRequest, at string) (playback.Quality, error) {
	switch {
	case q == nil:
		return playback.Quality{}, nil
	case q.Mode == gen.QualityModeLimit:
		if q.MaxBitrateBps == nil || *q.MaxBitrateBps <= 0 {
			return playback.Quality{}, invalid("a limit needs maxBitrateBps", field(at+"/maxBitrateBps", "required"))
		}
		return playback.Quality{Mode: playback.QualityLimit, MaxBitrate: int(*q.MaxBitrateBps)}, nil
	case q.Mode == gen.QualityModeOriginal:
		return playback.Quality{Mode: playback.QualityOriginal}, nil
	}
	return playback.Quality{Mode: playback.QualityAuto, Bandwidth: int(deref(q.BandwidthBps))}, nil
}
