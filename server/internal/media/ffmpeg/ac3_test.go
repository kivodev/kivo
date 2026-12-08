package ffmpeg

import "testing"

// eac3Frame is an E-AC-3 syncframe header of size bytes, padded to size.
func eac3Frame(strmtyp, fscod, numblkscod byte, bsid byte, size int) []byte {
	words := size/2 - 1
	b := make([]byte, size)
	b[0], b[1] = 0x0B, 0x77
	b[2] = strmtyp<<6 | byte(words>>8)&7
	b[3] = byte(words)
	b[4] = fscod<<6 | numblkscod<<4
	b[5] = bsid << 3
	return b
}

func TestEAC3FrameSamples(t *testing.T) {
	cat := func(frames ...[]byte) []byte {
		var out []byte
		for _, f := range frames {
			out = append(out, f...)
		}
		return out
	}
	tests := []struct {
		name string
		in   []byte
		want int
	}{
		{"six blocks", eac3Frame(0, 0, 3, 16, 64), 1536},
		{"three blocks", eac3Frame(0, 0, 2, 16, 64), 768},
		{"two blocks", eac3Frame(0, 1, 1, 16, 64), 512},
		{"one block", eac3Frame(0, 0, 0, 16, 64), 256},
		{"reduced sample rate", eac3Frame(0, 3, 0, 16, 64), 1536},
		{"type 2 independent", eac3Frame(2, 0, 2, 16, 64), 768},
		{"dependent first", cat(eac3Frame(1, 0, 3, 16, 32), eac3Frame(0, 0, 1, 16, 64)), 512},
		{"only dependent", eac3Frame(1, 0, 2, 16, 64), 0},
		{"dependent cut short", eac3Frame(1, 0, 2, 16, 64)[:40], 0},
		{"ac3", eac3Frame(0, 0, 3, 8, 64), 0},
		{"bsid 10", eac3Frame(0, 0, 3, 10, 64), 0},
		{"no syncword", []byte{0, 0, 0, 0, 0, 0x80}, 0},
		{"short", []byte{0x0B, 0x77, 0, 0}, 0},
		{"empty", nil, 0},
		{"frame too small", []byte{0x0B, 0x77, 0, 1, 0x30, 0x80}, 0},
	}
	for _, tt := range tests {
		if got := parseEAC3FrameSamples(tt.in); got != tt.want {
			t.Errorf("%s: %d, want %d", tt.name, got, tt.want)
		}
	}
}

func FuzzEAC3FrameSamples(f *testing.F) {
	f.Add(eac3Frame(0, 0, 2, 16, 64))
	f.Add(append(eac3Frame(1, 0, 3, 16, 32), eac3Frame(0, 0, 1, 16, 64)...))
	f.Fuzz(func(t *testing.T, data []byte) {
		switch n := parseEAC3FrameSamples(data); n {
		case 0, 256, 512, 768, 1536:
		default:
			t.Fatalf("%d samples per frame", n)
		}
	})
}
