// Handlers for sign-in sessions, API keys, cast tokens, device codes and invites.

package api

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/url"

	"rsc.io/qr"

	"github.com/mmcdole/kivo/internal/api/internal/gen"
	"github.com/mmcdole/kivo/internal/auth"
	"github.com/mmcdole/kivo/internal/id"
)

func (h *identityHandlers) CreateSession(ctx context.Context, req gen.CreateSessionRequestObject) (gen.CreateSessionResponseObject, error) {
	r := parseSignIn(ctx, req.Body)
	issued, err := h.auth.SignIn(ctx, r)
	if err != nil {
		return nil, err
	}
	return h.issued(ctx, issued), nil
}

// issued is a new session on the wire. A browser session gets the session
// cookie and the client cookie. An app session gets its token, which is
// shown only once, and the server's key.
func (h *identityHandlers) issued(ctx context.Context, is auth.IssuedSession) signInResponse {
	out := signInResponse{body: session(is.Session, is.Session.ID)}
	if is.Session.Kind != auth.SessionBrowser {
		out.body.Token = &is.Token
		out.body.ServerKey = ptr(h.serverKey())
		return out
	}
	out.cookies = append(out.cookies, h.sessionCookie(ctx, is.Token))
	if is.ClientID != "" {
		out.cookies = append(out.cookies, h.clientCookie(ctx, is.ClientID))
	}
	return out
}

// signInResponse is the 201 response to a sign-in. It writes itself because
// a browser sign-in needs two Set-Cookie headers, which a generated
// response can't send.
type signInResponse struct {
	body    gen.Session
	cookies []string
}

func (s signInResponse) write(w http.ResponseWriter) error {
	var buf bytes.Buffer
	if err := json.NewEncoder(&buf).Encode(s.body); err != nil {
		return err
	}
	w.Header().Set("Content-Type", "application/json")
	for _, c := range s.cookies {
		w.Header().Add("Set-Cookie", c)
	}
	w.WriteHeader(http.StatusCreated)
	_, err := buf.WriteTo(w)
	return err
}

func (s signInResponse) VisitCreateSessionResponse(w http.ResponseWriter) error    { return s.write(w) }
func (s signInResponse) VisitCompleteSetupResponse(w http.ResponseWriter) error    { return s.write(w) }
func (s signInResponse) VisitAcceptInviteLinkResponse(w http.ResponseWriter) error { return s.write(w) }
func (s signInResponse) VisitPollDeviceCodeResponse(w http.ResponseWriter) error   { return s.write(w) }

func (h *identityHandlers) DeleteCurrentSession(ctx context.Context, _ gen.DeleteCurrentSessionRequestObject) (gen.DeleteCurrentSessionResponseObject, error) {
	c := callerOf(ctx)
	if err := h.auth.SignOut(ctx, c.Caller); err != nil {
		return nil, err
	}
	var resp gen.DeleteCurrentSession204Response
	if c.cookie {
		resp.Headers.SetCookie = ptr(h.sessionCookie(ctx, ""))
	}
	return resp, nil
}

func (h *identityHandlers) ListSessions(ctx context.Context, req gen.ListSessionsRequestObject) (gen.ListSessionsResponseObject, error) {
	c := callerOf(ctx)
	user := c.User
	if req.Params.UserID != nil {
		user = *req.Params.UserID
	}
	list, err := h.auth.Sessions(ctx, c.Caller, user)
	if err != nil {
		return nil, err
	}
	out := gen.SessionList{Items: make([]gen.Session, len(list))}
	for i, s := range list {
		out.Items[i] = session(s, c.Session)
	}
	return gen.ListSessions200JSONResponse(out), nil
}

// DeleteOtherSessions signs the caller's user out everywhere except the
// calling session. Each other client's next request fails, and its
// live-events sockets close at once.
func (h *identityHandlers) DeleteOtherSessions(ctx context.Context, req gen.DeleteOtherSessionsRequestObject) (gen.DeleteOtherSessionsResponseObject, error) {
	if !req.Params.Except.Valid() {
		return nil, invalid("except is current", field("except", "invalid"))
	}
	if err := h.auth.SignOutOthers(ctx, callerOf(ctx).Caller); err != nil {
		return nil, err
	}
	return gen.DeleteOtherSessions204Response{}, nil
}

