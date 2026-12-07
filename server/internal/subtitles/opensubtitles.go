package subtitles

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/mmcdole/kivo/internal/activity"
	"github.com/mmcdole/kivo/internal/config"
	"github.com/mmcdole/kivo/internal/egress"
	"github.com/mmcdole/kivo/internal/fault"
)

const (
	openSubtitlesAPI = "https://api.opensubtitles.com/api/v1"
	// openSubtitlesAgent names Kivo to OpenSubtitles, which requires an
	// application name and version.
	openSubtitlesAgent = "Kivo v1"

	day            = 24 * time.Hour
	ttlSearch      = day     // how long a search that found subtitles is cached
	ttlNoSubtitles = 7 * day // a search that found nothing isn't tried again for a week
	ttlNotFound    = day     // how long a search OpenSubtitles answered with not found is cached
	keepStale      = 30 * day

	spacing = 250 * time.Millisecond // the minimum time between requests

	loginRetry = time.Hour // a rejected account is tried again this often, in case it was fixed
)

var (
	// ErrNotConfigured means OpenSubtitles has no key, so it's unavailable
	// until an admin sets one.
	ErrNotConfigured = fault.Coded(fault.Unavailable, "notConfigured", "provider not configured")
	// ErrUnavailable means OpenSubtitles is down, is limiting our requests,
	// or rejected our key or account, and no cached search can stand in.
	// Try again later.
	ErrUnavailable = fault.New(fault.Unavailable, "provider unavailable")
	// ErrQuota means OpenSubtitles' downloads for the day are used up. A
	// *QuotaError says until when.
	ErrQuota = fault.Coded(fault.Unavailable, "quotaUsed", "download quota used up")
	// ErrNotFound means a subtitle language isn't valid, or a subtitle
	// result ID wasn't given by SearchSubtitles or is no longer on
	// OpenSubtitles.
	ErrNotFound = fault.New(fault.NotFound, "not found")
	// errLoginRejected means OpenSubtitles refused the account's username or
	// password.
	errLoginRejected = fmt.Errorf("%w: OpenSubtitles rejected the account", ErrUnavailable)
	// ErrKeyRejected means OpenSubtitles refuses the API key being checked.
	ErrKeyRejected = fault.New(fault.Invalid, "OpenSubtitles rejected the API key")
	// ErrAccountRejected means OpenSubtitles refuses the username or
	// password being checked.
	ErrAccountRejected = fault.New(fault.Invalid, "OpenSubtitles rejected the username or password")
)

// keyRefusal is the message of OpenSubtitles' 403 for an API key it doesn't
// know. It answers searches whatever the key.
const keyRefusal = "You cannot consume this service"

// QuotaError is ErrQuota with the time the quota resets. The time is zero
// when OpenSubtitles didn't say.
type QuotaError struct {
	Reset time.Time
}

func (e *QuotaError) Error() string {
	if e.Reset.IsZero() {
		return ErrQuota.Error()
	}
	return ErrQuota.Error() + " until " + e.Reset.UTC().Format(time.RFC3339)
}

func (e *QuotaError) Unwrap() error { return ErrQuota }

// getter is the egress client. Tests swap in a fake that answers the way
// OpenSubtitles does.
type getter interface {
	Get(ctx context.Context, url string, header http.Header) (egress.Response, error)
	Post(ctx context.Context, url string, header http.Header, body []byte) (egress.Response, error)
}

// openSubtitles is the server's client for the OpenSubtitles REST API. It
// spaces requests apart, sends none while it backs off after failures or a
// refused key, and caches searches. Downloads need a key. More than a
// handful of downloads a day also need an account to sign in with.
type openSubtitles struct {
	get      getter
	limit    *egress.Limiter // paces requests and tracks outages
	problems activity.ProblemSink

	mu       sync.Mutex
	acct     *account                // the account for the settings' credentials
	searches map[string]cachedSearch // keyed by query
}

// cachedSearch is a search's results. They're kept for keepStale after
// they expire, so they can be served while OpenSubtitles is down.
type cachedSearch struct {
	results []SubtitleResult
	expires time.Time
}

