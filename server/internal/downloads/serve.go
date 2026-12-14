package downloads

import (
	"context"
	"errors"
	"fmt"
	"os"
	"slices"
	"strconv"

	"github.com/mmcdole/kivo/internal/catalog"
	"github.com/mmcdole/kivo/internal/delivery"
	"github.com/mmcdole/kivo/internal/downloads/dbq"
	"github.com/mmcdole/kivo/internal/id"
	"github.com/mmcdole/kivo/internal/mediaplan"
	"github.com/mmcdole/kivo/internal/users"
)

// File returns a part of one of the user's downloads, as long as
// the user may still have it (see Available). An original's part is
// returned at once. A conversion's part is returned once it's ready, and
// mediaplan.ErrNotReady before then.
func (s *Service) File(ctx context.Context, v users.Viewer, download id.ID, part int) (mediaplan.Media, error) {
	d, dl, files, err := s.servable(ctx, v, download)
	if err != nil {
		return mediaplan.Media{}, err
	}
	if part < 0 || part >= len(files) {
		return mediaplan.Media{}, fmt.Errorf("%w: part %d of download %s", mediaplan.ErrNotFound, part, download)
	}
	if dl.Delivery == delivery.File {
		f := files[part]
		fi, err := os.Stat(f.Path())
		if err != nil {
			return mediaplan.Media{}, err
		}
		return mediaplan.Media{Path: f.Path(), Type: mediaplan.MIMEType(f.Probe.Container, f.RelPath), ETag: fileETag(fi)}, nil
	}
	made := dl.Parts[part]
	if State(d.State) != Ready || made.Path == "" {
		return mediaplan.Media{}, fmt.Errorf("%w: download %s", mediaplan.ErrNotReady, download)
	}
	return mediaplan.Media{Path: made.Path, Type: "video/mp4", ETag: `"` + made.SHA256 + `"`}, nil
}

// Subtitle returns a subtitle of one of the user's downloads by
// the name in its delivery, the same way Service.Subtitle does for a play.
func (s *Service) Subtitle(ctx context.Context, v users.Viewer, download id.ID, name string) (mediaplan.Media, error) {
	_, _, files, err := s.servable(ctx, v, download)
	if err != nil {
		return mediaplan.Media{}, err
	}
	return s.deps.Planner.SubtitleFile(ctx, files[0], name)
}

// servable returns one of the viewer's downloads, what it delivers and its
// files, as long as the user may still have it.
func (s *Service) servable(ctx context.Context, v users.Viewer, download id.ID) (dbq.Download, delivered, []catalog.File, error) {
	d, err := s.own(ctx, v.User(), download)
	if err != nil {
		return d, delivered{}, nil, err
	}
	ok, err := s.available(ctx, v, KeptVersion{Work: d.WorkID, Version: d.VersionID})
	if err != nil {
		return d, delivered{}, nil, err
	}
	if !ok {
		return d, delivered{}, nil, fmt.Errorf("%w: download %s", mediaplan.ErrNotFound, download)
	}
	dl, files, err := s.loadDelivery(ctx, d)
	if errors.Is(err, catalog.ErrNotFound) {
		return d, dl, nil, fmt.Errorf("%w: download %s", mediaplan.ErrNotFound, download)
	}
	return d, dl, files, err
}

// fileETag is an original file's strong ETag, built from its current size
// and modification time on disk. A file replaced since it was scanned is
// then fetched again rather than resumed.
func fileETag(fi os.FileInfo) string {
	return `"` + strconv.FormatInt(fi.Size(), 10) + "-" + strconv.FormatInt(fi.ModTime().UnixNano(), 36) + `"`
}

// Available says whether the user may still have each download. The work
// must be visible to them, and the version must still exist as a version of
// that work. A missing work and a hidden work give the same answer.
func (s *Service) Available(ctx context.Context, v users.Viewer, downloads []KeptVersion) ([]bool, error) {
	out := make([]bool, len(downloads))
	for i, d := range downloads {
		ok, err := s.available(ctx, v, d)
		if err != nil {
			return nil, err
		}
		out[i] = ok
	}
	return out, nil
}

func (s *Service) available(ctx context.Context, v users.Viewer, d KeptVersion) (bool, error) {
	if ok, err := s.deps.Planner.Visible(ctx, v, d.Work); err != nil || !ok {
		return false, err
	}
	ver, err := s.deps.Catalog.Version(ctx, d.Version)
	if errors.Is(err, catalog.ErrNotFound) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return slices.Contains(ver.Works, d.Work), nil
}
