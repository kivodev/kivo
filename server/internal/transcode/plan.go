package transcode

import (
	"time"

	"github.com/mmcdole/kivo/internal/media"
)

const (
	// gridSegment is the spacing of the grid that encoded video's
	// keyframes are forced onto. It's short because a far seek waits for
	// one whole segment to encode and download.
	gridSegment = 2 * time.Second
	// targetSegment is the length a remux segment reaches before the next
	// source keyframe ends it.
	targetSegment = 6 * time.Second
	// maxSegment is the longest a segment may get. Planning cuts a segment
	// at the last keyframe before this length.
	maxSegment = 10 * time.Second
	// maxKeyframeGap is the longest gap between keyframes that a remux
	// accepts. Copied video can only be cut at the source's keyframes, so
	// a longer gap makes a segment too long to seek in. It's above 10.43 s,
	// which is x264's default GOP of 250 frames at 23.976 fps, the most
	// common encode.
	maxKeyframeGap = 20 * time.Second
)

// span is one planned segment on the file's timeline.
type span struct {
	Start, Duration time.Duration
}

// planGrid cuts a file of the given duration into gridSegment-long
// segments counted from zero, which is the grid encoded video puts its
// keyframes on. A job always starts at a grid point, so its keyframes fall
// on the same grid.
func planGrid(duration time.Duration) []span {
	// Audio padding can extend a container about a frame past the last
	// video frame. Keep that tail in the last segment rather than asking
	// the encoder to start a segment where there may be no video.
	const tail = 50 * time.Millisecond
	var out []span
	var start time.Duration
	for duration-start > gridSegment+tail {
		out = append(out, span{Start: start, Duration: gridSegment})
		start += gridSegment
	}
	return append(out, span{Start: start, Duration: duration - start})
}

// planKeyframes cuts a file of the given duration at its keyframes. A
// segment ends at the first keyframe at least targetSegment after it
// began. It ends earlier, at the last keyframe before maxSegment, when the
// next keyframe would pass maxSegment. That way a short GOP followed by a
// long one doesn't make one very long segment. It's a pure function of its
// inputs, so a playlist is the same every time it's planned.
func planKeyframes(duration time.Duration, keys []media.Keyframe) []span {
	var cuts []time.Duration
	for _, k := range keys {
		if k.Time > 0 && k.Time < duration && (len(cuts) == 0 || k.Time > cuts[len(cuts)-1]) {
			cuts = append(cuts, k.Time)
		}
	}
	cuts = append(cuts, duration)

	var out []span
	start := time.Duration(0)
	for i, c := range cuts {
		if c == duration {
			break
		}
		next := cuts[i+1]
		if c-start >= targetSegment || next-start > maxSegment {
			out = append(out, span{Start: start, Duration: c - start})
			start = c
		}
	}
	return append(out, span{Start: start, Duration: duration - start})
}

// maxSeekPast is the furthest past its first keyframe a copied job's input
// seek goes.
const maxSeekPast = 500 * time.Millisecond

// seekPast returns where a copied job that begins at keyframe k of file f
// seeks its input: three quarters of the way to the next keyframe, or the
// end of the file, and no more than maxSeekPast past k. ffmpeg seeks to the
// last keyframe at or before that time, less 3/23 s for video with B-frames
// in formats such as Matroska that don't seek by presentation time, so the
// seek must be past k by at least that and short of the next keyframe. Three
// quarters of the gap meets both for any gap over 4/23 s (about 0.17 s). It
// returns zero for a job from the file's start, which doesn't seek.
func seekPast(f FileRef, k time.Duration) time.Duration {
	if k <= 0 {
		return 0
	}
	next := f.Duration
	for _, key := range f.Keyframes {
		if key.Time > k {
			next = min(next, key.Time)
		}
	}
	return k + max(0, min(maxSeekPast, 3*(next-k)/4))
}

// segmentAt returns the planned segment containing t on the file's timeline.
func segmentAt(plan []span, t time.Duration) int {
	i := 0
	for i+1 < len(plan) && plan[i+1].Start <= t {
		i++
	}
	return i
}

// segmentFor returns the planned segment containing t, allowing for the small
// difference between a container's keyframe time and the one measured from
// the output.
func segmentFor(plan []span, t time.Duration) int {
	const slack = 50 * time.Millisecond
	return segmentAt(plan, t+slack)
}