// account holds the credentials from the settings, the sign-in token, and
// the download quota OpenSubtitles last reported for them.
type account struct {
	key, user, password string

	mu            sync.Mutex
	token         string    // the token from signing in, when there's an account
	remaining     int       // downloads left today; -1 until OpenSubtitles reports it
	reset         time.Time // when the quota resets
	loginRejected time.Time // when OpenSubtitles last refused the account; zero once it accepts it
}

func newOpenSubtitles(problems activity.ProblemSink) *openSubtitles {
	return &openSubtitles{get: egress.New(), limit: &egress.Limiter{Every: spacing}, problems: problems, searches: map[string]cachedSearch{}}
}

// account returns the account for the credentials in st, or nil if there's
// no key. Changed credentials get a new account, which signs in again. A
// new key is tried at once, even if the previous key was refused.
func (o *openSubtitles) account(st config.Settings) *account {
	if st.OpenSubtitlesKey == "" {
		return nil
	}
	o.mu.Lock()
	defer o.mu.Unlock()
	if a := o.acct; a == nil || a.key != st.OpenSubtitlesKey || a.user != st.OpenSubtitlesUsername || a.password != st.OpenSubtitlesPassword {
		if a != nil && a.key != st.OpenSubtitlesKey {
			o.limit.Recovered()
		}
		o.acct = &account{key: st.OpenSubtitlesKey, user: st.OpenSubtitlesUsername, password: st.OpenSubtitlesPassword, remaining: -1}
	}
	return o.acct
}

func (a *account) header() http.Header {
	return http.Header{"Api-Key": {a.key}, "User-Agent": {openSubtitlesAgent}, "Accept": {"application/json"}}
}

type osDownload struct {
	Link         string `json:"link"`
	FileName     string `json:"file_name"`
	Remaining    int    `json:"remaining"`
	ResetTimeUTC string `json:"reset_time_utc"`
}

// download fetches a subtitle file by OpenSubtitles' file ID. Once the
// day's quota is known to be used up, it refuses without sending a
// request.
func (o *openSubtitles) download(ctx context.Context, a *account, file int) (name string, data []byte, err error) {
	a.mu.Lock()
	if a.remaining == 0 && time.Now().Before(a.reset) {
		reset := a.reset
		a.mu.Unlock()
		return "", nil, &QuotaError{Reset: reset}
	}
	a.mu.Unlock()
	body, _ := json.Marshal(map[string]int{"file_id": file})
	var resp egress.Response
	for attempt := range 2 {
		h := a.header()
		h.Set("Content-Type", "application/json")
		tok, err := o.login(ctx, a)
		if err != nil {
			return "", nil, err
		}
		if tok != "" {
			h.Set("Authorization", "Bearer "+tok)
		}
		resp, err = o.post(ctx, openSubtitlesAPI+"/download", h, body)
		if err != nil {
			return "", nil, err
		}
		if resp.Status != http.StatusUnauthorized || tok == "" || attempt > 0 {
			break
		}
		// Account tokens expire after ~24h; sign in once and retry.
		a.mu.Lock()
		if a.token == tok {
			a.token = ""
		}
		a.mu.Unlock()
	}
	var d osDownload
	_ = json.Unmarshal(resp.Body, &d)
	reset, _ := time.Parse(time.RFC3339, d.ResetTimeUTC)
	switch resp.Status {
	case http.StatusOK:
	case http.StatusNotAcceptable: // the quota is used up
		a.setQuota(0, reset)
		return "", nil, &QuotaError{Reset: reset}
	case http.StatusNotFound, http.StatusGone:
		return "", nil, fmt.Errorf("%w: subtitle file %d", ErrNotFound, file)
	case http.StatusForbidden:
		return "", nil, o.reject()
	case http.StatusUnauthorized:
		a.mu.Lock()
		a.token = "" // sign in again next time, in case the token expired
		a.mu.Unlock()
		return "", nil, fmt.Errorf("the OpenSubtitles download answered %d", resp.Status)
	default:
		return "", nil, fmt.Errorf("the OpenSubtitles download answered %d", resp.Status)
	}
	a.setQuota(d.Remaining, reset)
	if !strings.HasPrefix(d.Link, "https://") {
		return "", nil, errors.New("the OpenSubtitles download has no link")
	}
	got, err := o.get.Get(ctx, d.Link, http.Header{"User-Agent": {openSubtitlesAgent}})
	if err != nil {
		return "", nil, err
	}
	if got.Status != http.StatusOK || len(got.Body) == 0 {
		return "", nil, fmt.Errorf("subtitle file link answered %d", got.Status)
	}
	return d.FileName, got.Body, nil
}

