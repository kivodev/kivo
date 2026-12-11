package api

import (
	"context"
	"slices"
	"time"

	"github.com/mmcdole/kivo/internal/api/internal/gen"
	"github.com/mmcdole/kivo/internal/catalog"
	"github.com/mmcdole/kivo/internal/id"
	"github.com/mmcdole/kivo/internal/query"
	"github.com/mmcdole/kivo/internal/scan"
	"github.com/mmcdole/kivo/internal/tasks"
	"github.com/mmcdole/kivo/internal/users"
)

// libraries lists the libraries the caller sees, each with its count of
// visible items. For admins, each library also has its folders, settings,
// unmatched works and scan status.
func (h *libraryHandlers) libraries(ctx context.Context, v users.Viewer) ([]gen.Library, error) {
	return h.librariesOf(ctx, v, nil)
}

// visibleLibrary returns one library the caller sees. A library the caller
// can't see is not found.
func (h *libraryHandlers) visibleLibrary(ctx context.Context, v users.Viewer, lib id.ID) (gen.Library, error) {
	libs, err := h.librariesOf(ctx, v, &lib)
	if err != nil {
		return gen.Library{}, err
	}
	if len(libs) == 0 {
		return gen.Library{}, errNotFound
	}
	return libs[0], nil
}

// librariesOf is libraries limited to one library when only is set.
func (h *libraryHandlers) librariesOf(ctx context.Context, v users.Viewer, only *id.ID) ([]gen.Library, error) {
	other := func(lib id.ID) bool { return only != nil && lib != *only }
	if !v.Admin() {
		libs, err := h.query.Libraries(ctx, v)
		if err != nil {
			return nil, err
		}
		libs = slices.DeleteFunc(libs, func(l query.Library) bool { return other(l.ID) })
		return each(libs, library), nil
	}
	libs, err := h.query.AdminLibraries(ctx, v)
	if err != nil {
		return nil, err
	}
	libs = slices.DeleteFunc(libs, func(l query.AdminLibrary) bool { return other(l.ID) })
	scans, asked, now := h.tasks.Items(scan.TaskScanLibraries), h.tasks.Asked(scan.TaskScanLibraries), time.Now()
	out := make([]gen.Library, len(libs))
	for i, l := range libs {
		out[i] = adminLibrary(l, libraryScanStatus(l, scans, asked, now))
	}
	return out, nil
}

func (h *libraryHandlers) ListLibraries(ctx context.Context, _ gen.ListLibrariesRequestObject) (gen.ListLibrariesResponseObject, error) {
	all, err := h.libraries(ctx, callerOf(ctx).viewer)
	if err != nil {
		return nil, err
	}
	return gen.ListLibraries200JSONResponse{Items: all}, nil
}

func (h *libraryHandlers) GetLibrary(ctx context.Context, req gen.GetLibraryRequestObject) (gen.GetLibraryResponseObject, error) {
	l, err := h.visibleLibrary(ctx, callerOf(ctx).viewer, req.ID)
	if err != nil {
		return nil, err
	}
	return gen.GetLibrary200JSONResponse(l), nil
}

// ListLibraryCollections is a page of a library's collections.
func (h *libraryHandlers) ListLibraryCollections(ctx context.Context, req gen.ListLibraryCollectionsRequestObject) (gen.ListLibraryCollectionsResponseObject, error) {
	g, err := libraryGrid(ctx, req.ID, req.Params.Offset, req.Params.Limit, h.query.Collections)
	if err != nil {
		return nil, err
	}
	return gen.ListLibraryCollections200JSONResponse{Items: each(g.Items, collectionSummary), Total: g.Total, Letters: letterStarts(g.Letters)}, nil
}

// ListLibraryAuthors is a page of an audiobooks library's authors.
func (h *libraryHandlers) ListLibraryAuthors(ctx context.Context, req gen.ListLibraryAuthorsRequestObject) (gen.ListLibraryAuthorsResponseObject, error) {
	g, err := libraryGrid(ctx, req.ID, req.Params.Offset, req.Params.Limit, h.query.Authors)
	if err != nil {
		return nil, err
	}
	return gen.ListLibraryAuthors200JSONResponse{Items: each(g.Items, authorSummary), Total: g.Total, Letters: letterStarts(g.Letters)}, nil
}

