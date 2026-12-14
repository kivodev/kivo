package transcode

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"time"

	"github.com/mmcdole/kivo/internal/atomicfile"
	"github.com/mmcdole/kivo/internal/media"
	"github.com/mmcdole/kivo/internal/media/subtitle"
)

// job is one ffmpeg run, producing segments from one point onward.
type job struct {
	seq        int // the job's number among the stream's jobs
	from, next int // the first segment, and the next one it will produce
	reading    int // the furthest segment requested of the job since it started
	cancel     context.CancelFunc
	done       chan struct{} // closed once run exits and ffmpeg has released its resources
	exited     bool
	err        error        // set as the job exits
	out        media.Output // nil until ffmpeg has started
	paused     bool
	passed     bool // the job went past a segment without writing it, which has been logged
	// worked and began track the time ffmpeg has spent working, to measure
	// its speed. worked is the time before the last pause. began is when
	// the current stretch of work started, and is zero while paused.
	worked time.Duration
	began  time.Time
}

// JobState is the state of a stream's job.
type JobState string

// Job states. A stopped job (by a far seek or the stream's end) is gone, so
// it has no state.
const (
	JobRunning JobState = "running"
	JobPaused  JobState = "paused" // far enough ahead of the player
	JobDone    JobState = "done"   // reached the end of the file
	JobFailed  JobState = "failed"
)

// JobInfo describes the stream's job, for diagnostics and so the playback
// package can see why a stream failed.
type JobInfo struct {
	State      JobState // empty when there's no job
	From, Next int
	// Encoded is how far the job's segments reach on the file's timeline.
	Encoded time.Duration
	// Speed is how many seconds of media the job makes per second of work,
	// not counting pauses. 1.8 means 1.8× realtime. It's zero until the
	// first segment.
	Speed       float64
	Err         error // for a failed job, wraps ErrAcceleratorFailed or ErrJobFailed
	Diagnostics media.Diagnostics
}

// run runs one job. It starts ffmpeg at the job's first segment and
// appends each fragment the media package yields to its planned segment. A
// segment is renamed into place, and its waiters woken, as soon as the
// next segment's first fragment arrives. That way it's served without
// waiting for the segment after it. The matching text segment is written
// just before, from the cues read by then.
func (s *Stream) run(ctx context.Context, j, prev *job) {
	defer close(j.done)
	if prev != nil {
		// Wait for the replaced job to exit before spawning a new ffmpeg so
		// accelerator sessions and system resources are released first.
		<-prev.done
		if ctx.Err() != nil {
			s.mu.Lock()
			j.err, j.exited = ctx.Err(), true
			j.restLocked()
			s.wakeLocked()
			s.mu.Unlock()
			return
		}
		s.mu.Lock()
		j.began = time.Now()
		s.mu.Unlock()
	}
	start := time.Now()
	file := s.spec.File.ID
	slog.DebugContext(ctx, "transcode: job started", "file", file, "from", j.from, "at", s.plan[j.from].Start,
		"video", s.spec.Video.Codec, "accelerator", s.spec.Accelerator)
	rawErr := s.produce(ctx, j)
	s.mu.Lock()
	defer s.mu.Unlock()
	// EOF or catching up to cached output can end a job without filling
	// the requested gap. Retrying the same seek would loop forever.
	produced := j.next > j.from
	if rawErr == nil && !produced && !s.done[j.from] && ctx.Err() == nil {
		rawErr = fmt.Errorf("no output for segment %d", j.from)
	}
	err := s.spec.classify(rawErr, produced)
	attrs := []any{"file", file, "from", j.from, "to", j.next, "duration", time.Since(start).Round(time.Millisecond)}
	switch {
	case err == nil || stopped(err):
		slog.DebugContext(ctx, "transcode: job ended", attrs...)
	default:
		// Log the command line and ffmpeg's last output, so the failure can
		// be reproduced by hand.
		var d media.Diagnostics
		if j.out != nil {
			d = j.out.Diagnostics()
		}
		slog.WarnContext(ctx, "transcode: job failed", append(attrs, "accelerator", s.spec.Accelerator, "err", err, "command", d.Command, "stderr", d.Stderr)...)
	}
	j.err, j.exited = err, true
	j.restLocked()
	s.wakeLocked()
}

