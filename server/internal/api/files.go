package api

import (
	"context"

	"github.com/mmcdole/kivo/internal/api/internal/gen"
	"github.com/mmcdole/kivo/internal/catalog"
	"github.com/mmcdole/kivo/internal/query"
	"github.com/mmcdole/kivo/internal/subtitles"
)

// ListWorkFiles lists "Show files", which is every part of every version
// of a work. The list is not paged.
func (h *catalogHandlers) ListWorkFiles(ctx context.Context, req gen.ListWorkFilesRequestObject) (gen.ListWorkFilesResponseObject, error) {
	files, err := h.query.WorkFiles(ctx, callerOf(ctx).viewer, req.ID)
	if err != nil {
		return nil, err
	}
	return gen.ListWorkFiles200JSONResponse(gen.MediaFileList{Items: each(files, mediaFile)}), nil
}

// ListMissingFiles is the "Missing files" list, newest missing first.
func (h *catalogHandlers) ListMissingFiles(ctx context.Context, req gen.ListMissingFilesRequestObject) (gen.ListMissingFilesResponseObject, error) {
	p := req.Params
	pg, err := pagingOf(p.After, p.Limit)
	if err != nil {
		return nil, err
	}
	page, err := h.query.MissingFiles(ctx, callerOf(ctx).viewer, deref(p.LibraryID), query.Cursor(pg.after), pg.limit)
	if err != nil {
		return nil, err
	}
	out := gen.MediaFileFeed{Items: make([]gen.MediaFile, len(page.Items)), Next: opt(string(page.Next)), Total: pg.total(page.Total)}
	for i, f := range page.Items {
		out.Items[i] = mediaFile(f)
	}
	return gen.ListMissingFiles200JSONResponse(out), nil
}

func (h *catalogHandlers) ForgetMissingFile(ctx context.Context, req gen.ForgetMissingFileRequestObject) (gen.ForgetMissingFileResponseObject, error) {
	if err := h.catalog.DeleteMissing(ctx, req.ID); err != nil {
		return nil, err
	}
	return gen.ForgetMissingFile204Response{}, nil
}

func (h *catalogHandlers) ForgetMissingFiles(ctx context.Context, req gen.ForgetMissingFilesRequestObject) (gen.ForgetMissingFilesResponseObject, error) {
	if err := h.catalog.DeleteAllMissing(ctx, deref(req.Params.LibraryID)); err != nil {
		return nil, err
	}
	return gen.ForgetMissingFiles204Response{}, nil
}

func (h *catalogHandlers) SearchFileSubtitles(ctx context.Context, req gen.SearchFileSubtitlesRequestObject) (gen.SearchFileSubtitlesResponseObject, error) {
	q := subtitles.SubtitleSearch{Languages: deref(req.Params.Language)}
	cs, err := h.subtitles.SearchSubtitles(ctx, callerOf(ctx).viewer, req.ID, q)
	if err != nil {
		return nil, err
	}
	items := make([]gen.SubtitleResult, len(cs))
	for i, c := range cs {
		items[i] = gen.SubtitleResult{
			ID: c.ID, Language: c.Language, Release: opt(c.Release), Downloads: c.Downloads,
			HashMatch: c.HashMatch, Forced: c.Forced, HearingImpaired: c.HearingImpaired,
		}
	}
	return gen.SearchFileSubtitles200JSONResponse(gen.SubtitleResultList{Items: items}), nil
}

func (h *catalogHandlers) AddFileSubtitle(ctx context.Context, req gen.AddFileSubtitleRequestObject) (gen.AddFileSubtitleResponseObject, error) {
	d, err := h.subtitles.DownloadSubtitle(ctx, callerOf(ctx).viewer, req.ID, req.Body.ResultID)
	if err != nil {
		return nil, err
	}
	return gen.AddFileSubtitle200JSONResponse(named([]gen.Track{subtitleFileTrack(d.Track)})[0]), nil
}

// mediaFile is a file on the wire, for "Show files" and "Missing files".
func mediaFile(f query.File) gen.MediaFile {
	out := gen.MediaFile{
		ID: f.ID, LibraryID: f.Library, Path: f.Path, SizeBytes: f.Size, Status: gen.MediaFileStatus(catalog.FilePresent),
		Container: opt(f.Container), DurationMs: opt(ms(f.Duration)), BitrateBps: opt(int64(f.Bitrate)),
		VersionID: opt(f.Version), Title: opt(f.Title), WorkID: opt(f.Work),
		Tracks: named(append(each(f.Tracks, catalogTrack), each(f.SubtitleFiles, subtitleFileTrack)...)),
	}
	if !f.Version.IsZero() {
		out.Part = ptr(f.Part)
	}
	if !f.Gone.IsZero() {
		out.Status, out.MissingSince = gen.MediaFileStatusMissing, &f.Gone
	}
	return out
}
