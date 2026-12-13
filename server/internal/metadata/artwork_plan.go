// Planning a refresh's artwork changes, and clearing and rebuilding artwork.

package metadata

import (
	"context"
	"errors"
	"io/fs"
	"log/slog"
	"os"
	"slices"
	"time"

	"github.com/mmcdole/kivo/internal/catalog"
	"github.com/mmcdole/kivo/internal/disk"
	"github.com/mmcdole/kivo/internal/id"
	"github.com/mmcdole/kivo/internal/media"
	"github.com/mmcdole/kivo/internal/metadata/dbq"
	"github.com/mmcdole/kivo/internal/store"
)

// artworkPlan holds a refresh's artwork changes. add holds images already
// encoded into the cache, waiting to be recorded. remove holds the rows they
// replace.
type artworkPlan struct {
	add    []dbq.InsertImageParams
	remove []dbq.Image
}

// recordArtwork writes a refresh's artwork plan in its transaction.
func recordArtwork(ctx context.Context, q *dbq.Queries, plan artworkPlan) error {
	for _, r := range plan.remove {
		if err := q.DeleteImage(ctx, r.ID); err != nil {
			return err
		}
	}
	for _, p := range plan.add {
		if err := q.InsertImage(ctx, p); err != nil {
			return err
		}
	}
	return nil
}

func storedImagesByKind(rows []dbq.Image) map[string]dbq.Image {
	images := make(map[string]dbq.Image, len(rows))
	for _, r := range rows {
		images[r.Kind] = r
	}
	return images
}

// maxTries is how many of a kind's provider images are tried before giving
// up and keeping the current image.
const maxTries = 3

// planArtwork picks each kind's artwork and encodes what changed. It prefers
// a local file, then the providers' images in order. An admin's choice is
// never replaced. Encoding happens here, before the refresh's transaction,
// because nothing does I/O inside a transaction. On error, whatever was
// encoded is left for pruneImages.
func (s *Service) planArtwork(ctx context.Context, w catalog.Work, remotes map[string][]remoteImage, l local) (plan artworkPlan, err error) {
	rows, err := s.q.WorkImages(ctx, w.ID)
	if err != nil {
		return plan, err
	}
	current := storedImagesByKind(rows)
	now := time.Now().UnixMilli()
	for _, kind := range artworkKinds[w.Kind] {
		cur := current[kind]
		add, gone, err := s.planKindArtwork(ctx, w, kind, cur, remotes[kind], l)
		if err != nil {
			return plan, err
		}
		if add != nil {
			add.WorkID, add.FetchedAt = w.ID, now
			plan.add = append(plan.add, *add)
		}
		if (add != nil || gone) && !cur.ID.IsZero() {
			plan.remove = append(plan.remove, cur)
		}
	}
	return plan, nil
}

// planKindArtwork picks one artwork kind in precedence order: an admin's
// choice, a local file next to the media, an embedded book cover (poster
// only), then the provider's images.
func (s *Service) planKindArtwork(ctx context.Context, w catalog.Work, kind string, cur dbq.Image, remotes []remoteImage, l local) (*dbq.InsertImageParams, bool, error) {
	if cur.Chosen {
		// An admin's choice stays. Its files are only rebuilt if the cache lost them.
		if s.present(cur) {
			return nil, false, nil
		}
		p, err := s.rebuild(ctx, cur, l)
		if err == nil {
			p.Source, p.Origin, p.OriginMtime, p.Chosen = cur.Source, cur.Origin, cur.OriginMtime, true
			return &p, false, nil
		}
		if ctx.Err() != nil || errors.Is(err, ErrUnavailable) || errors.Is(err, disk.ErrFull) {
			return nil, false, err
		}
		slog.WarnContext(ctx, "metadata: chosen artwork can't be made again", "work", w.ID, "kind", kind, "err", err)
		return nil, false, nil
	}

	if lf, ok := l.artwork[kind]; ok {
		mtime := lf.mtime.UnixMilli()
		if cur.Source == sourceLocal && cur.Origin == lf.origin() && cur.OriginMtime.Int64 == mtime && s.present(cur) {
			return nil, false, nil
		}
		p, err := s.encodeLocal(ctx, kind, lf)
		if err == nil {
			return &p, false, nil
		}
		if ctx.Err() != nil || !errors.Is(err, ErrBadImage) && !errors.Is(err, fs.ErrNotExist) && !errors.Is(err, fs.ErrPermission) {
			return nil, false, err
		}
		slog.WarnContext(ctx, "metadata: local artwork skipped", "file", lf.origin(), "err", err)
	}

	if cov := l.cover; cov != nil && kind == artworkPoster {
		mtime := cov.file.mtime.UnixMilli()
		if cov.file.origin() == cur.Origin && cur.OriginMtime.Int64 == mtime && s.present(cur) {
			return nil, false, nil
		}
		p, err := s.encodeCover(ctx, *cov)
		if err == nil {
			return &p, false, nil
		}
		if ctx.Err() != nil || !errors.Is(err, ErrBadImage) {
			return nil, false, err
		}
		slog.WarnContext(ctx, "metadata: cover picture skipped", "file", cov.file.origin(), "err", err)
	}

	return s.remoteArtwork(ctx, kind, remotes, cur)
}

