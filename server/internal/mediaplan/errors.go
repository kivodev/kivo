package mediaplan

import (
	"fmt"

	"github.com/mmcdole/kivo/internal/delivery"
	"github.com/mmcdole/kivo/internal/fault"
)

var (
	// ErrNotFound means a work or version the viewer can't see, or a bad
	// media name.
	ErrNotFound = fault.New(fault.NotFound, "not found")
	// ErrNotReady means a subtitle file isn't extracted yet, or a
	// download's conversion isn't ready.
	ErrNotReady = fault.Coded(fault.NotFound, "notReady", "not ready")
	// ErrNotPlayable means no rung works for this client. The error is a
	// *RefusedError with the reason.
	ErrNotPlayable = fault.Coded(fault.Conflict, "notPlayable", "not playable on this client")
)

// RefusedError explains why a play or download cannot proceed. Reason is shown to the user,
// and Unmet identifies the failed capability for delivery.RefuseFileUnplayable.
type RefusedError struct {
	Err    error
	Reason delivery.Refusal
	Unmet  *delivery.Unmet
}

func (e *RefusedError) Error() string { return fmt.Sprintf("%v: %s", e.Err, e.Reason) }

func (e *RefusedError) Unwrap() error { return e.Err }