// UpdateSession renames a browser or app.
func (h *identityHandlers) UpdateSession(ctx context.Context, req gen.UpdateSessionRequestObject) (gen.UpdateSessionResponseObject, error) {
	c := callerOf(ctx)
	s, err := h.auth.RenameSession(ctx, c.Caller, req.ID, req.Body.Name)
	if err != nil {
		return nil, err
	}
	return gen.UpdateSession200JSONResponse(session(s, c.Session)), nil
}

// DeleteSession signs a browser or app out. Its next request fails, and
// its live-events sockets close at once.
func (h *identityHandlers) DeleteSession(ctx context.Context, req gen.DeleteSessionRequestObject) (gen.DeleteSessionResponseObject, error) {
	if err := h.auth.RevokeSession(ctx, callerOf(ctx).Caller, req.ID); err != nil {
		return nil, err
	}
	return gen.DeleteSession204Response{}, nil
}

// session is a session on the wire. current marks the caller's own
// session.
func session(s auth.Session, current id.ID) gen.Session {
	out := gen.Session{
		ID: s.ID, Kind: gen.SessionKind(s.Kind), Name: s.Name, CreatedAt: s.Created.UTC(), LastUsedAt: s.LastUsed.UTC(),
		Current: s.ID == current,
	}
	out.Device = clientDevice(s.Device)
	return out
}

func (h *identityHandlers) ListAPIKeys(ctx context.Context, _ gen.ListAPIKeysRequestObject) (gen.ListAPIKeysResponseObject, error) {
	keys, err := h.auth.APIKeys(ctx)
	if err != nil {
		return nil, err
	}
	return gen.ListAPIKeys200JSONResponse{Items: each(keys, apiKey)}, nil
}

func (h *identityHandlers) CreateAPIKey(ctx context.Context, req gen.CreateAPIKeyRequestObject) (gen.CreateAPIKeyResponseObject, error) {
	issued, err := h.auth.CreateAPIKey(ctx, callerOf(ctx).Caller, auth.NewAPIKey{Name: req.Body.Name})
	if err != nil {
		return nil, err
	}
	out := apiKey(issued.Key)
	out.Token = &issued.Token
	return gen.CreateAPIKey201JSONResponse(out), nil
}

// DeleteAPIKey revokes an API key. Its next request fails, and its
// live-events sockets close at once.
func (h *identityHandlers) DeleteAPIKey(ctx context.Context, req gen.DeleteAPIKeyRequestObject) (gen.DeleteAPIKeyResponseObject, error) {
	if err := h.auth.RevokeAPIKey(ctx, req.ID); err != nil {
		return nil, err
	}
	return gen.DeleteAPIKey204Response{}, nil
}

func apiKey(k auth.APIKey) gen.APIKey {
	out := gen.APIKey{ID: k.ID, Name: k.Name, CreatedAt: k.Created.UTC()}
	if !k.LastUsed.IsZero() {
		out.LastUsedAt = ptr(k.LastUsed.UTC())
	}
	return out
}

// CreateCastToken gives a Cast receiver a token to play as the caller's
// user. It includes the addresses the caller would use to reach the
// server.
func (h *identityHandlers) CreateCastToken(ctx context.Context, req gen.CreateCastTokenRequestObject) (gen.CreateCastTokenResponseObject, error) {
	c := callerOf(ctx)
	ip := requestOf(ctx).ip
	n := auth.NewCastToken{Name: req.Body.ReceiverName, Receiver: auth.CastReceiver(req.Body.ReceiverKind)}
	issued, err := h.auth.IssueCastToken(ctx, c.Caller, n)
	if err != nil {
		return nil, err
	}
	local, public := h.addresses(ip)
	urls := append([]string{}, local...)
	if public != "" {
		urls = append(urls, public)
	}
	return gen.CreateCastToken201JSONResponse{
		Token: issued.Token, ExpiresAt: issued.Expires.UTC(), ServerID: h.settings.ServerID(), Urls: urls,
	}, nil
}

