package api

import (
	"bytes"
	"compress/gzip"
	"context"
	"io"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/mmcdole/kivo/internal/id"
	"github.com/mmcdole/kivo/internal/playback"
)

// serveImage serves pre-resized artwork to anyone with its ID, which can't
// be guessed. Google Home and Android's cast notification fetch a cast's
// artwork without credentials, and this lets them show it. An image ID's
// content never changes, so it's cached privately for good.
func (s *Server) serveImage(w http.ResponseWriter, r *http.Request) {
	img, err := id.Parse(r.PathValue("id"))
	if err != nil {
		s.writeProblem(w, r, invalid("the image ID is malformed", field("id", "invalid")))
		return
	}
	width := 0
	if q := r.URL.Query().Get("width"); q != "" {
		if width, err = strconv.Atoi(q); err != nil || width < 1 {
			s.writeProblem(w, r, invalid("width must be a positive integer", field("width", "invalid")))
			return
		}
	}
	path, err := s.deps.Metadata.ImagePath(r.Context(), img, width)
	if err != nil {
		s.writeError(w, r, err)
		return
	}
	f, modified, err := openServed(path)
	if err != nil {
		s.writeError(w, r, err)
		return
	}
	defer f.Close()
	w.Header().Set("Content-Type", "image/webp")
	w.Header().Set("Cache-Control", "private, max-age=31536000, immutable")
	http.ServeContent(w, r, "", modified, f)
}

// fontURL is where a font is served, relative to the API root.
func fontURL(hash string) string { return "fonts/" + hash }

// serveFont serves a font from the subtitles store by its SHA-256. The
// viewer must be able to see a library holding a file that carries the
// font as an attachment. A font that isn't stored and a font the viewer
// may not see get the same 404. Access is checked before If-None-Match is
// answered. A font's bytes never change, so it's cached privately for
// good. Its type is read from its bytes, never from what the carrying file
// declares.
func (s *Server) serveFont(w http.ResponseWriter, r *http.Request) {
	hash := r.PathValue("sha256")
	f, found, err := s.deps.Subtitles.Font(r.Context(), callerOf(r.Context()).viewer, hash)
	if err != nil {
		s.writeError(w, r, err)
		return
	}
	if !found {
		s.writeProblem(w, r, errNotFound)
		return
	}
	h := w.Header()
	h.Set("Cache-Control", "private, max-age=31536000, immutable")
	h.Set("ETag", `W/"`+hash+`"`)
	h.Set("Vary", "Accept-Encoding")
	h.Set("X-Content-Type-Options", "nosniff")
	if etagMatches(r.Header.Get("If-None-Match"), hash) {
		w.WriteHeader(http.StatusNotModified)
		return
	}
	h.Set("Content-Type", f.Type)
	// WOFF and WOFF2 are compressed already.
	if f.Type != "font/woff" && f.Type != "font/woff2" && acceptsGzip(r) {
		h.Set("Content-Encoding", "gzip")
		gz := gzip.NewWriter(w)
		if _, err := gz.Write(f.Data); err == nil {
			_ = gz.Close()
		}
		return
	}
	h.Set("Content-Length", strconv.Itoa(len(f.Data)))
	_, _ = w.Write(f.Data)
}

// etagMatches reports whether an If-None-Match header names the entity tag
// whose value is tag. It compares weakly, as RFC 9110 specifies for
// If-None-Match.
func etagMatches(header, tag string) bool {
	for _, t := range strings.Split(header, ",") {
		t = strings.TrimPrefix(strings.TrimSpace(t), "W/")
		if t == "*" || t == `"`+tag+`"` {
			return true
		}
	}
	return false
}

// acceptsGzip reports whether a request accepts a gzipped response.
func acceptsGzip(r *http.Request) bool {
	for _, e := range strings.Split(r.Header.Get("Accept-Encoding"), ",") {
		name, params, _ := strings.Cut(strings.TrimSpace(e), ";")
		if strings.EqualFold(strings.TrimSpace(name), "gzip") {
			q := strings.ReplaceAll(strings.TrimSpace(params), " ", "")
			return q != "q=0" && q != "q=0.0" && q != "q=0.00" && q != "q=0.000"
		}
	}
	return false
}

// noStore keeps play and download media out of the browser cache. They're
// never fetched again, and caching them would evict fonts and artwork.
const noStore = "private, no-store, no-transform"

// serveMediaByID parses the path's "id" parameter, fetches the media with get,
// and serves it. Bytes made for the request are cached as cache says.
func (s *Server) serveMediaByID(w http.ResponseWriter, r *http.Request, cache string, get func(context.Context, id.ID) (playback.Media, error)) {
	owner, err := id.Parse(r.PathValue("id"))
	if err != nil {
		s.writeProblem(w, r, errNotFound)
		return
	}
	m, err := get(r.Context(), owner)
	if err != nil {
		s.writeError(w, r, err)
		return
	}
	s.serveMedia(w, r, m, cache)
}

// servePartFile parses the path's "part" parameter and serves that file part
// for the path's "id".
func (s *Server) servePartFile(w http.ResponseWriter, r *http.Request, cache string, get func(context.Context, id.ID, int) (playback.Media, error)) {
	part, err := strconv.Atoi(r.PathValue("part"))
	if err != nil || part < 0 {
		s.writeProblem(w, r, errNotFound)
		return
	}
	s.serveMediaByID(w, r, cache, func(ctx context.Context, owner id.ID) (playback.Media, error) {
		return get(ctx, owner, part)
	})
}

// serveMedia serves either a file or bytes made for the request. A file
// is served with range requests and never cached. Made bytes are cached as
// cache says.
func (s *Server) serveMedia(w http.ResponseWriter, r *http.Request, m playback.Media, cache string) {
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
