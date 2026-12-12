package mediaplan

import (
	"context"

	"github.com/mmcdole/kivo/internal/transcode"
)

// TranscodeSpec exposes the exact encoder input for tests without starting a job.
func (p *Planner) TranscodeSpec(ctx context.Context, plan *Plan) (transcode.Spec, error) {
	return runTranscode(ctx, p, plan, func(spec transcode.Spec) (transcode.Spec, error) {
		return spec, nil
	})
}