func (a *account) setQuota(remaining int, reset time.Time) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.remaining = remaining
	if reset.IsZero() {
		reset = time.Now().Add(day)
	}
	a.reset = reset
}

// rejected is when OpenSubtitles last refused the account, or zero.
func (a *account) rejected() time.Time {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.loginRejected
}

// login signs in once, when an account is configured, to get the account's
// larger download quota. A refused account isn't tried again for
// loginRetry. Changed credentials make a new account, which tries at once.
func (o *openSubtitles) login(ctx context.Context, a *account) (string, error) {
	a.mu.Lock()
	tok, refused := a.token, a.loginRejected
	a.mu.Unlock()
	if a.user == "" || tok != "" {
		return tok, nil
	}
	if !refused.IsZero() && time.Since(refused) < loginRetry {
		return "", errLoginRejected
	}
	h := a.header()
	h.Set("Content-Type", "application/json")
	body, _ := json.Marshal(map[string]string{"username": a.user, "password": a.password})
	resp, err := o.post(ctx, openSubtitlesAPI+"/login", h, body)
	if err != nil {
		return "", err
	}
	if resp.Status == http.StatusForbidden {
		return "", o.reject()
	}
	if resp.Status == http.StatusUnauthorized || resp.Status == http.StatusBadRequest {
		a.mu.Lock()
		if a.loginRejected.IsZero() {
			slog.ErrorContext(ctx, "subtitles: OpenSubtitles rejected the account")
		}
		a.loginRejected = time.Now()
		since := a.loginRejected
		a.mu.Unlock()
		activity.Record(o.problems, ctx, activity.Problem{
			Component: "subtitles", Code: "openSubtitlesAccountRejected", Severity: activity.Error, RaisedAt: since,
			Message: "OpenSubtitles rejected the account's username or password. Subtitle downloads are paused.",
		})
		return "", errLoginRejected
	}
	var r struct {
		Token string `json:"token"`
	}
	if resp.Status != http.StatusOK || json.Unmarshal(resp.Body, &r) != nil || r.Token == "" {
		return "", fmt.Errorf("login: status %d", resp.Status)
	}
	a.mu.Lock()
	a.token, a.loginRejected = r.Token, time.Time{}
	a.mu.Unlock()
	return r.Token, nil
}

// check asks OpenSubtitles whether it accepts key, and user and password
// when there's a user, by signing in. It returns ErrKeyRejected or
// ErrAccountRejected when it refuses them, and ErrUnavailable when it can't
// say. It asks even while requests are backed off, and leaves the outage
// and the saved account as they are.
func (o *openSubtitles) check(ctx context.Context, key, user, password string) error {
	if err := o.limit.Wait(ctx); err != nil {
		return err
	}
	h := (&account{key: key}).header()
	h.Set("Content-Type", "application/json")
	body, _ := json.Marshal(map[string]string{"username": user, "password": password})
	resp, err := o.get.Post(ctx, openSubtitlesAPI+"/login", h, body)
	switch {
	case ctx.Err() != nil:
		return ctx.Err()
	case err != nil:
		return fmt.Errorf("%w: OpenSubtitles: %w", ErrUnavailable, err)
	case resp.Status == http.StatusForbidden && strings.Contains(string(resp.Body), keyRefusal):
		return fault.About(ErrKeyRejected, fault.Field{Name: "/openSubtitlesKey", Code: "invalid"})
	case resp.Status == http.StatusOK:
		return nil
	case resp.Status == http.StatusUnauthorized || resp.Status == http.StatusBadRequest:
		if user == "" {
			return nil // the key was accepted, and there's no account to sign in
		}
		return fault.About(ErrAccountRejected, fault.Field{Name: "/openSubtitlesPassword", Code: "invalid"})
	}
	return fmt.Errorf("%w: the OpenSubtitles sign-in answered %d", ErrUnavailable, resp.Status)
}

