package activity

import (
	"context"
	"time"
)

// Severity classifies problems reported to the activity feed.
type Severity int

const (
	Info Severity = iota
	Warning
	Error
)

func (s Severity) String() string {
	switch s {
	case Info:
		return "info"
	case Warning:
		return "warning"
	case Error:
		return "error"
	}
	return "unknown"
}

// Problem is one issue raised by a component, written for an admin reading
// the activity feed. Its message reads like "library /mnt/tv unreachable",
// not like an error string.
type Problem struct {
	Component string // the reporting package, such as "scan"
	Code      string // a stable code, for clients to translate
	Message   string
	RaisedAt  time.Time
	Severity  Severity
}

// ProblemSink receives problems as components hit them.
type ProblemSink func(ctx context.Context, p Problem)

// Record sends p to s when s is non-nil, stamping RaisedAt if zero.
func (s ProblemSink) Record(ctx context.Context, p Problem) {
	if s == nil {
		return
	}
	if p.RaisedAt.IsZero() {
		p.RaisedAt = time.Now()
	}
	s(ctx, p)
}
