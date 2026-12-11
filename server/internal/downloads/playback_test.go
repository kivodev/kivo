package downloads

import (
	"testing"

	"github.com/mmcdole/kivo/internal/mediaplan/plantest"
	"github.com/mmcdole/kivo/internal/playback"
)

// These integration checks exercise both services with the same catalog,
// preferences and transcode capacity.
func (f *fixture) playback() *playback.Service {
	return playback.New(f.Builder.DB, playback.Deps{
		Catalog: f.Builder.Catalog, Users: f.Users, Auth: f.Auth, Userstate: f.State, Transcoder: f.Transcoder, Settings: f.Cfg, Markers: f.Markers,
		Activity: f.Activity, Planner: f.dl.deps.Planner, Previews: f.Previews, Accelerators: f.Accel, Events: f.Bus,
	})
}

func (f *fixture) streamMovie(t *testing.T, title string) error {
	svc := f.playback()
	started, err := svc.Start(ctx, f.Caller, f.Viewer, playback.StartRequest{Work: f.HDRMovie(title).Work, Caps: plantest.Browser, ClientIP: plantest.LAN})
	if err == nil {
		t.Cleanup(func() {
			if err := svc.Stop(ctx, f.Caller, f.Viewer, started.ID, playback.StopRequest{}); err != nil {
				t.Error(err)
			}
		})
	}
	return err
}
