package ffmpeg

// parseEAC3FrameSamples is the samples per syncframe of the first independent
// substream in raw E-AC-3: 1536, 768, 512 or 256. It's zero when b doesn't
// start with E-AC-3 syncframes or holds no independent one.
func parseEAC3FrameSamples(b []byte) int {
	for len(b) >= 6 {
		if b[0] != 0x0B || b[1] != 0x77 || b[5]>>3 <= 10 {
			return 0
		}
		size := ((int(b[2]&7)<<8 | int(b[3])) + 1) * 2
		if size < 6 {
			return 0
		}
		if b[2]>>6 != 1 { // not a dependent substream
			if b[4]>>6 == 3 { // a reduced sample rate always has six blocks
				return 6 * 256
			}
			return [4]int{1, 2, 3, 6}[(b[4]>>4)&3] * 256
		}
		if size > len(b) {
			return 0
		}
		b = b[size:]
	}
	return 0
}