// remoteArtwork picks a kind's artwork from a provider's images, which are
// ordered best first. cur is zero if the kind has no image.
//
// It returns the first usable image, encoded, to replace cur. It returns nil
// to keep cur, for example when the best image is already cur. gone reports
// that nothing offers the kind any more, so cur should be removed.
func (s *Service) remoteArtwork(ctx context.Context, kind string, remotes []remoteImage, cur dbq.Image) (_ *dbq.InsertImageParams, gone bool, _ error) {
	if len(remotes) == 0 {
		return nil, !cur.ID.IsZero(), nil
	}
	// Providers give a changed image a new URL. So the same URL, with its
	// files present, is the same image, and it is kept with its ID.
	if cur.Source == sourceProvider && cur.Origin == remotes[0].url && s.present(cur) {
		return nil, false, nil
	}
	for _, r := range remotes[:min(len(remotes), maxTries)] {
		p, err := s.encodeRemote(ctx, kind, r)
		if err == nil {
			return &p, false, nil
		}
		if errors.Is(err, ErrUnavailable) || errors.Is(err, disk.ErrFull) || ctx.Err() != nil || errors.Is(err, media.ErrSourceUnreadable) || errors.Is(err, media.ErrTimeout) {
			return nil, false, err
		}
		// One bad image among a provider's images. Try the next one.
		slog.DebugContext(ctx, "metadata: artwork skipped", "provider", r.provider, "kind", kind, "err", err)
	}
	return nil, false, nil
}

// collectionKinds lists the artwork kinds a collection has of its own.
var collectionKinds = []string{artworkPoster, artworkBackdrop}

// collectionPlan holds a refresh's changes to the artwork of its movie's
// collection. add holds images already encoded into the cache, waiting to be
// recorded. drop holds the kinds the provider no longer offers, to remove.
type collectionPlan struct {
	key  string
	add  []dbq.InsertImageParams
	drop []string
}

// planCollectionArt picks artwork for the collection a movie's refresh puts
// it in, from the provider's images of the collection. It works like
// planArtwork does for a work, and encodes what changed before the refresh's
// transaction. On error, whatever was encoded is left for pruneImages.
func (s *Service) planCollectionArt(ctx context.Context, f *found) (plan collectionPlan, err error) {
	if f == nil || f.meta.Collection == nil {
		return plan, nil
	}
	plan.key = f.meta.Collection.Key
	rows, err := s.q.CollectionImages(ctx, plan.key)
	if err != nil {
		return plan, err
	}
	current := storedImagesByKind(rows)
	now := time.Now().UnixMilli()
	for _, kind := range collectionKinds {
		p, gone, err := s.remoteArtwork(ctx, kind, f.collection[kind], current[kind])
		switch {
		case err != nil:
			return plan, err
		case p != nil:
			p.FetchedAt = now
			plan.add = append(plan.add, *p)
		case gone:
			plan.drop = append(plan.drop, kind)
		}
	}
	return plan, nil
}

// recordCollectionArt writes a refresh's collection artwork plan in the
// refresh's transaction, after the movie has been put in the collection.
// Each kind written replaces whatever the collection has of that kind by
// then, which a refresh of another of its movies may have written meanwhile.
// The replaced files are deleted once the transaction commits.
func (s *Service) recordCollectionArt(ctx context.Context, tx *store.Tx, plan collectionPlan) error {
	if len(plan.add) == 0 && len(plan.drop) == 0 {
		return nil
	}
	q := dbq.New(tx)
	coll, err := q.CollectionOf(ctx, plan.key)
	if err != nil {
		return err
	}
	kinds := slices.Clone(plan.drop)
	for _, p := range plan.add {
		kinds = append(kinds, p.Kind)
	}
	for _, kind := range kinds {
		old, err := q.DeleteCollectionImages(ctx, dbq.DeleteCollectionImagesParams{CollectionID: coll, Kind: kind})
		if err != nil {
			return err
		}
		s.deleteImagesAfterCommit(tx, old)
	}
	for _, p := range plan.add {
		p.CollectionID = coll
		if err := q.InsertImage(ctx, p); err != nil {
			return err
		}
	}
	return nil
}

// ClearArtwork removes all artwork of a movie or series, including chosen
// and uploaded artwork. It also removes the artwork of the seasons and
// episodes under it. It runs in the caller's transaction,
// because identify calls it while unmatching the work. The files are deleted
// once the transaction commits.
func (s *Service) ClearArtwork(ctx context.Context, tx *store.Tx, work id.ID) error {
	q := dbq.New(tx)
	rows, err := q.UnmatchedImages(ctx, work)
	if err != nil {
		return err
	}
	for _, r := range rows {
		if err := q.DeleteImage(ctx, r.ID); err != nil {
			return err
		}
	}
	s.deleteImagesAfterCommit(tx, rows)
	return nil
}

// rebuild encodes a chosen image again from its source, for when the cache
// lost its files.
func (s *Service) rebuild(ctx context.Context, c dbq.Image, l local) (dbq.InsertImageParams, error) {
	var data []byte
	var err error
	switch c.Source {
	case sourceProvider:
		data, err = s.fetcher.fetch(ctx, request{provider: s.providerOf(c.Origin), url: c.Origin})
	case sourceLocal:
		f, ok := l.artwork[c.Kind]
		if !ok || f.origin() != c.Origin {
			return dbq.InsertImageParams{}, fs.ErrNotExist
		}
		data, err = f.read()
	case sourceUpload:
		data, err = os.ReadFile(s.uploadPath(c.Origin))
	}
	if err != nil {
		return dbq.InsertImageParams{}, err
	}
	return s.encode(ctx, c.Kind, data)
}
