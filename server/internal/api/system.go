package api

import (
	"context"
	"encoding/base64"
	"net/netip"

	"github.com/mmcdole/kivo/internal/api/internal/gen"
	"github.com/mmcdole/kivo/internal/auth"
	"github.com/mmcdole/kivo/internal/config"
	"github.com/mmcdole/kivo/internal/playback"
	"github.com/mmcdole/kivo/internal/scan"
	kivoversion "github.com/mmcdole/kivo/internal/version"
)

func (h *handlers) GetSetup(ctx context.Context, _ gen.GetSetupRequestObject) (gen.GetSetupResponseObject, error) {
	need, err := h.deps.Auth.NeedsSetup(ctx)
	if err != nil {
		return nil, err
	}
	return gen.GetSetup200JSONResponse{Required: need, ServerName: h.deps.Settings.Get().ServerName}, nil
}

func (h *handlers) CompleteSetup(ctx context.Context, req gen.CompleteSetupRequestObject) (gen.CompleteSetupResponseObject, error) {
	r := parseSignIn(ctx, req.Body)
	issued, err := h.deps.Auth.Setup(ctx, r)
	if err != nil {
		return nil, err
	}
	return h.issued(ctx, issued), nil
}

// GetServer returns the server's info. Anyone may see the basics. A
// signed-in client also gets what it needs to reach the server and play,
// and an admin gets the newer release, if one is out.
func (h *handlers) GetServer(ctx context.Context, req gen.GetServerRequestObject) (gen.GetServerResponseObject, error) {
	out := h.serverInfo()
	proof, err := h.proof(ctx, req.Params)
	if err != nil {
		return nil, err
	}
	out.Proof = proof
	if callerOf(ctx).User.IsZero() {
		return gen.GetServer200JSONResponse(out), nil
	}
	local, public := h.addresses(requestOf(ctx).ip)
	out.LocalUrls = &local
	if public != "" {
		out.PublicURL = &public
	}
	ladder := []gen.QualityRung{}
	for _, r := range playback.Ladder() {
		ladder = append(ladder, gen.QualityRung{BitrateBps: int64(r.Bitrate), Height: r.Height})
	}
	out.QualityLadder = &ladder
	if r, ok := h.deps.Release.Newer(); ok {
		v, err := h.viewerOf(ctx, callerOf(ctx).Caller)
		if err != nil {
			return nil, err
		}
		if v.Admin() {
			out.NewRelease = &gen.NewRelease{Version: r.Version, URL: r.URL}
		}
	}
	return gen.GetServer200JSONResponse(out), nil
}

// proof is the server's answer to a probe's challenge, signed by its
// identity key. It is nil if the probe has no challenge.
func (h *handlers) proof(ctx context.Context, p gen.GetServerParams) (*gen.ServerProof, error) {
	if p.Challenge == nil {
		return nil, nil
	}
	challenge, err := base64.RawURLEncoding.DecodeString(*p.Challenge)
	if err != nil || len(challenge) < 16 || len(challenge) > 64 {
		return nil, invalid("challenge: 16 to 64 bytes, base64url without padding", field("challenge", "invalid"))
	}
	req := requestOf(ctx)
	if len(req.host) > maxProbeHost {
		return nil, nil
	}
	claim := auth.ProbeClaim{Challenge: challenge, ServerID: h.deps.Settings.ServerID().String(), Host: req.host, Local: h.deps.Settings.Get().IsLocal(req.ip)}
	sig, err := auth.SignProbe(h.deps.Settings.ServerKey(), claim)
	if err != nil {
		return nil, err
	}
	return &gen.ServerProof{
		Signature: base64.RawURLEncoding.EncodeToString(sig), Host: claim.Host, Local: claim.Local,
	}, nil
}

// serverKey is the server's public identity key as an app keeps it: the
// uncompressed X9.63 point, base64url.
func (h *handlers) serverKey() string {
	// A P-256 public key always encodes.
	b, _ := h.deps.Settings.ServerKey().PublicKey.Bytes()
	return base64.RawURLEncoding.EncodeToString(b)
}

// maxProbeHost is the longest host a proof names, which is a DNS name and
// a port.
const maxProbeHost = 255

// castProtocol is the version of the contract between Cast senders, the
// Cast receiver and the server, which ServerInfo states.
const castProtocol = 3

// serverInfo is the server as anyone may see it, even signed out. It
// gives the server's ID, name, version, the oldest app it supports and
// its cast protocol.
func (s *Server) serverInfo() gen.ServerInfo {
	return gen.ServerInfo{
		ID: s.deps.Settings.ServerID(), Name: s.deps.Settings.Get().ServerName, Version: s.deps.Version,
		MinAppVersion: ptr(kivoversion.MinApp), CastProtocol: ptr(castProtocol),
	}
}

