package metadata

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"time"

	"github.com/mmcdole/kivo/internal/atomicfile"
	"github.com/mmcdole/kivo/internal/catalog"
	"github.com/mmcdole/kivo/internal/fault"
	"github.com/mmcdole/kivo/internal/id"
	"github.com/mmcdole/kivo/internal/metadata/dbq"
	"github.com/mmcdole/kivo/internal/store"
	"github.com/mmcdole/kivo/internal/users"
)

// artworkKinds lists the artwork kinds each kind of work has.
var artworkKinds = map[catalog.WorkKind][]string{
	catalog.KindMovie:   {artworkPoster, artworkBackdrop, artworkLogo},
	catalog.KindVideo:   {artworkPoster, artworkBackdrop, artworkLogo},
	catalog.KindSeries:  {artworkPoster, artworkBackdrop, artworkLogo},
	catalog.KindSeason:  {artworkPoster},
	catalog.KindEpisode: {artworkStill},
	catalog.KindBook:    {artworkPoster},
}

// choosable returns the artwork kinds an admin can choose for a kind of work.
func choosable(k catalog.WorkKind) []string { return artworkKinds[k] }

// MaxUpload is the largest image UploadArtwork takes, in bytes.
const MaxUpload = maxImageBytes

// Artwork is one image an admin can choose for a work. It is either the
// work's current artwork of a kind (Selected, served by ID via ImagePath), or
// an image offered from TMDb (with URL for SelectArtwork and Preview for the
// picker).
type Artwork struct {
	ID            id.ID  // set only when Selected
	Kind          string
	Source        string // provider, local or upload
	Provider      string // tmdb when Source is provider
	Language      string // ISO 639-1; empty when textless or unknown
	Width, Height int    // the original's size, zero when unknown
	Selected      bool   // whether this is the work's current artwork of its kind
	Blurhash      string // set only when Selected
	URL           string // a provider's image not yet chosen: pass to SelectArtwork
	Preview       string // a provider's image not yet chosen: the provider's URL of a small copy
}

// requestTimeout bounds Artwork and SelectArtwork, since a client waits on
// them.
const requestTimeout = 10 * time.Second

// choice is a provider image found by a listing.
type choice struct {
	source, provider, origin, preview, lang string
	width, height                           int
}

// Artwork lists the images an admin can choose for a work's artwork of one
// kind, or of every kind the work has when kind is empty.
//
// Each kind lists the current artwork first, followed by TMDb's images in the
// metadata language and its textless images, best first. TMDb is asked through
// the fetch pipeline, so its cache and rate limits apply. The work must be one
// the Viewer can see.
func (s *Service) Artwork(ctx context.Context, v users.Viewer, work id.ID, kind string) ([]Artwork, error) {
	ctx, cancel := context.WithTimeout(ctx, requestTimeout)
	defer cancel()
	if err := s.deps.Catalog.Visible(ctx, v, work); err != nil {
		return nil, err
	}
	w, err := s.deps.Catalog.Work(ctx, work)
	if err != nil {
		return nil, notFound(err)
	}
	kinds := choosable(w.Kind)
	if kind != "" {
		if !slices.Contains(kinds, kind) {
			return nil, fault.About(fmt.Errorf("%w: %s for a %s", ErrNoSuchArtwork, kind, w.Kind), fault.Field{Name: "type", Code: "invalid"})
		}
		kinds = []string{kind}
	}
	remote, err := s.providerChoices(ctx, w)
	if err != nil {
		return nil, err
	}
	rows, err := s.q.WorkImages(ctx, work)
	if err != nil {
		return nil, err
	}

	var out []Artwork
	for _, k := range kinds {
		cur, curOrigin := -1, ""
		if i := slices.IndexFunc(rows, func(r dbq.Image) bool { return r.Kind == k }); i >= 0 {
			cur, curOrigin = len(out), rows[i].Origin
			out = append(out, s.artworkOf(rows[i]))
		}
		for _, c := range remote[k] {
			if cur >= 0 && c.origin == curOrigin {
				out[cur].Language = c.lang // the current artwork, as found by this listing
				continue
			}
			out = append(out, Artwork{
				Kind: k, Source: c.source, Provider: c.provider, Language: c.lang,
				Width: c.width, Height: c.height, URL: c.origin, Preview: cmp.Or(c.preview, c.origin),
			})
		}
	}
	return out, nil
}

