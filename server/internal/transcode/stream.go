package transcode

import (
	"context"
	"fmt"
	"log/slog"
	"math"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/mmcdole/kivo/internal/media"
)

// Stream is one play's transcode: a planned playlist, the segments on
// disk, and at most one running job.
type Stream struct {
	t         *Transcoder
	spec      Spec
	plan      []span
	dir       string
	playlists map[string][]byte
	fileCues  [][]media.Cue // each text track's cues when it's read from a file, read as the stream opens

	mu       sync.Mutex
	changed  chan struct{} // closed and replaced whenever a waiting request should look again
	done     []bool        // whether each segment is on disk
	initDone bool          // whether the init segment is on disk
	job      *job          // nil when no job is running
	closed   chan struct{} // set when Close begins, closed when cleanup completes
	count    int           // the number of jobs started, used to number their scratch files
}

// Playlist returns one of the stream's playlists: PlaylistName, or one of
// the playlists it names.
func (s *Stream) Playlist(name string) ([]byte, error) {
	b, ok := s.playlists[name]
	if !ok {
		return nil, fmt.Errorf("%w: playlist %s", ErrNotFound, name)
	}
	return b, nil
}

// Segment returns the path of a segment (a video, audio or text segment,
// or an init segment) once it's on disk. It returns at once if the segment
// is already there. It waits if the running job is about to write it. For
// a far seek, it restarts the job at that segment. The newest request
// wins: once another request has replaced the job, this one only waits for
// the running job and doesn't restart it. A job that began at the
// segment and went past it without writing it fails the request with
// ErrJobFailed, rather than starting again. The audio's segment and every
// text track's are written along with the video's, so they behave the
// same way.
func (s *Stream) Segment(ctx context.Context, name string) (string, error) {
	if name == initName || (name == audioInitName && s.spec.splitAudio()) {
		return s.wait(ctx, name, filepath.Join(s.dir, name), initSegment)
	}
	i, r, ok := parseSegment(name)
	if !ok || i >= len(s.plan) || int(r) >= len(s.spec.Text) || (r == audioRendition && !s.spec.splitAudio()) {
		return "", fmt.Errorf("%w: segment %s", ErrNotFound, name)
	}
	var path string
	switch r {
	case videoRendition:
		path = s.path(i)
	case audioRendition:
		path = s.audioPath(i)
	default:
		path = s.textPath(int(r), i)
	}
	return s.wait(ctx, name, path, i)
}

// The init segment can come from any job, regardless of its start point.
const initSegment = -1

func (s *Stream) wait(ctx context.Context, name, path string, i int) (string, error) {
	var on *job
	for {
		s.mu.Lock()
		next, err := s.requestLocked(name, i, on)
		changed := s.changed
		s.mu.Unlock()
		if err != nil {
			return "", err
		}
		if next == nil {
			return path, nil
		}
		on = next
		select {
		case <-ctx.Done():
			return "", ctx.Err()
		case <-changed:
		}
	}
}

// requestLocked returns the job to wait on, or nil when the segment is ready.
func (s *Stream) requestLocked(name string, i int, on *job) (*job, error) {
	if s.closed != nil {
		return nil, fmt.Errorf("%w: segment %s", ErrClosed, name)
	}
	j := s.job
	yielding := on != nil && on != j && j != nil && !j.exited
	if s.readyLocked(i, yielding) {
		return nil, nil
	}
	if yielding {
		// Keep the old job as our marker so we never undo a newer seek.
		return on, nil
	}
	if on != nil && on == j && on.err != nil && !stopped(on.err) {
		return nil, on.err
	}
	return s.jobForLocked(i)
}

func (s *Stream) readyLocked(i int, yielding bool) bool {
	if i == initSegment {
		return s.initDone
	}
	if !yielding {
		s.readLocked(i)
	}
	return s.done[i]
}

// wakeLocked makes every waiting request look again. Whatever changes what
// a request waits for calls it: a segment or an init segment landing, a job
// ending or being replaced, and the stream closing.
func (s *Stream) wakeLocked() {
	close(s.changed)
	s.changed = make(chan struct{})
}