// classify reports ErrAcceleratorFailed when a busy or failing device
// produces no output, so the planner can retry on the CPU.
// An unreadable source, a timeout and a cancellation pass
// through unchanged. Any other error fails the job.
func (s Spec) classify(err error, produced bool) error {
	switch {
	case err == nil, stopped(err), errors.Is(err, media.ErrTimeout), errors.Is(err, media.ErrSourceUnreadable):
		return err
	case s.accelerated() && !produced && media.IsEncoderError(err):
		return fmt.Errorf("%w: %w", ErrAcceleratorFailed, err)
	default:
		return fmt.Errorf("%w: %w", ErrJobFailed, err)
	}
}

// errBeganEarly means a copied job's output began on a keyframe before the
// one its first segment begins at, so its first fragment holds part of the
// segment before. The job fails, and playback falls back.
var errBeganEarly = errors.New("copied output began before its first segment")

// produce runs ffmpeg from the job's first segment to the end of the file.
func (s *Stream) produce(ctx context.Context, j *job) error {
	req, text := s.buildRequest(j)
	out, err := s.t.deps.Media.Transcode(ctx, req)
	if err != nil {
		return err
	}
	defer out.Close()
	s.mu.Lock()
	j.out = out
	s.mu.Unlock()

	init, err := out.Init()
	if err != nil {
		return err
	}
	if err := s.writeInit(init); err != nil {
		return err
	}

	w := segmentWriter{s: s, j: j, out: out, text: text, cur: -1}
	defer w.close()
	for seg, err := range out.Segments() {
		if err != nil {
			return err
		}
		i := s.segmentOf(j, w.cur, seg)
		if i < j.from {
			return fmt.Errorf("%w: seeking to %v for segment %d at %v, it began at %v", errBeganEarly, req.Seek, j.from, s.plan[j.from].Start, seg.Start)
		}
		if i != w.cur {
			caughtUp, err := w.open(i)
			if err != nil || caughtUp {
				return err
			}
		}
		if err := w.write(seg); err != nil {
			return err
		}
		// Encoded video has one fragment per segment, so a segment is done
		// when its fragment is. A copied video segment ends only when the
		// next segment's first fragment arrives.
		if s.spec.encoded() {
			if err := w.commit(); err != nil {
				return err
			}
		}
	}
	return w.commit()
}

// buildRequest builds the media request and text subtitle writers for j.
func (s *Stream) buildRequest(j *job) (media.TranscodeRequest, []*textWriter) {
	req := media.TranscodeRequest{
		Path: s.spec.File.Path, Start: s.plan[j.from].Start, SegmentDuration: gridSegment,
		Seek:       s.seek(j),
		VideoTrack: s.spec.VideoTrack, Source: s.spec.Source, Video: s.spec.Video, Audio: s.spec.Audio,
		BurnIn: s.spec.BurnIn, Accelerator: s.spec.Accelerator, MuxedAudio: s.spec.MuxedAudio,
	}
	text := make([]*textWriter, len(s.spec.Text))
	for k, t := range s.spec.Text {
		text[k] = &textWriter{s: s, k: k, out: -1}
		if t.Path == "" {
			text[k].out = len(req.Text)
			req.Text = append(req.Text, media.CuesOut{Track: t.Track, Path: filepath.Join(s.dir, fmt.Sprintf("text-%d-%d.srt", j.seq, k))})
		}
	}
	return req, text
}

// segmentWriter owns the uncommitted temp files of the segment being written.
type segmentWriter struct {
	s    *Stream
	j    *job
	out  media.Output
	text []*textWriter
	cur  int
	f, a *os.File // video (or muxed) and optional split-audio temp files; nil when idle
}

// open commits any in-progress segment and opens temp files for segment i.
// caughtUp is true when segment i is already on disk.
func (w *segmentWriter) open(i int) (caughtUp bool, err error) {
	if err := w.commit(); err != nil {
		return false, err
	}
	w.cur = i
	w.s.mu.Lock()
	have := w.s.done[i]
	w.s.mu.Unlock()
	if have {
		return true, nil // caught up to segments already on disk
	}
	if w.f, err = os.CreateTemp(w.s.dir, "seg-*.tmp"); err != nil {
		return false, err
	}
	if w.s.spec.splitAudio() {
		if w.a, err = os.CreateTemp(w.s.dir, "seg-*.tmp"); err != nil {
			return false, err
		}
	}
	return false, nil
}

