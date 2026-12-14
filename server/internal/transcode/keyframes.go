package transcode

import (
	"context"
	"errors"
	"fmt"
	"os"
	"time"

	"github.com/mmcdole/kivo/internal/media"
	"github.com/mmcdole/kivo/internal/media/container"
)

// KeyframeSource gives a file's keyframes, sorted, and whether the list is
// complete. Only a remux reads them, because encoded video puts its
// keyframes on the grid.
type KeyframeSource interface {
	Keyframes(ctx context.Context, path string) ([]media.Keyframe, bool, error)
}

// containerIndex reads a file's keyframes from its container's own index:
// MKV Cues, or MP4 sync samples and fragments. It never reads the media
// data, so it's fast enough to run as each stream starts. A file with no
// index has no keyframes, so its video is encoded rather than copied.
type containerIndex struct{}

func (containerIndex) Keyframes(_ context.Context, path string) ([]media.Keyframe, bool, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, false, fmt.Errorf("%w: %w", media.ErrSourceUnreadable, err)
	}
	defer f.Close()
	fi, err := f.Stat()
	if err != nil {
		return nil, false, fmt.Errorf("%w: %w", media.ErrSourceUnreadable, err)
	}
	return container.Keyframes(f, fi.Size())
}

// RemuxKeyframes returns nil without error for an absent or unusable
// index. An unreadable source or cancelled request cannot be fixed by encoding.
func (t *Transcoder) RemuxKeyframes(ctx context.Context, f FileRef) ([]media.Keyframe, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	keys, complete, err := t.keys.Keyframes(ctx, f.Path)
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	if err != nil && !errors.Is(err, media.ErrSourceCorrupt) {
		return nil, err
	}
	if err != nil || !remuxable(f.Duration, keys, complete) {
		return nil, nil
	}
	return keys, nil
}

// remuxable reports whether keyframes are dense enough to remux. The index
// must be complete, and every gap, including the gap to the end, must be
// within maxKeyframeGap.
func remuxable(duration time.Duration, keys []media.Keyframe, complete bool) bool {
	if !complete || len(keys) == 0 {
		return false
	}
	prev := time.Duration(0)
	for _, k := range keys {
		if k.Time-prev > maxKeyframeGap {
			return false
		}
		prev = max(prev, k.Time)
	}
	return duration-prev <= maxKeyframeGap
}
