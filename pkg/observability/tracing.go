package observability

import (
	"context"
	"fmt"

	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/exporters/otlp/otlptrace/otlptracehttp"
	"go.opentelemetry.io/otel/propagation"
	"go.opentelemetry.io/otel/sdk/resource"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	semconv "go.opentelemetry.io/otel/semconv/v1.45.0"
	"go.opentelemetry.io/otel/trace"
)

// TracerProviderConfig controls where spans are exported and how the
// service identifies itself. OTLPEndpoint is deliberately a plain
// host:port, not a provider SDK client — traces leave over the OTLP wire
// format so the collector behind it can be anything (an OTel Collector
// shipping to X-Ray, Tempo, Honeycomb, whatever the deploy target wants),
// never locking the code to one vendor.
type TracerProviderConfig struct {
	ServiceName    string
	ServiceVersion string
	OTLPEndpoint   string // e.g. "otel-collector:4318"; empty disables export (tests, local dev)
	Insecure       bool
}

// NewTracerProvider builds an OTel TracerProvider exporting over OTLP/HTTP
// and installs it as the global provider, with the W3C trace-context
// propagator so a trace started in one service continues correctly in the
// next. The returned shutdown func must be deferred in main — it flushes
// pending spans before the process exits.
func NewTracerProvider(ctx context.Context, cfg TracerProviderConfig) (shutdown func(context.Context) error, err error) {
	res, err := resource.Merge(
		resource.Default(),
		resource.NewWithAttributes(
			semconv.SchemaURL,
			semconv.ServiceName(cfg.ServiceName),
			semconv.ServiceVersion(cfg.ServiceVersion),
		),
	)
	if err != nil {
		return nil, fmt.Errorf("observability: build resource: %w", err)
	}

	noop := func(context.Context) error { return nil }
	if cfg.OTLPEndpoint == "" {
		// No collector configured (unit tests, a one-off script): keep the
		// no-op global tracer rather than failing the whole service over
		// an optional signal.
		return noop, nil
	}

	opts := []otlptracehttp.Option{otlptracehttp.WithEndpoint(cfg.OTLPEndpoint)}
	if cfg.Insecure {
		opts = append(opts, otlptracehttp.WithInsecure())
	}
	exporter, err := otlptracehttp.New(ctx, opts...)
	if err != nil {
		return nil, fmt.Errorf("observability: build OTLP exporter: %w", err)
	}

	tp := sdktrace.NewTracerProvider(
		sdktrace.WithBatcher(exporter),
		sdktrace.WithResource(res),
	)
	otel.SetTracerProvider(tp)
	otel.SetTextMapPropagator(propagation.NewCompositeTextMapPropagator(
		propagation.TraceContext{},
		propagation.Baggage{},
	))

	return tp.Shutdown, nil
}

// Tracer returns a named tracer from the global provider — call once per
// package that starts spans, the same convention otel itself recommends.
func Tracer(name string) trace.Tracer {
	return otel.Tracer(name)
}
