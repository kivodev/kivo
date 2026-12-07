//go:build !linux && !windows

package ffmpeg

import "github.com/mmcdole/kivo/internal/media"

// findDevices finds nothing. Accelerators are supported on Linux and Windows.
func (r *Runner) findDevices() ([]foundDevice, []media.AcceleratorProblem) {
	return nil, nil
}
