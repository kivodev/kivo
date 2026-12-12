package api

import (
	"bytes"
	"context"
	"io"
	"net/http"
	"os"
	"strconv"
	"time"

	"github.com/mmcdole/kivo/internal/downloads"
	"github.com/mmcdole/kivo/internal/id"
	"github.com/mmcdole/kivo/internal/mediaplan"
	"github.com/mmcdole/kivo/internal/playback"
)

// The media routes' URLs are relative to the API root (/api/v1/) and take
// the form <owner>/<id>/<kind>/<name>. The owner is a play or a download,
// and the kind is files, hls, subtitles or previews.
const (
	playMedia     = "plays"
	downloadMedia = "downloads"
)

// mediaURL is a media URL relative to the API root.
func mediaURL(owner string, id id.ID, kind, name string) string {
	return owner + "/" + id.String() + "/" + kind + "/" + name
}

// Playback checks the play ID and its owner's current grants. Downloads
// also require the signed-in viewer who requested the download.
func (s *Server) registerMedia(plays *playback.Service, offline *downloads.Service) {
	s.mux.HandleFunc("GET /api/v1/plays/{id}/hls/{name}", s.serveNamed("no-cache", plays.HLS))
	s.mux.HandleFunc("GET /api/v1/plays/{id}/files/{part}", s.servePart(plays.File))
	s.mux.HandleFunc("GET /api/v1/plays/{id}/subtitles/{name}", s.serveNamed(noStore, plays.Subtitle))
	s.mux.HandleFunc("GET /api/v1/plays/{id}/previews/{name}", s.serveNamed("private, no-cache", plays.Preview))

	file := func(ctx context.Context, download id.ID, part int) (mediaplan.Media, error) {
		return offline.File(ctx, callerOf(ctx).viewer, download, part)
	}
	subtitle := func(ctx context.Context, download id.ID, name string) (mediaplan.Media, error) {
		return offline.Subtitle(ctx, callerOf(ctx).viewer, download, name)
	}
	s.mux.HandleFunc("GET /api/v1/downloads/{id}/files/{part}", s.servePart(file))
	s.mux.HandleFunc("GET /api/v1/downloads/{id}/subtitles/{name}", s.serveNamed(noStore, subtitle))
}

func (s *Server) servePart(get func(context.Context, id.ID, int) (mediaplan.Media, error)) http.HandlerFunc {
	return s.serveMedia(noStore, func(r *http.Request, owner id.ID) (mediaplan.Media, error) {
		part, err := strconv.Atoi(r.PathValue("part"))
		if err != nil || part < 0 {
			return mediaplan.Media{}, errNotFound
		}
		return get(r.Context(), owner, part)
	})
}

func (s *Server) serveNamed(cache string, get func(context.Context, id.ID, string) (mediaplan.Media, error)) http.HandlerFunc {
	return s.serveMedia(cache, func(r *http.Request, owner id.ID) (mediaplan.Media, error) {
		return get(r.Context(), owner, r.PathValue("name"))
	})
}

func (s *Server) serveMedia(cache string, get func(*http.Request, id.ID) (mediaplan.Media, error)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		owner, err := id.Parse(r.PathValue("id"))
		if err != nil {
			s.writeProblem(w, r, errNotFound)
			return
		}
		m, err := get(r, owner)
		if err != nil {
			s.writeError(w, r, err)
			return
		}
		s.serveContent(w, r, m, cache)
	}
}

// noStore keeps play and download media out of the browser cache. They're
// never fetched again, and caching them would evict fonts and artwork.
const noStore = "private, no-store, no-transform"

// serveContent serves either a file or bytes made for the request. A file
// is served with range requests and never cached. Made bytes are cached as
// cache says.
func (s *Server) serveContent(w http.ResponseWriter, r *http.Request, m mediaplan.Media, cache string) {
	if m.Path == "" {
		w.Header().Set("Content-Type", m.Type)
		w.Header().Set("Cache-Control", cache)
		http.ServeContent(w, r, "", time.Time{}, bytes.NewReader(m.Data))
		return
	}
	f, modified, err := openServed(m.Path)
	if err != nil {
		s.writeError(w, r, err)
		return
	}
	defer f.Close()
	if m.ETag != "" {
		w.Header().Set("ETag", m.ETag)
	}
	w.Header().Set("Content-Type", m.Type)
	w.Header().Set("Cache-Control", noStore)
	rec := &rangeWriter{ResponseWriter: w}
	http.ServeContent(rec, r, "", modified, f)
	if rec.status == http.StatusRequestedRangeNotSatisfiable && !rec.wrote {
		s.writeProblem(w, r, problem{status: http.StatusRequestedRangeNotSatisfiable, code: codeRangeNotSatisfiable})
	}
}

// openServed opens a file to serve, with its modification time.
func openServed(path string) (*os.File, time.Time, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, time.Time{}, err
	}
	info, err := f.Stat()
	if err != nil {
		f.Close()
		return nil, time.Time{}, err
	}
	return f, info.ModTime(), nil
}

// rangeWriter turns http.ServeContent's plain-text 416 into a problem
// document. It holds that one response back for the caller to write.
type rangeWriter struct {
	http.ResponseWriter
	status int
	wrote  bool
}

func (w *rangeWriter) WriteHeader(code int) {
	w.status = code
	if code != http.StatusRequestedRangeNotSatisfiable {
		w.wrote = true
		w.ResponseWriter.WriteHeader(code)
	}
}

func (w *rangeWriter) Write(b []byte) (int, error) {
	if w.status == http.StatusRequestedRangeNotSatisfiable && !w.wrote {
		return len(b), nil
	}
	w.wrote = true
	return w.ResponseWriter.Write(b)
}

func (w *rangeWriter) ReadFrom(r io.Reader) (int64, error) {
	if w.status == http.StatusRequestedRangeNotSatisfiable && !w.wrote {
		return io.Copy(io.Discard, r)
	}
	w.wrote = true
	return io.Copy(w.ResponseWriter, r)
}

func (w *rangeWriter) Unwrap() http.ResponseWriter { return w.ResponseWriter }
