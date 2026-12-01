package egress

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"sync"
	"time"

	"github.com/mmcdole/kivo/internal/health"
)

// The rests a service is given. After failures in a row, it rests for
// firstBackoff, doubling up to maxBackoff. If the service's own Retry-After
// is longer, that is used instead, up to maxRetryAfter. After the service
// refuses our key, it rests for rejectedRetry, so that a fixed key gets
// tried again.
const (
	firstBackoff  = 30 * time.Second
	maxBackoff    = 30 * time.Minute
	maxRetryAfter = time.Hour
	rejectedRetry = time.Hour
)

// Limiter tracks one outside service's pace and outage. It spaces the
// service's requests at least Every apart, well under the service's own
// limit, so a burst queues up instead of tripping that limit. It also
// tracks the service's outage. Once a request fails, or the service
// refuses our key, the service rests for a while. The first request after
// the rest is the trial. Callers send nothing to a resting service, and
// report its problems. A Limiter is safe for concurrent use.
type Limiter struct {
	Every     time.Duration
	Component string
	Provider  string
	Sentinel  error

	mu     sync.Mutex
	next   time.Time
	outage Outage
}

// Outage is a service's outage. There is none while Failures is zero and
// Rejected is false.
type Outage struct {
	Until    time.Time // the service rests and gets no requests before this
	Since    time.Time // when the outage began
	Failures int       // failures in a row
	Rejected bool      // the service refused our key
}

// Wait blocks until the caller's turn, or until ctx ends.
func (l *Limiter) Wait(ctx context.Context) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	l.mu.Lock()
	now := time.Now()
	at := now
	if l.next.After(now) {
		at = l.next
	}
	next := at.Add(l.Every)
	l.next = next
	l.mu.Unlock()
	if !at.After(now) {
		return nil
	}
	t := time.NewTimer(at.Sub(now))
	defer t.Stop()
	select {
	case <-t.C:
		return nil
	case <-ctx.Done():
		l.mu.Lock()
		if l.next.Equal(next) {
			l.next = at
		}
		l.mu.Unlock()
		return ctx.Err()
	}
}

// Outage returns the service's current outage.
func (l *Limiter) Outage() Outage {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.outage
}

// failed records a failure at now, with the Retry-After the service asked
// for, or zero for none. It returns the outage. The service rests for the
// backoff of its failures in a row, or for the Retry-After when that is
// longer.
func (l *Limiter) failed(now time.Time, retryAfter time.Duration) Outage {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.outage.Failures++
	wait := firstBackoff
	for i := 1; i < l.outage.Failures && wait < maxBackoff; i++ {
		wait *= 2
	}
	wait = max(min(wait, maxBackoff), min(retryAfter, maxRetryAfter))
	l.outage.Until = now.Add(wait)
	if l.outage.Since.IsZero() {
		l.outage.Since = now
	}
	return l.outage
}

// rejected records at now that the service refused our key, and returns the
// outage. The service rests until the key is tried again.
func (l *Limiter) rejected(now time.Time) Outage {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.outage.Rejected = true
	l.outage.Until = now.Add(rejectedRetry)
	if l.outage.Since.IsZero() {
		l.outage.Since = now
	}
	return l.outage
}

// Recovered ends the outage, because the service answered or has a new key
// to try.
func (l *Limiter) Recovered() {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.outage = Outage{}
}

// OutageError wraps a caller's sentinel error with when a provider may be
// asked again.
type OutageError struct {
	Sentinel error
	Provider string
	Until    time.Time
	Cause    error
}

func (e *OutageError) Error() string {
	return fmt.Sprintf("%v: %s until %s: %v", e.Sentinel, e.Provider, e.Until.Format(time.RFC3339), e.Cause)
}

func (e *OutageError) Unwrap() error { return e.Sentinel }

// Down returns an *OutageError wrapping l.Sentinel while the service is
// resting. Once the rest is over, the next request serves as the trial.
func (l *Limiter) Down(now time.Time) error {
	o := l.Outage()
	if !now.Before(o.Until) {
		return nil
	}
	cause := errors.New("resting after failures")
	if o.Rejected {
		cause = errors.New("the API key was rejected")
	}
	return &OutageError{Sentinel: l.Sentinel, Provider: l.Provider, Until: o.Until, Cause: cause}
}

// Fail records a failure, logs it, and returns an *OutageError wrapping
// l.Sentinel.
func (l *Limiter) Fail(now time.Time, after time.Duration, cause error) error {
	o := l.failed(now, after)
	slog.Warn(l.Component+": provider unavailable", "provider", l.Provider, "until", o.Until, "err", cause)
	return &OutageError{Sentinel: l.Sentinel, Provider: l.Provider, Until: o.Until, Cause: cause}
}

// Reject records a refused API key, logs it, and returns an *OutageError
// wrapping l.Sentinel.
func (l *Limiter) Reject(now time.Time) error {
	o := l.rejected(now)
	slog.Error(l.Component+": API key rejected", "provider", l.Provider)
	return &OutageError{Sentinel: l.Sentinel, Provider: l.Provider, Until: o.Until, Cause: errors.New("the API key was rejected")}
}

// Problem returns the health problem for the limiter's current outage, if any.
// displayName names the provider in user-facing messages, and pausedWork names
// what stops during the outage, as in "Subtitle search and downloads".
func (l *Limiter) Problem(codePrefix, displayName, pausedWork string) (health.Problem, bool) {
	switch o := l.Outage(); {
	case o.Rejected:
		return health.Problem{
			Component: l.Component, Code: codePrefix + "KeyRejected", Severity: health.Error, RaisedAt: o.Since,
			Message: displayName + " rejected the API key. " + pausedWork + " are paused.",
		}, true
	case o.Failures > 0:
		return health.Problem{
			Component: l.Component, Code: codePrefix + "Unavailable", Severity: health.Warning, RaisedAt: o.Since,
			Message: displayName + " isn't responding. " + pausedWork + " are paused.",
		}, true
	}
	return health.Problem{}, false
}