// DeleteCurrentCastToken ends the caller's cast token. A receiver calls it
// as it closes.
func (h *identityHandlers) DeleteCurrentCastToken(ctx context.Context, _ gen.DeleteCurrentCastTokenRequestObject) (gen.DeleteCurrentCastTokenResponseObject, error) {
	if err := h.auth.RevokeCastToken(ctx, callerOf(ctx).Caller); err != nil {
		return nil, err
	}
	return gen.DeleteCurrentCastToken204Response{}, nil
}

// CreateDeviceCode starts a code for a device. The device polls for a
// session while a signed-in user looks the code up and approves or denies
// it.
func (h *identityHandlers) CreateDeviceCode(ctx context.Context, req gen.CreateDeviceCodeRequestObject) (gen.CreateDeviceCodeResponseObject, error) {
	b, r := req.Body, requestOf(ctx)
	start := auth.DeviceCodeStart{
		Name: b.Name, Kind: auth.SessionKind(deref(b.Kind)),
		ClientID: deref(b.ClientID), Device: r.device, RemoteIP: r.ip,
	}
	if start.Kind == auth.SessionBrowser { // a browser's client ID is its client cookie
		start.ClientID = browserClientID(ctx)
	}
	dl, err := h.auth.StartDeviceCode(ctx, start)
	if err != nil {
		return nil, err
	}
	return gen.CreateDeviceCode201JSONResponse{
		Code: dl.Code, Secret: dl.Secret, ExpiresAt: dl.Expires.UTC(), PollIntervalSeconds: int(dl.Interval.Seconds()), LinkURL: h.linkURL(r, dl.Code),
	}, nil
}

// linkURL is the web client's /link page for code, at the address the
// request reached the server by, with the server's ID.
func (h *identityHandlers) linkURL(r *request, code string) string {
	scheme := "http"
	if r.secure {
		scheme = "https"
	}
	query := url.Values{"code": {code}, "server": {h.settings.ServerID().String()}}
	link := url.URL{Scheme: scheme, Host: r.host, Path: h.basePath + "/link", RawQuery: query.Encode()}
	return link.String()
}

// qrScale is a QR module's size in pixels: about 450 pixels across for a
// link, which a phone reads from across a room on a TV.
const qrScale = 10

// GetDeviceCodeQr draws a waiting code's link as a QR code, for a device
// that can show an image but can't draw one. It encodes only the link
// createDeviceCode gives, never the caller's text.
func (h *identityHandlers) GetDeviceCodeQr(ctx context.Context, req gen.GetDeviceCodeQrRequestObject) (gen.GetDeviceCodeQrResponseObject, error) {
	r := requestOf(ctx)
	if err := h.auth.DeviceCodeWaiting(req.Code, r.ip); err != nil {
		return nil, err
	}
	code, err := qr.Encode(h.linkURL(r, req.Code), qr.M)
	if err != nil {
		return nil, err
	}
	code.Scale = qrScale
	png := code.PNG()
	return gen.GetDeviceCodeQr200ImagePngResponse{
		Body: bytes.NewReader(png), ContentLength: int64(len(png)),
		Headers: gen.GetDeviceCodeQr200ResponseHeaders{CacheControl: ptr("no-store")},
	}, nil
}

func (h *identityHandlers) PollDeviceCode(ctx context.Context, req gen.PollDeviceCodeRequestObject) (gen.PollDeviceCodeResponseObject, error) {
	issued, ok, err := h.auth.PollDeviceCode(ctx, req.Body.Secret, requestOf(ctx).ip)
	if err != nil {
		return nil, err
	}
	if !ok {
		return gen.PollDeviceCode202Response{}, nil
	}
	return h.issued(ctx, issued), nil
}