// providerChoices gathers the video provider's images of a work by kind,
// best first, ranked the same way a refresh ranks them. A work the provider
// doesn't know has no images.
func (s *Service) providerChoices(ctx context.Context, w catalog.Work) (map[string][]choice, error) {
	lang, _, err := s.Locale(ctx, w.ID)
	if err != nil {
		return nil, err
	}
	r, ok, err := s.ref(ctx, w)
	if err != nil || !ok {
		return nil, err
	}
	imgs, err := s.video.Images(ctx, r, lang)
	if errors.Is(err, ErrNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	out := map[string][]choice{}
	for kind, list := range imagesByKind(imgs) {
		for _, img := range ranked(kind, list, lang, imgs.Original) {
			out[kind] = append(out[kind], choice{
				source: sourceProvider, provider: s.video.Name(), origin: img.URL, preview: img.Preview, lang: img.Language,
				width: img.Width, height: img.Height,
			})
		}
	}
	return out, nil
}

// SelectArtwork fetches a provider image URL and makes it the work's chosen
// artwork of kind, so refreshes keep it. The URL must belong to the video
// provider, and the work must be one the Viewer can see.
func (s *Service) SelectArtwork(ctx context.Context, v users.Viewer, work id.ID, kind, rawURL string) (Artwork, error) {
	ctx, cancel := context.WithTimeout(ctx, requestTimeout)
	defer cancel()
	if err := s.deps.Catalog.Visible(ctx, v, work); err != nil {
		return Artwork{}, err
	}
	w, err := s.deps.Catalog.Work(ctx, work)
	if err != nil {
		return Artwork{}, notFound(err)
	}
	if !slices.Contains(choosable(w.Kind), kind) {
		return Artwork{}, fault.About(fmt.Errorf("%w: %s for a %s", ErrNoSuchArtwork, kind, w.Kind), fault.Field{Name: "/type", Code: "invalid"})
	}
	if !s.video.Owns(rawURL) {
		return Artwork{}, fault.About(fault.New(fault.Invalid, "artwork URL is not from "+s.video.Name()), fault.Field{Name: "/url", Code: "invalid"})
	}
	data, err := s.fetcher.fetch(ctx, request{provider: s.video.Name(), url: rawURL})
	if err != nil {
		return Artwork{}, err
	}
	p, err := s.encode(ctx, kind, data)
	if err != nil {
		return Artwork{}, err
	}
	p.Source, p.Origin = sourceProvider, rawURL
	return s.put(ctx, work, p)
}

// UploadArtwork makes an admin's image the work's artwork of a kind. The
// image must be JPEG, PNG or WebP, up to 25 MB and 40 megapixels. It is
// marked as chosen, so refreshes keep it. It is re-encoded like any artwork,
// and the original is kept in the image directory so the cache can be
// rebuilt. The work must be one the Viewer can see.
func (s *Service) UploadArtwork(ctx context.Context, v users.Viewer, work id.ID, kind string, data []byte) (Artwork, error) {
	if err := s.deps.Catalog.Visible(ctx, v, work); err != nil {
		return Artwork{}, err
	}
	w, err := s.deps.Catalog.Work(ctx, work)
	if err != nil {
		return Artwork{}, notFound(err)
	}
	if !slices.Contains(choosable(w.Kind), kind) {
		return Artwork{}, fault.About(fmt.Errorf("%w: %s for a %s", ErrNoSuchArtwork, kind, w.Kind), fault.Field{Name: "/type", Code: "invalid"})
	}
	ext := map[string]string{"image/jpeg": ".jpg", "image/png": ".png", "image/webp": ".webp"}[http.DetectContentType(data)]
	if ext == "" {
		return Artwork{}, unsupportedUpload(fmt.Errorf("%w: only JPEG, PNG and WebP can be uploaded", ErrBadImage))
	}
	if s.deps.ImageDir == "" {
		return Artwork{}, errors.New("upload artwork: no image directory is configured")
	}
	p, err := s.encode(ctx, kind, data)
	if errors.Is(err, ErrBadImage) {
		return Artwork{}, unsupportedUpload(err)
	}
	if err != nil {
		return Artwork{}, err
	}
	p.Source, p.Origin = sourceUpload, p.ID.String()+ext
	if err := atomicfile.Write(s.uploadPath(p.Origin), data); err != nil {
		s.deleteFiles(p.ID, kind)
		return Artwork{}, err
	}
	a, err := s.put(ctx, work, p)
	if err != nil {
		os.Remove(s.uploadPath(p.Origin))
		return Artwork{}, err
	}
	return a, nil
}

// unsupportedUpload attaches err, an ErrBadImage, to the upload's file
// field.
func unsupportedUpload(err error) error {
	return fault.About(err, fault.Field{Name: "/file", Code: "unsupported"})
}

// put records a newly encoded image as the work's chosen artwork of its
// kind. It replaces the existing image of that kind, whose files are deleted
// once the transaction commits.
func (s *Service) put(ctx context.Context, work id.ID, p dbq.InsertImageParams) (Artwork, error) {
	p.WorkID, p.Chosen, p.FetchedAt = work, true, time.Now().UnixMilli()
	err := s.db.Write(ctx, func(ctx context.Context, tx *store.Tx) error {
		q := dbq.New(tx)
		old, err := q.DeleteWorkImages(ctx, dbq.DeleteWorkImagesParams{WorkID: work, Kind: p.Kind})
		if err != nil {
			return err
		}
		s.deleteImagesAfterCommit(tx, old)
		return q.InsertImage(ctx, p)
	})
	if err != nil {
		s.deleteFiles(p.ID, p.Kind)
		return Artwork{}, err
	}
	s.changed(ctx, work)
	return s.artworkOf(dbq.Image{
		ID: p.ID, WorkID: work, Kind: p.Kind, Source: p.Source, Origin: p.Origin, Width: p.Width, Height: p.Height,
		Blurhash: p.Blurhash, Chosen: true,
	}), nil
}

func (s *Service) uploadPath(name string) string {
	return filepath.Join(s.deps.ImageDir, filepath.Base(name))
}

// providerOf names the provider of an artwork URL. It returns the video
// provider's name if it owns the URL, and empty otherwise.
func (s *Service) providerOf(u string) string {
	if s.video.Owns(u) {
		return s.video.Name()
	}
	return ""
}

func (s *Service) artworkOf(r dbq.Image) Artwork {
	a := Artwork{
		ID: r.ID, Kind: r.Kind, Source: r.Source, Width: int(r.Width), Height: int(r.Height), Selected: true, Blurhash: r.Blurhash,
	}
	if r.Source == sourceProvider {
		a.Provider = s.providerOf(r.Origin)
	}
	return a
}