func (w *segmentWriter) write(seg media.Segment) error {
	if _, err := w.f.Write(seg.Data); err != nil {
		return err
	}
	if w.a != nil {
		if _, err := w.a.Write(seg.Audio); err != nil {
			return err
		}
	}
	return nil
}

// commit puts the segment being written in place, after its text.
func (w *segmentWriter) commit() error {
	if w.f == nil {
		return nil
	}
	for _, tw := range w.text {
		if err := tw.write(w.out, w.cur); err != nil {
			return err
		}
	}
	if err := w.s.commit(w.j, w.cur, w.f, w.a); err != nil {
		return err
	}
	w.f, w.a = nil, nil
	return nil
}

// close removes any uncommitted temp files on exit.
func (w *segmentWriter) close() {
	for _, t := range []*os.File{w.f, w.a} {
		if t != nil {
			t.Close()
			os.Remove(t.Name())
		}
	}
}

// seek is where a copied job's input seek goes, just past the keyframe its
// first segment begins at (media.TranscodeRequest's Seek). Encoded video
// seeks to its start.
func (s *Stream) seek(j *job) time.Duration {
	if s.spec.encoded() {
		return 0
	}
	return seekPast(s.spec.File, s.plan[j.from].Start)
}

// segmentOf returns the planned segment that a fragment belongs to. cur is
// the previous fragment's segment. Copied video yields one fragment per
// source keyframe, placed by its measured start. Encoded video yields
// exactly one fragment per grid segment, so fragments are counted instead.
// At NTSC rates, a fixed GOP's whole frames drift from the grid by a few
// milliseconds per segment, and over a long job that would push a
// fragment's start into the next grid step.
func (s *Stream) segmentOf(j *job, cur int, seg media.Segment) int {
	if !s.spec.encoded() {
		return segmentFor(s.plan, seg.Start)
	}
	if cur < 0 {
		return j.from
	}
	if cur+1 < len(s.plan) {
		return cur + 1
	}
	return cur
}

// textWriter writes one text track's segments for a job, from the cues
// its output reads or from the track's file.
//
// Cues arrive on the source's copied timestamps, which begin at the file's
// start time. That isn't zero in many MPEG-TS recordings. So each segment
// takes the cues in its span, shifted forward by that start, and cuts them
// to the span (subtitle.Segment). The cues keep their own times, just as
// the video keeps its timestamps, and the segment's timestamp map relates
// the two.
type textWriter struct {
	s      *Stream
	k      int         // the text track, in the spec's Text
	out    int         // the track's place in the job's request, or -1 when it's read from a file
	cues   []media.Cue // cues read so far that show in this segment or a later one
	broken bool        // the track couldn't be read, so the video goes on without it
}

// write puts segment i's text in place, from the cues read by then.
func (w *textWriter) write(out media.Output, i int) error {
	if w.out < 0 {
		return w.writeFile(i)
	}
	if !w.broken {
		cues, err := out.Cues(w.out)
		if err != nil {
			slog.Warn("transcode: text track unreadable", "file", w.s.spec.File.ID, "track", w.s.spec.Text[w.k].Track, "err", err)
			w.broken = true
		}
		w.cues = append(w.cues, cues...)
	}
	from, to := w.s.textSpan(i)
	b := subtitle.Segment(w.cues, from, to)
	w.cues = slices.DeleteFunc(w.cues, func(c media.Cue) bool { return c.End <= to })
	return atomicfile.Write(w.s.textPath(w.k, i), b)
}

// writeFile puts segment i's text in place from the track's file.
func (w *textWriter) writeFile(i int) error {
	from, to := w.s.textSpan(i)
	return atomicfile.Write(w.s.textPath(w.k, i), subtitle.Segment(w.s.fileCues[w.k], from, to))
}

