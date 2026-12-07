package health

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"time"
)

// minFree is the free space below which a Room's disk counts as full,
// unless the Room sets its own Floor.
const minFree = 1 << 30

// ErrDiskFull means a Room's disk is almost full. The work that writes to
// it waits for a later pass.
var ErrDiskFull = errors.New("disk full")

// FreeSpace returns the available space on the disk holding path, in bytes.
func FreeSpace(path string) (uint64, error) { return freeSpace(path) }

// A Room watches the free space of a disk that work writes to. When the disk
// drops below its floor, it reports Problem once until room returns.
// It's safe for concurrent use once its fields are set.
type Room struct {
	// Dir is a folder on the disk.
	Dir string
	// Problem is reported when the disk fills up. It gives the component,
	// code and message.
	Problem Problem
	// Problems receives the disk-full problem when set.
	Problems Sink
	// Free reads the free space on a path's disk. Nil reads the real disk.
	Free func(path string) (uint64, error)
	// Floor is the free space below which the disk counts as full. Zero
	// means minFree.
	Floor uint64

	mu   sync.Mutex
	full bool
}

// Check returns ErrDiskFull while the disk is almost full.
func (r *Room) Check() error {
	free := r.Free
	if free == nil {
		free = freeSpace
	}
	floor := r.Floor
	if floor == 0 {
		floor = minFree
	}
	n, err := free(r.Dir)
	if err != nil || n >= floor {
		r.setFull(false)
		return nil
	}
	r.setFull(true)
	return ErrDiskFull
}

// Err returns ErrDiskFull wrapping err when err means the disk ran out of
// space. Otherwise it returns err unchanged.
func (r *Room) Err(err error) error {
	if isDiskFull(err) {
		r.setFull(true)
		return fmt.Errorf("%w: %w", ErrDiskFull, err)
	}
	return err
}

func (r *Room) setFull(full bool) {
	r.mu.Lock()
	was := r.full
	r.full = full
	r.mu.Unlock()
	if full && !was {
		p := r.Problem
		p.Severity, p.RaisedAt = Warning, time.Now()
		Record(r.Problems, context.Background(), p)
	}
}
