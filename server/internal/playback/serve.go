package playback

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/mmcdole/kivo/internal/id"
	"github.com/mmcdole/kivo/internal/mediaplan"
	"github.com/mmcdole/kivo/internal/transcode"
)

// authorize checks a media request. The play must exist and not be
// expired (or be a dormant direct-file play within dormantTimeout), the
// session or API key that started it must still be valid, and its owner,
// rebuilt from current permissions, must still see the work. So signing
// the session out, revoking the key, disabling the owner, or removing a
// grant takes effect at the next request. Waking a dormant play enforces
// the user's stream limit.
func (s *Service) authorize(ctx context.Context, sid id.ID) (*play, error) {
	s.mu.Lock()
	pl, _ := s.lookupLocked(sid, time.Now())
	s.mu.Unlock()
	if pl == nil {
		return nil, ErrNoPlay
	}
	if alive, err := s.deps.Auth.Alive(ctx, pl.caller); err != nil || !alive {
		return nil, ErrNoPlay
	}
	v, err := s.deps.Users.Viewer(ctx, pl.user)
	if err != nil {
		return nil, ErrNoPlay
	}
	if ok, err := s.deps.Planner.Visible(ctx, v, pl.Work); err != nil || !ok {
		return nil, ErrNoPlay
	}
	// Authorization may have overlapped a stop or an expiry sweep.
	s.mu.Lock()
	now := time.Now()
	current, wake := s.lookupLocked(sid, now)
	if current != pl {
		s.mu.Unlock()
		return nil, ErrNoPlay
	}
	if !wake {
		pl.seen = now
	}
	s.mu.Unlock()
	if !wake {
		return pl, nil
	}
	if err := s.wake(ctx, pl, false); err != nil {
		return nil, err
	}
	return pl, nil
}

// File returns a direct play's part, for api to serve with range requests.
func (s *Service) File(ctx context.Context, sid id.ID, part int) (mediaplan.Media, error) {
	pl, err := s.authorize(ctx, sid)
	if err != nil {
		return mediaplan.Media{}, err
	}
	if !pl.directFile() || part < 0 || part >= len(pl.Files) {
		return mediaplan.Media{}, fmt.Errorf("%w: part %d of play %s", mediaplan.ErrNotFound, part, sid)
	}
	f := pl.Files[part]
	return mediaplan.Media{Path: f.Path(), Type: mediaplan.MIMEType(f.Probe.Container, f.RelPath)}, nil
}

// HLS returns an HLS play's playlist, for a name ending in .m3u8, or the
// path of a segment once it's ready. A failed transcode returns
// ErrJobFailed, and the client answers that with Fallback.
func (s *Service) HLS(ctx context.Context, sid id.ID, name string) (mediaplan.Media, error) {
	pl, err := s.authorize(ctx, sid)
	if err != nil {
		return mediaplan.Media{}, err
	}
	if pl.tc == nil {
		return mediaplan.Media{}, fmt.Errorf("%w: hls %s", mediaplan.ErrNotFound, name)
	}
	if strings.HasSuffix(name, ".m3u8") {
		b, err := pl.tc.Playlist(name)
		if errors.Is(err, transcode.ErrNotFound) {
			return mediaplan.Media{}, fmt.Errorf("%w: hls %s", mediaplan.ErrNotFound, name)
		}
		if err != nil {
			return mediaplan.Media{}, err
		}
		return mediaplan.Media{Data: b, Type: "application/vnd.apple.mpegurl"}, nil
	}
	p, err := pl.tc.Segment(ctx, name)
	switch {
	case errors.Is(err, transcode.ErrNotFound):
		return mediaplan.Media{}, fmt.Errorf("%w: hls %s", mediaplan.ErrNotFound, name)
	case errors.Is(err, transcode.ErrClosed):
		return mediaplan.Media{}, fmt.Errorf("%w: %s", ErrNoPlay, sid)
	case errors.Is(err, transcode.ErrJobFailed):
		return mediaplan.Media{}, fmt.Errorf("%w: %w", ErrJobFailed, err)
	case err != nil:
		return mediaplan.Media{}, err
	}
	typ := "video/mp4"
	switch {
	case filepath.Ext(p) == ".vtt":
		typ = "text/vtt; charset=utf-8"
	case transcode.IsAudio(name):
		typ = "audio/mp4"
	}
	return mediaplan.Media{Path: p, Type: typ}, nil
}

// PreviewManifest is the media name of a play's scrub-preview manifest,
// which names the sheets.
const PreviewManifest = "manifest.json"

// manifest is a play's scrub-preview manifest. It gives the interval
// between frames, a frame's size, a sheet's grid, and the sheets' names
// relative to the manifest.
type manifest struct {
	Columns    int      `json:"columns"`
	Height     int      `json:"height"`
	IntervalMs int      `json:"intervalMs"`
	Rows       int      `json:"rows"`
	Sheets     []string `json:"sheets"`
	Width      int      `json:"width"`
}

// Preview returns a play's scrub-preview manifest (PreviewManifest), one
// of its sheets, or all its frames as a BIF file (PreviewBIF), once
// they're made. Only single-file versions have previews. Missing previews
// or unknown names return mediaplan.ErrNotFound.
func (s *Service) Preview(ctx context.Context, sid id.ID, name string) (mediaplan.Media, error) {
	pl, err := s.authorize(ctx, sid)
	if err != nil {
		return mediaplan.Media{}, err
	}
	if len(pl.Files) != 1 {
		return mediaplan.Media{}, fmt.Errorf("%w: preview %s", mediaplan.ErrNotFound, name)
	}
	p, dir, ok := s.deps.Previews.Previews(ctx, pl.Files[0].ID)
	if !ok {
		return mediaplan.Media{}, fmt.Errorf("%w: preview %s", mediaplan.ErrNotFound, name)
	}
	if name == PreviewManifest {
		b, err := json.Marshal(manifest{
			Columns: p.Columns, Height: p.Height, IntervalMs: int(p.Interval.Milliseconds()), Rows: p.Rows, Sheets: p.SheetNames(), Width: p.Width,
		})
		if err != nil {
			return mediaplan.Media{}, err
		}
		return mediaplan.Media{Data: b, Type: "application/json"}, nil
	}
	if name == PreviewBIF {
		b, err := bif(p, dir, pl.Files[0].Probe.Duration)
		if err != nil {
			return mediaplan.Media{}, err
		}
		return mediaplan.Media{Data: b, Type: "application/octet-stream"}, nil
	}
	if !slices.Contains(p.SheetNames(), name) {
		return mediaplan.Media{}, fmt.Errorf("%w: preview %s", mediaplan.ErrNotFound, name)
	}
	return mediaplan.Media{Path: filepath.Join(dir, name), Type: "image/webp"}, nil
}

// Subtitle returns a subtitle track of a play by the name in its delivery.
// A text subtitle file is converted to WebVTT, and any other subtitle file
// is served unchanged. An embedded track is served as the subtitles
// package extracted it, or returns mediaplan.ErrNotReady if the extraction isn't
// made.
func (s *Service) Subtitle(ctx context.Context, sid id.ID, name string) (mediaplan.Media, error) {
	pl, err := s.authorize(ctx, sid)
	if err != nil {
		return mediaplan.Media{}, err
	}
	return s.deps.Planner.SubtitleFile(ctx, pl.Files[0], name)
}