// fileCues reads a text track's file and shifts its cues onto the file's
// source timestamps, where an embedded track's cues would be. If the
// file can't be read, the text track is left empty and the video goes on.
func fileCues(t TextTrack, start time.Duration) []media.Cue {
	b, err := subtitle.ReadFile(t.Path)
	var cues []media.Cue
	if err == nil {
		cues, err = subtitle.Cues(b, t.Format)
	}
	if err != nil {
		slog.Warn("transcode: subtitle file unreadable", "path", t.Path, "err", err)
		return nil
	}
	for i := range cues {
		cues[i].Start += start
		cues[i].End += start
	}
	return cues
}

// A job pauses once it's pauseLead ahead of the furthest segment the player
// has asked for, and resumes when the player is within resumeLead. A paused
// job keeps its process and its accelerator's session.
const (
	pauseLead  = 90 * time.Second
	resumeLead = 60 * time.Second
)

// commit renames a finished segment, and its audio when that's apart
// from the video, into place and wakes the waiting requests. It pauses the
// job once it's far enough ahead of the player.
func (s *Stream) commit(j *job, i int, f, a *os.File) error {
	if a != nil {
		if err := a.Close(); err != nil {
			return err
		}
		if err := os.Rename(a.Name(), s.audioPath(i)); err != nil {
			return err
		}
	}
	if err := f.Close(); err != nil {
		return err
	}
	if err := os.Rename(f.Name(), s.path(i)); err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.done[i] = true
	j.next = i + 1
	s.wakeLocked()
	if !j.paused && s.job == j && s.leadLocked(j) >= pauseLead {
		if err := j.out.Pause(); err != nil {
			slog.Debug("transcode: can't pause the job", "err", err)
		} else {
			j.paused = true
			j.restLocked()
		}
	}
	return nil
}

// errNoSplitAudio means a job's output didn't split its audio from its
// video the way the stream's playlists name it.
var errNoSplitAudio = errors.New("output's audio isn't split from its video as the playlists say")

// writeInit puts the init segments in place, only once. A stream keeps one
// rendition and one encoder, so every job's init segments are the same.
func (s *Stream) writeInit(init media.Init) error {
	s.mu.Lock()
	have := s.initDone
	s.mu.Unlock()
	if have {
		return nil
	}
	if s.spec.splitAudio() != (init.Audio != nil) {
		return errNoSplitAudio
	}
	// Jobs run serially. Publish audio before marking both files ready.
	if init.Audio != nil {
		if err := atomicfile.Write(filepath.Join(s.dir, audioInitName), init.Audio); err != nil {
			return err
		}
	}
	if err := atomicfile.Write(filepath.Join(s.dir, initName), init.Data); err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.initDone = true
	s.wakeLocked()
	return nil
}

// started waits for job j's first segment. It returns the job's error if
// the job ends without one.
func (s *Stream) started(ctx context.Context, j *job) error {
	for {
		s.mu.Lock()
		first, exited, err, changed := j.next > j.from, j.exited, j.err, s.changed
		s.mu.Unlock()
		switch {
		case first:
			return nil
		case exited:
			return err
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-changed:
		}
	}
}

// failed reports whether the job exited with a failure of its own. A
// failed job stays the stream's job, so requests report the failure and
// playback can step down instead of restarting it forever. A temporarily
// unreadable source or a cancellation isn't a failure, so the next request
// starts a new job.
func (j *job) failed() bool {
	return j.exited && jobFailure(j.err)
}

// jobFailure reports whether err is a job's own failure, as classify
// produces it: ErrJobFailed or ErrAcceleratorFailed.
func jobFailure(err error) bool {
	return errors.Is(err, ErrJobFailed) || errors.Is(err, ErrAcceleratorFailed)
}

// workingLocked is how long the job has spent encoding, not counting
// pauses.
func (j *job) workingLocked() time.Duration {
	if j.began.IsZero() {
		return j.worked
	}
	return j.worked + time.Since(j.began)
}

// restLocked stops counting the job's working time, when it pauses or
// exits.
func (j *job) restLocked() {
	j.worked, j.began = j.workingLocked(), time.Time{}
}

// stopped reports whether an error only means the job was stopped, by a
// far seek or the stream's end. It checks for the media
// package's own cancellation error as well as the context's.
func stopped(err error) bool {
	return errors.Is(err, context.Canceled) || errors.Is(err, media.ErrCancelled)
}
