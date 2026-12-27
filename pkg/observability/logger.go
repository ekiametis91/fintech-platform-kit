// Package observability wires every service to the same three signals the
// same way: structured JSON logs (log/slog), distributed traces and RED
// metrics (OpenTelemetry). A service never configures a logger or a
// tracer by hand — it calls NewLogger/NewTracerProvider once in main and
// passes the result down through its ports, the same discipline the
// hexagonal architecture already applies to everything else external.
package observability

import (
	"context"
	"log/slog"
	"os"
)

// contextKey is unexported so only this package can set/read trace-bound
// values on a context.Context — the same pattern net/http itself uses.
type contextKey string

const traceIDKey contextKey = "trace_id"

// NewLogger returns a JSON slog.Logger tagged with the service name on
// every record, writing to stdout — the only sink a container needs: the
// platform (CloudWatch, Loki, whatever) tails stdout, this package never
// talks to a log backend directly.
func NewLogger(serviceName string) *slog.Logger {
	handler := slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{
		Level: slog.LevelInfo,
	})
	return slog.New(handler).With(slog.String("service", serviceName))
}

// WithTraceID returns a context carrying traceID, and a logger that will
// print it on every record logged through FromContext — this is how a log
// line and a trace span end up correlated without threading an extra
// parameter through every function signature.
func WithTraceID(ctx context.Context, traceID string) context.Context {
	return context.WithValue(ctx, traceIDKey, traceID)
}

// FromContext returns base annotated with the trace id carried by ctx, if
// any — so a log statement deep in a call chain still carries it without
// the caller having to pass it explicitly.
func FromContext(ctx context.Context, base *slog.Logger) *slog.Logger {
	traceID, ok := ctx.Value(traceIDKey).(string)
	if !ok || traceID == "" {
		return base
	}
	return base.With(slog.String("trace_id", traceID))
}
