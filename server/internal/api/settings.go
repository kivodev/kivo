package api

import (
	"context"

	"github.com/mmcdole/kivo/internal/api/internal/gen"
	"github.com/mmcdole/kivo/internal/config"
)

func (h *adminHandlers) GetServerSettings(context.Context, gen.GetServerSettingsRequestObject) (gen.GetServerSettingsResponseObject, error) {
	return gen.GetServerSettings200JSONResponse(h.currentSettings()), nil
}

func (h *adminHandlers) UpdateServerSettings(ctx context.Context, req gen.UpdateServerSettingsRequestObject) (gen.UpdateServerSettingsResponseObject, error) {
	b := req.Body
	// Changed OpenSubtitles credentials are saved only once it accepts them.
	next := h.settings.Get()
	set(&next.OpenSubtitlesKey, b.OpenSubtitlesKey)
	set(&next.OpenSubtitlesUsername, b.OpenSubtitlesUsername)
	set(&next.OpenSubtitlesPassword, b.OpenSubtitlesPassword)
	if err := h.subtitles.CheckCredentials(ctx, next.OpenSubtitlesKey, next.OpenSubtitlesUsername, next.OpenSubtitlesPassword); err != nil {
		return nil, err
	}
	err := h.settings.Update(ctx, func(st *config.Settings) error {
		set(&st.ServerName, b.ServerName)
		set(&st.MetadataLanguage, b.MetadataLanguage)
		set(&st.ContentRatingCountry, b.ContentRatingCountry)
		set(&st.PlayedThreshold, b.PlayedThreshold)
		set(&st.OpenSubtitlesKey, b.OpenSubtitlesKey)
		set(&st.OpenSubtitlesUsername, b.OpenSubtitlesUsername)
		set(&st.OpenSubtitlesPassword, b.OpenSubtitlesPassword)
		set(&st.FileWatching, b.FileWatching)
		set(&st.RescanEvery, b.RescanEveryMinutes)
		set(&st.LocalNetworks, b.LocalNetworks)
		set(&st.Accelerator, b.Accelerator)
		set(&st.VideoTranscodeLimit, b.VideoTranscodeLimit)
		set(&st.MaintenanceStart, b.MaintenanceStartHour)
		set(&st.MaintenanceEnd, b.MaintenanceEndHour)
		set(&st.PreviewsAtOnce, b.PreviewsAtOnce)
		set(&st.MarkersAtOnce, b.MarkersAtOnce)
		set(&st.PublicURL, b.PublicURL)
		set(&st.RemoteQualityCap, b.RemoteQualityCapBps)
		return nil
	})
	if err != nil {
		return nil, err
	}
	return gen.UpdateServerSettings200JSONResponse(h.currentSettings()), nil
}

// settings is the saved settings, with what OpenSubtitles refuses of its
// credentials.
func (h *adminHandlers) currentSettings() gen.ServerSettings {
	st := h.settings.Get()
	return gen.ServerSettings{
		OpenSubtitlesRefused: optAs[gen.ServerSettingsOpenSubtitlesRefused](h.subtitles.Refused()),
		ServerName:           st.ServerName, MetadataLanguage: st.MetadataLanguage, ContentRatingCountry: st.ContentRatingCountry,
		PlayedThreshold: st.PlayedThreshold, OpenSubtitlesKey: st.OpenSubtitlesKey,
		OpenSubtitlesUsername: st.OpenSubtitlesUsername, OpenSubtitlesPasswordSet: st.OpenSubtitlesPassword != "",
		FileWatching: st.FileWatching, RescanEveryMinutes: st.RescanEvery, LocalNetworks: nonNil(st.LocalNetworks),
		Accelerator: st.Accelerator, VideoTranscodeLimit: st.VideoTranscodeLimit,
		MaintenanceStartHour: st.MaintenanceStart, MaintenanceEndHour: st.MaintenanceEnd, PreviewsAtOnce: st.PreviewsAtOnce, MarkersAtOnce: st.MarkersAtOnce,
		PublicURL: st.PublicURL, RemoteQualityCapBps: st.RemoteQualityCap,
	}
}

// set applies a field with merge semantics. The field changes only when
// it is present.
func set[T any](dst *T, v *T) {
	if v != nil {
		*dst = *v
	}
}