// post sends one POST through OpenSubtitles' spacing and outage rules.
func (o *openSubtitles) post(ctx context.Context, u string, h http.Header, body []byte) (egress.Response, error) {
	if err := o.down(); err != nil {
		return egress.Response{}, err
	}
	if err := o.limit.Wait(ctx); err != nil {
		return egress.Response{}, err
	}
	resp, err := o.get.Post(ctx, u, h, body)
	switch {
	case ctx.Err() != nil:
		return egress.Response{}, ctx.Err()
	case err != nil:
		return egress.Response{}, o.failed(0, err)
	case resp.Status == http.StatusTooManyRequests || resp.Status >= 500:
		return egress.Response{}, o.failed(resp.RetryAfter(), fmt.Errorf("status %d", resp.Status))
	}
	o.limit.Recovered()
	return resp, nil
}

// down returns ErrUnavailable while requests to OpenSubtitles are backed
// off. Once that time passes, the next request is a trial.
func (o *openSubtitles) down() error {
	out := o.limit.Outage()
	if !time.Now().Before(out.Until) {
		return nil
	}
	cause := "resting after failures"
	if out.Rejected {
		cause = "the API key was rejected"
	}
	return fmt.Errorf("%w: OpenSubtitles until %s: %s", ErrUnavailable, out.Until.Format(time.RFC3339), cause)
}

// failed records an outage. Requests stop until a backoff, or
// OpenSubtitles' Retry-After, passes.
func (o *openSubtitles) failed(after time.Duration, cause error) error {
	out := o.limit.Failed(time.Now(), after)
	slog.Warn("subtitles: OpenSubtitles unavailable", "until", out.Until, "err", cause)
	activity.Record(o.problems, context.Background(), activity.Problem{
		Component: "subtitles", Code: "openSubtitlesUnavailable", Severity: activity.Warning, RaisedAt: out.Since,
		Message: "OpenSubtitles isn't responding. Subtitle search and downloads are paused.",
	})
	return fmt.Errorf("%w: OpenSubtitles until %s: %w", ErrUnavailable, out.Until.Format(time.RFC3339), cause)
}

// reject pauses requests when OpenSubtitles refused our key, and raises a
// problem.
func (o *openSubtitles) reject() error {
	out := o.limit.Rejected(time.Now())
	slog.Error("subtitles: OpenSubtitles rejected the API key")
	activity.Record(o.problems, context.Background(), activity.Problem{
		Component: "subtitles", Code: "openSubtitlesKeyRejected", Severity: activity.Error, RaisedAt: out.Since,
		Message: "OpenSubtitles rejected the API key. Subtitle search and downloads are paused.",
	})
	return fmt.Errorf("%w: OpenSubtitles until %s: the API key was rejected", ErrUnavailable, out.Until.Format(time.RFC3339))
}

// refused says what OpenSubtitles refuses of the credentials in st: "key",
// "account", or "" while it refuses neither.
func (o *openSubtitles) refused(st config.Settings) string {
	a := o.account(st)
	switch {
	case a == nil:
		return ""
	case o.limit.Outage().Rejected:
		return "key"
	case !a.rejected().IsZero():
		return "account"
	}
	return ""
}

// Refused says what OpenSubtitles refuses of the saved credentials: "key",
// "account", or "" while it refuses neither.
func (s *Service) Refused() string {
	return s.openSubtitles.refused(s.deps.Settings.Get())
}
