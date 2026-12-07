package health

import (
	"context"
	"time"
)

// Severity orders problems on the problems page.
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

// Sink receives problems as components hit them. *activity.Service implements it.
type Sink interface {
	RecordProblem(ctx context.Context, p Problem)
}

// SinkFunc adapts a function to Sink.
type SinkFunc func(ctx context.Context, p Problem)

func (f SinkFunc) RecordProblem(ctx context.Context, p Problem) { f(ctx, p) }

// Record sends p to s when s is non-nil, stamping RaisedAt if zero.
func Record(s Sink, ctx context.Context, p Problem) {
	if s == nil {
		return
	}
	if p.RaisedAt.IsZero() {
		p.RaisedAt = time.Now()
	}
	s.RecordProblem(ctx, p)
}