// jobForLocked picks a job for a missing segment. A job that skipped
// the very segment it started at would do so again, so fail that request
// and let playback fall back. Otherwise a seek can retry at the gap.
func (s *Stream) jobForLocked(i int) (*job, error) {
	j := s.job
	switch {
	case j == nil:
		return s.startLocked(max(0, i)), nil
	case j.failed():
		return nil, j.err
	case i == j.from && i < j.next && !stopped(j.err):
		if !j.passed {
			j.passed = true
			slog.Warn("transcode: job passed a segment without writing it", "stream", filepath.Base(s.dir),
				"file", s.spec.File.ID, "segment", i, "from", j.from, "next", j.next)
		}
		return nil, fmt.Errorf("%w: segment %d was passed by the job from segment %d", ErrJobFailed, i, j.from)
	case j.exited:
		return s.startLocked(max(0, i)), nil
	case i != initSegment && (i < j.next || i > j.next+nearSegments):
		return s.startLocked(i), nil
	default:
		return j, nil
	}
}

// nearSegments is how many segments ahead of a running job a request may
// be and still wait for the job rather than restart it. A seek this close
// is cheaper to wait out than to restart.
const nearSegments = 3

// Job describes the stream's job.
func (s *Stream) Job() JobInfo {
	s.mu.Lock()
	defer s.mu.Unlock()
	j := s.job
	if j == nil {
		return JobInfo{}
	}
	info := JobInfo{State: JobRunning, From: j.from, Next: j.next, Encoded: s.at(j.next)}
	if w := j.workingLocked(); j.next > j.from && w > 0 {
		info.Speed = float64(s.at(j.next)-s.at(j.from)) / float64(w)
	}
	switch {
	case j.failed():
		info.State, info.Err = JobFailed, j.err
	case j.exited:
		info.State = JobDone
	case j.paused:
		info.State = JobPaused
	}
	if j.out != nil {
		info.Diagnostics = j.out.Diagnostics()
	}
	return info
}

// Close kills the job and removes the stream's segments. It waits until
// every job the stream started, including stopped ones, has exited.
func (s *Stream) Close() {
	s.mu.Lock()
	if s.closed != nil {
		s.mu.Unlock()
		<-s.closed
		return
	}
	s.closed = make(chan struct{})
	last := s.stopLocked()
	s.mu.Unlock()
	// Each job waits for its predecessor, including canceled jobs.
	if last != nil {
		<-last.done
	}
	_ = os.RemoveAll(s.dir)
	close(s.closed)
}

func (s *Stream) path(i int) string { return filepath.Join(s.dir, segmentName(i)) }

// audioPath is the path of the audio's segment i.
func (s *Stream) audioPath(i int) string { return filepath.Join(s.dir, audioName(i)) }

// textPath is the path of text track k's segment i.
func (s *Stream) textPath(k, i int) string { return filepath.Join(s.dir, textName(k, i)) }

// textSpan is the span that text segment i's cues are cut to, on the
// source's timestamps. It's normally the segment's own span. For the last
// segment it runs from the segment's start to the end of time, so it
// includes any cue running past the end of the video.
func (s *Stream) textSpan(i int) (from, to time.Duration) {
	sp := s.plan[i]
	from = sp.Start + s.spec.File.Start
	if i+1 == len(s.plan) {
		return from, math.MaxInt64
	}
	return from, from + sp.Duration
}

// startLocked replaces the running job with one starting at segment i.
func (s *Stream) startLocked(i int) *job {
	prev := s.stopLocked()
	ctx, cancel := context.WithCancel(context.Background())
	s.count++
	j := &job{seq: s.count, from: i, next: i, reading: i, cancel: cancel, done: make(chan struct{}), began: time.Now()}
	s.job = j
	go s.run(ctx, j, prev)
	return j
}

// stopLocked cancels the running job, if any.
func (s *Stream) stopLocked() *job {
	j := s.job
	if j != nil {
		j.cancel()
		s.job = nil
	}
	s.wakeLocked()
	return j
}

// readLocked records a request for segment i that the job serves. It
// resumes a paused job once the player has caught up with it.
func (s *Stream) readLocked(i int) {
	j := s.job
	if j == nil || i < j.from {
		return
	}
	j.reading = max(j.reading, i)
	if j.paused && s.leadLocked(j) < resumeLead {
		if err := j.out.Resume(); err != nil {
			slog.Debug("transcode: can't resume the job", "err", err)
		}
		j.paused, j.began = false, time.Now()
	}
}

// leadLocked is how far the job has encoded beyond the furthest segment the
// player has asked for.
func (s *Stream) leadLocked(j *job) time.Duration {
	return s.at(j.next) - s.at(j.reading)
}

// at is where segment i starts on the file's timeline. Past the last
// segment, it's the end of the timeline.
func (s *Stream) at(i int) time.Duration {
	if i >= len(s.plan) {
		last := s.plan[len(s.plan)-1]
		return last.Start + last.Duration
	}
	return s.plan[i].Start
}