func (h *identityHandlers) GetDeviceCode(ctx context.Context, req gen.GetDeviceCodeRequestObject) (gen.GetDeviceCodeResponseObject, error) {
	pending, err := h.auth.LookUpDeviceCode(ctx, callerOf(ctx).Caller, req.Code, requestOf(ctx).ip)
	if err != nil {
		return nil, err
	}
	out := gen.GetDeviceCode200JSONResponse{Name: pending.Name, Nearby: pending.Nearby, StartedAt: pending.Started.UTC()}
	if pending.Platform != "" {
		out.Platform = ptr(gen.ClientPlatform(pending.Platform))
	}
	return out, nil
}

func (h *identityHandlers) ApproveDeviceCode(ctx context.Context, req gen.ApproveDeviceCodeRequestObject) (gen.ApproveDeviceCodeResponseObject, error) {
	if err := h.auth.ApproveDeviceCode(ctx, callerOf(ctx).Caller, req.Code, requestOf(ctx).ip); err != nil {
		return nil, err
	}
	return gen.ApproveDeviceCode204Response{}, nil
}

func (h *identityHandlers) DenyDeviceCode(ctx context.Context, req gen.DenyDeviceCodeRequestObject) (gen.DenyDeviceCodeResponseObject, error) {
	if err := h.auth.DenyDeviceCode(ctx, callerOf(ctx).Caller, req.Code, requestOf(ctx).ip); err != nil {
		return nil, err
	}
	return gen.DenyDeviceCode204Response{}, nil
}

func (h *identityHandlers) ListInvites(ctx context.Context, _ gen.ListInvitesRequestObject) (gen.ListInvitesResponseObject, error) {
	is, err := h.auth.Invites(ctx)
	if err != nil {
		return nil, err
	}
	return gen.ListInvites200JSONResponse{Items: each(is, invite)}, nil
}

func (h *identityHandlers) CreateInvite(ctx context.Context, req gen.CreateInviteRequestObject) (gen.CreateInviteResponseObject, error) {
	b := req.Body
	n := auth.NewInvite{Grants: parseGrants(b.LibraryAccess), Expires: b.ExpiresAt}
	if b.Limits != nil {
		n.Limits = parseLimits(*b.Limits)
	}
	c := callerOf(ctx)
	issued, err := h.auth.CreateInvite(ctx, c.Caller, n)
	if err != nil {
		return nil, err
	}
	out := invite(issued.Invite)
	out.Token = &issued.Token
	return gen.CreateInvite201JSONResponse(out), nil
}

func (h *identityHandlers) DeleteInvite(ctx context.Context, req gen.DeleteInviteRequestObject) (gen.DeleteInviteResponseObject, error) {
	if err := h.auth.RevokeInvite(ctx, req.ID); err != nil {
		return nil, err
	}
	return gen.DeleteInvite204Response{}, nil
}

func (h *identityHandlers) GetInviteLink(ctx context.Context, req gen.GetInviteLinkRequestObject) (gen.GetInviteLinkResponseObject, error) {
	inv, err := h.auth.InviteByToken(ctx, req.Token)
	if err != nil {
		return nil, err
	}
	return gen.GetInviteLink200JSONResponse{
		InvitedBy: inv.CreatedBy, ServerName: h.settings.Get().ServerName, ExpiresAt: inv.Expires.UTC(),
	}, nil
}

func (h *identityHandlers) AcceptInviteLink(ctx context.Context, req gen.AcceptInviteLinkRequestObject) (gen.AcceptInviteLinkResponseObject, error) {
	r := parseSignIn(ctx, req.Body)
	issued, err := h.auth.AcceptInvite(ctx, req.Token, r)
	if err != nil {
		return nil, err
	}
	return h.issued(ctx, issued), nil
}

func invite(i auth.Invite) gen.Invite {
	return gen.Invite{
		ID: i.ID, LibraryAccess: libraryAccess(i.Grants), Limits: userLimits(i.Limits),
		CreatedAt: i.Created.UTC(), ExpiresAt: i.Expires.UTC(),
	}
}