// ListLibraryBookSeries is a page of an audiobooks library's book series.
func (h *libraryHandlers) ListLibraryBookSeries(ctx context.Context, req gen.ListLibraryBookSeriesRequestObject) (gen.ListLibraryBookSeriesResponseObject, error) {
	g, err := libraryGrid(ctx, req.ID, req.Params.Offset, req.Params.Limit, h.query.BookSeriesList)
	if err != nil {
		return nil, err
	}
	return gen.ListLibraryBookSeries200JSONResponse{Items: each(g.Items, seriesSummary), Total: g.Total, Letters: letterStarts(g.Letters)}, nil
}

// libraryGrid reads a grid request's paging and lists that page of a
// library's grid with list.
func libraryGrid[T any](ctx context.Context, lib id.ID, offset, limit *int,
	list func(context.Context, users.Viewer, id.ID, query.GridOptions) (query.GridPage[T], error)) (query.GridPage[T], error) {
	o, err := gridOptionsOf(offset, limit)
	if err != nil {
		return query.GridPage[T]{}, err
	}
	return list(ctx, callerOf(ctx).viewer, lib, o)
}

func (h *libraryHandlers) CreateLibrary(ctx context.Context, req gen.CreateLibraryRequestObject) (gen.CreateLibraryResponseObject, error) {
	b := req.Body
	in := catalog.NewLibrary(catalog.LibraryKind(b.Kind), catalog.LibraryChange{
		Name: &b.Name, Folders: &b.Folders, UseLocalMetadata: b.UseLocalMetadata, Previews: parseSchedule(b.Previews), Markers: parseSchedule(b.Markers),
		Subtitles: parseSchedule(b.Subtitles), RefreshDays: (*int)(b.RefreshDays), MetadataLanguage: b.MetadataLanguage, ContentRatingCountry: b.ContentRatingCountry,
	})
	lib, err := h.scan.AddLibrary(ctx, in)
	if err != nil {
		return nil, err
	}
	l, err := h.visibleLibrary(ctx, callerOf(ctx).viewer, lib)
	if err != nil {
		return nil, err
	}
	return gen.CreateLibrary201JSONResponse(l), nil
}

func (h *libraryHandlers) UpdateLibrary(ctx context.Context, req gen.UpdateLibraryRequestObject) (gen.UpdateLibraryResponseObject, error) {
	b := req.Body
	ch := catalog.LibraryChange{
		Name: b.Name, Folders: b.Folders, UseLocalMetadata: b.UseLocalMetadata, Previews: parseSchedule(b.Previews), Markers: parseSchedule(b.Markers),
		Subtitles: parseSchedule(b.Subtitles), RefreshDays: (*int)(b.RefreshDays), MetadataLanguage: b.MetadataLanguage, ContentRatingCountry: b.ContentRatingCountry,
	}
	if err := h.scan.EditLibrary(ctx, req.ID, ch); err != nil {
		return nil, err
	}
	l, err := h.visibleLibrary(ctx, callerOf(ctx).viewer, req.ID)
	if err != nil {
		return nil, err
	}
	return gen.UpdateLibrary200JSONResponse(l), nil
}

func (h *libraryHandlers) DeleteLibrary(ctx context.Context, req gen.DeleteLibraryRequestObject) (gen.DeleteLibraryResponseObject, error) {
	if err := h.scan.DeleteLibrary(ctx, req.ID); err != nil {
		return nil, err
	}
	return gen.DeleteLibrary202JSONResponse{}, nil
}

func (h *libraryHandlers) ScanLibrary(ctx context.Context, req gen.ScanLibraryRequestObject) (gen.ScanLibraryResponseObject, error) {
	full := req.Body != nil && deref(req.Body.Full)
	if err := h.scan.ScanLibrary(ctx, req.ID, full); err != nil {
		return nil, err
	}
	return gen.ScanLibrary202JSONResponse{}, nil
}

func (h *libraryHandlers) StopLibraryScan(ctx context.Context, req gen.StopLibraryScanRequestObject) (gen.StopLibraryScanResponseObject, error) {
	if _, err := h.visibleLibrary(ctx, callerOf(ctx).viewer, req.ID); err != nil {
		return nil, err
	}
	if err := h.tasks.Stop(ctx, scan.TaskScanLibraries, req.ID); err != nil {
		return nil, err
	}
	return gen.StopLibraryScan204Response{}, nil
}

