package ffmpeg

import (
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/mmcdole/kivo/internal/media"
)

// TestRealEAC3FrameSamples probes E-AC-3 with short and full syncframes.
// ffmpeg writes three-block frames above 1024 kb/s and six-block frames at
// or below it, and MP4 packs short frames into full-length samples.
func TestRealEAC3FrameSamples(t *testing.T) {
	m := realMedia(t)
	ffmpegBin, _ := realTools(t)
	dir := t.TempDir()
	for _, c := range []struct {
		bitrate, container string
		want               int
	}{
		{"1536k", "mkv", 768},
		{"1536k", "mp4", 768},
		{"640k", "mkv", 1536},
		{"640k", "mp4", 1536},
	} {
		path := filepath.Join(dir, c.bitrate+"."+c.container)
		out, err := exec.Command(ffmpegBin, "-v", "error",
			"-f", "lavfi", "-i", "testsrc2=size=64x64:rate=10:duration=2",
			"-f", "lavfi", "-i", "sine=frequency=440:duration=2:sample_rate=48000",
			"-map", "0:v", "-map", "1:a", "-c:v", "libx264", "-preset", "ultrafast",
			"-c:a", "eac3", "-ac", "6", "-b:a", c.bitrate, path).CombinedOutput()
		if err != nil {
			t.Fatal(err, string(out))
		}
		res, err := m.Probe(t.Context(), path)
		if err != nil {
			t.Fatal(err)
		}
		if len(res.Tracks) != 2 || res.Tracks[1].Codec != media.EAC3 {
			t.Fatalf("%s: tracks %+v", path, res.Tracks)
		}
		if got := res.Tracks[1].FrameSamples; got != c.want {
			t.Errorf("%s: %d samples per frame, want %d", filepath.Base(path), got, c.want)
		}
		if got := res.Tracks[0].FrameSamples; got != 0 {
			t.Errorf("%s: video has %d samples per frame", filepath.Base(path), got)
		}
	}
}