// addresses lists the server's URLs for a client at ip. The local URLs
// come first, with the client's own network ahead of the others. The
// public URL comes last, if one is set.
func (s *Server) addresses(ip netip.Addr) (local []string, public string) {
	return s.deps.Discovery.LocalURLs(ip), s.deps.Settings.Get().PublicURL
}

func (h *handlers) GetHealth(context.Context, gen.GetHealthRequestObject) (gen.GetHealthResponseObject, error) {
	if h.stopping.Load() {
		return gen.GetHealth503JSONResponse{Status: "stopping"}, nil
	}
	return gen.GetHealth200JSONResponse{Status: "ok"}, nil
}

func (h *handlers) GetSettings(context.Context, gen.GetSettingsRequestObject) (gen.GetSettingsResponseObject, error) {
	return gen.GetSettings200JSONResponse(h.settings()), nil
}

func (h *handlers) UpdateSettings(ctx context.Context, req gen.UpdateSettingsRequestObject) (gen.UpdateSettingsResponseObject, error) {
	b := req.Body
	// Changed OpenSubtitles credentials are saved only once it accepts them.
	next := h.deps.Settings.Get()
	set(&next.OpenSubtitlesKey, b.OpenSubtitlesKey)
	set(&next.OpenSubtitlesUsername, b.OpenSubtitlesUsername)
	set(&next.OpenSubtitlesPassword, b.OpenSubtitlesPassword)
	if err := h.deps.Subtitles.CheckCredentials(ctx, next.OpenSubtitlesKey, next.OpenSubtitlesUsername, next.OpenSubtitlesPassword); err != nil {
		return nil, err
	}
	err := h.deps.Settings.Update(ctx, func(st *config.Settings) error {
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
	return gen.UpdateSettings200JSONResponse(h.settings()), nil
}

// settings is the saved settings, with what OpenSubtitles refuses of its
// credentials.
func (h *handlers) settings() gen.Settings {
	st := h.deps.Settings.Get()
	return gen.Settings{
		OpenSubtitlesRefused: optAs[gen.SettingsOpenSubtitlesRefused](h.deps.Subtitles.Refused()),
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

// ListAccelerators lists the accelerators that passed, followed by those
// that can't be used, each with its problem.
func (h *handlers) ListAccelerators(context.Context, gen.ListAcceleratorsRequestObject) (gen.ListAcceleratorsResponseObject, error) {
	caps := h.deps.Accelerators.Capabilities()
	out := gen.AcceleratorList{Tested: caps.Tested, Items: []gen.Accelerator{}}
	for _, a := range caps.Accelerators {
		item := gen.Accelerator{
			ID: string(a.Accelerator), Backend: gen.AcceleratorBackend(a.Backend), Name: a.Name,
			Encoders: []gen.AcceleratorEncoder{}, Decoders: []gen.AcceleratorFormat{},
			ToneMap: optAs[gen.ProcessedOn](a.ToneMap), BurnIn: optAs[gen.ProcessedOn](a.BurnIn),
		}
		for _, e := range a.Encoders {
			item.Encoders = append(item.Encoders, gen.AcceleratorEncoder{Codec: gen.EncoderCodec(e.Codec)})
		}
		for _, f := range a.Decoders {
			item.Decoders = append(item.Decoders, gen.AcceleratorFormat{Codec: string(f.Codec), BitDepth: f.BitDepth})
		}
		out.Items = append(out.Items, item)
	}
	for _, p := range caps.Problems {
		out.Items = append(out.Items, gen.Accelerator{
			ID: string(p.Accelerator), Backend: gen.AcceleratorBackend(p.Backend), Name: p.Name,
			Encoders: []gen.AcceleratorEncoder{}, Decoders: []gen.AcceleratorFormat{},
			Problem: &gen.AcceleratorProblem{Reason: gen.AcceleratorProblemReason(p.Reason), Detail: opt(p.Detail)},
		})
	}
	return gen.ListAccelerators200JSONResponse(out), nil
}

// ListDirectories browses the server's folders for the library folder
// picker, from where it starts when no path is given.
func (h *handlers) ListDirectories(_ context.Context, req gen.ListDirectoriesRequestObject) (gen.ListDirectoriesResponseObject, error) {
	var dirs []scan.Directory
	if path := deref(req.Params.Path); path == "" {
		dirs = scan.PickerStarts()
	} else {
		var found bool
		var err error
		if dirs, found, err = scan.Directories(path); err != nil {
			return nil, err
		}
		if !found {
			return nil, errNotFound
		}
	}
	items := make([]gen.Directory, len(dirs))
	for i, d := range dirs {
		items[i] = gen.Directory{Name: d.Name, Path: d.Path}
	}
	return gen.ListDirectories200JSONResponse{Items: items}, nil
}