func (h *libraryHandlers) RefreshLibraryMetadata(ctx context.Context, req gen.RefreshLibraryMetadataRequestObject) (gen.RefreshLibraryMetadataResponseObject, error) {
	n, err := h.identify.RefreshLibrary(ctx, req.ID)
	if err != nil {
		return nil, err
	}
	return gen.RefreshLibraryMetadata202JSONResponse{Queued: &n}, nil
}

// library is a library as a viewer sees it.
func library(l query.Library) gen.Library {
	return gen.Library{ID: l.ID, Name: l.Name, Kind: gen.LibraryKind(l.Kind), WorkCount: l.Items, Pinned: l.Pinned}
}

// adminLibrary is a library as an admin manages it, including what its
// scan is doing.
func adminLibrary(l query.AdminLibrary, status gen.LibraryScanStatus) gen.Library {
	out := library(l.Library)
	folders := make([]gen.LibraryFolder, len(l.Folders))
	for i, f := range l.Folders {
		folders[i] = gen.LibraryFolder{ID: f.ID, Path: f.Path, Reachable: f.Reachable, LastScanAt: optTime(f.LastScan)}
	}
	out.Folders = &folders
	out.UseLocalMetadata = &l.UseLocalMetadata
	out.Previews = ptr(schedule(l.Previews))
	out.Markers = ptr(schedule(l.Markers))
	out.Subtitles = ptr(schedule(l.Subtitles))
	out.RefreshDays = ptr(gen.RefreshDays(l.RefreshDays))
	out.MetadataLanguage, out.ContentRatingCountry = opt(l.MetadataLanguage), opt(l.ContentRatingCountry)
	out.UnmatchedCount = ptr(l.Unmatched)
	out.Scan = &status
	return out
}

func schedule(p catalog.Schedule) gen.ProcessingSchedule {
	if p == catalog.NightlyAndAdded {
		return gen.ProcessingScheduleNightlyAndAdded
	}
	return gen.ProcessingSchedule(p)
}

// parseSchedule converts a schedule to catalog's terms. Catalog checks
// it. A nil schedule means none was asked for.
func parseSchedule(p *gen.ProcessingSchedule) *catalog.Schedule {
	if p == nil {
		return nil
	}
	s := catalog.Schedule(*p)
	if *p == gen.ProcessingScheduleNightlyAndAdded {
		s = catalog.NightlyAndAdded
	}
	return &s
}

// libraryScanStatus builds a library's scan status from the scans in
// flight and the scans asked for. It reports the step the scan is on, how
// far it has got, and the time left in the step at the rate so far
// ("Reading files · 1,240 of 3,100 · about 4 minutes left"). A scan that
// was asked for counts as scanning before it starts.
func libraryScanStatus(l query.AdminLibrary, scans []tasks.Item, asked []id.ID, now time.Time) gen.LibraryScanStatus {
	s := gen.LibraryScanStatus{LibraryID: l.ID, State: gen.LibraryScanStateIdle}
	for _, f := range l.Folders {
		if !f.Reachable {
			s.State = gen.LibraryScanStateUnreachable
		}
	}
	if slices.Contains(asked, l.ID) {
		s.State = gen.LibraryScanStateScanning
	}
	for _, it := range scans {
		if it.ID != l.ID {
			continue
		}
		s.State = gen.LibraryScanStateScanning
		if it.Step == "" {
			break
		}
		p := &gen.ScanProgress{Step: gen.ScanStep(it.Step), Done: it.Done, Total: it.Total}
		if it.Done > 0 {
			per := now.Sub(it.Since) / time.Duration(it.Done)
			p.RemainingMs = ptr(int((per * time.Duration(it.Total-it.Done)).Milliseconds()))
		}
		s.Progress = p
	}
	return s
}

// authorSummary is a person on an audiobooks library's "Authors" tab. Its
// WorkCount counts the books in the library that the person wrote.
func authorSummary(a query.Author) gen.PersonSummary {
	return gen.PersonSummary{ID: a.ID, Name: a.Name, Photo: imageRef(a.Photo), Role: catalog.RoleAuthor, WorkCount: a.Books}
}

// seriesSummary is a series on an audiobooks library's "Series" tab, with
// its first book's cover.
func seriesSummary(s query.BookSeriesSummary) gen.BookSeriesSummary {
	return gen.BookSeriesSummary{ID: s.ID, Name: s.Name, BookCount: s.Books, Cover: imageRef(s.Images.Poster)}
}
