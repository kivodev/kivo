package main

import (
	"context"
	"testing"
	"time"

	"github.com/mmcdole/kivo/internal/activity"
	"github.com/mmcdole/kivo/internal/config"
	"github.com/mmcdole/kivo/internal/media"
)

func TestStartupAcceleratorProblems(t *testing.T) {
	started := time.Unix(123, 0)
	cpu := media.Caps{Encoders: []media.EncoderCaps{{Codec: media.H264}}}
	gpu := []media.Caps{{Accelerator: "qsv:0"}}
	broken := []media.AcceleratorProblem{{Name: "NVIDIA GPU", Reason: media.NoDriver}}
	for _, tt := range []struct {
		name     string
		setting  string
		caps     media.Capabilities
		code     string
		severity activity.Severity
	}{
		{"not tested", "nvenc:0", media.Capabilities{}, "", 0},
		{"working GPU", config.AcceleratorAuto, media.Capabilities{Tested: true, CPU: cpu, Accelerators: gpu, Problems: broken}, "", 0},
		{"no working GPU", config.AcceleratorAuto, media.Capabilities{Tested: true, CPU: cpu, Problems: broken}, "gpuUnusable", activity.Warning},
		{"disabled", config.AcceleratorNone, media.Capabilities{Tested: true, CPU: cpu, Accelerators: gpu}, "noAccelerator", activity.Info},
		{"missing", "nvenc:0", media.Capabilities{Tested: true, CPU: cpu, Accelerators: gpu}, "acceleratorMissing", activity.Warning},
		{"CPU failed", config.AcceleratorAuto, media.Capabilities{Tested: true}, "cpuFailed", activity.Error},
	} {
		t.Run(tt.name, func(t *testing.T) {
			var got []activity.Problem
			reportAcceleratorProblems(t.Context(), tt.caps, tt.setting, started, func(_ context.Context, p activity.Problem) {
				got = append(got, p)
			})
			if tt.code == "" {
				if len(got) != 0 {
					t.Fatalf("unexpected problems: %+v", got)
				}
				return
			}
			if len(got) != 1 || got[0].Code != tt.code || got[0].Severity != tt.severity ||
				got[0].Component != "playback" || got[0].RaisedAt != started || got[0].Message == "" {
				t.Fatalf("expected %s at startup, got %+v", tt.code, got)
			}
		})
	}
}
