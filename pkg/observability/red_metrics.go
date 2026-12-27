package observability

import (
	"context"
	"time"

	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/metric"
)

// RedMetrics instruments any external call (an outbound HTTP request, a
// queue publish, a gateway call) with exactly the three RED numbers the
// permanent rule in this kit's parent project asks for: rate (every call
// increments the counter), errors (the outcome attribute), and duration
// (the histogram). New I/O a service adds should call Observe around it
// and nothing else — no bespoke metric name invented ad hoc per call site.
type RedMetrics struct {
	calls    metric.Int64Counter
	duration metric.Float64Histogram
}

// NewRedMetrics creates the two instruments against meter, scoped to
// name (e.g. "payment_gateway", "document_analyzer") — one RedMetrics per
// external dependency, so a dashboard can filter by it directly.
func NewRedMetrics(meter metric.Meter, name string) (*RedMetrics, error) {
	calls, err := meter.Int64Counter(
		name+"_calls_total",
		metric.WithDescription("Calls to "+name+", labeled by outcome."),
	)
	if err != nil {
		return nil, err
	}

	duration, err := meter.Float64Histogram(
		name+"_call_duration_seconds",
		metric.WithDescription("Duration of calls to "+name+", in seconds."),
		metric.WithUnit("s"),
	)
	if err != nil {
		return nil, err
	}

	return &RedMetrics{calls: calls, duration: duration}, nil
}

// Observe records one call's outcome and duration. Call it via a deferred
// closure around the call site:
//
//	start := time.Now()
//	err := gateway.Charge(ctx, amount)
//	m.Observe(ctx, start, err)
func (m *RedMetrics) Observe(ctx context.Context, start time.Time, err error) {
	outcome := "succeeded"
	if err != nil {
		outcome = "failed"
	}
	attrs := metric.WithAttributes(attribute.String("outcome", outcome))
	m.calls.Add(ctx, 1, attrs)
	m.duration.Record(ctx, time.Since(start).Seconds(), attrs)
}
