package observability

import (
	"context"
	"errors"
	"testing"
	"time"

	"go.opentelemetry.io/otel/sdk/metric"
	"go.opentelemetry.io/otel/sdk/metric/metricdata"
)

func TestRedMetricsRecordsOutcomeAttribute(t *testing.T) {
	reader := metric.NewManualReader()
	provider := metric.NewMeterProvider(metric.WithReader(reader))
	meter := provider.Meter("test")

	m, err := NewRedMetrics(meter, "payment_gateway")
	if err != nil {
		t.Fatalf("NewRedMetrics() error = %v", err)
	}

	ctx := context.Background()
	m.Observe(ctx, time.Now(), nil)
	m.Observe(ctx, time.Now(), errors.New("boom"))

	var data metricdata.ResourceMetrics
	if err := reader.Collect(ctx, &data); err != nil {
		t.Fatalf("Collect() error = %v", err)
	}

	foundSucceeded, foundFailed := false, false
	for _, sm := range data.ScopeMetrics {
		for _, m := range sm.Metrics {
			sum, ok := m.Data.(metricdata.Sum[int64])
			if !ok {
				continue
			}
			for _, dp := range sum.DataPoints {
				outcome, _ := dp.Attributes.Value("outcome")
				switch outcome.AsString() {
				case "succeeded":
					foundSucceeded = true
				case "failed":
					foundFailed = true
				}
			}
		}
	}

	if !foundSucceeded || !foundFailed {
		t.Fatalf("expected both outcomes recorded, got succeeded=%v failed=%v", foundSucceeded, foundFailed)
	}
}

func TestNewTracerProviderNoopWithoutEndpoint(t *testing.T) {
	shutdown, err := NewTracerProvider(context.Background(), TracerProviderConfig{ServiceName: "test"})
	if err != nil {
		t.Fatalf("NewTracerProvider() error = %v", err)
	}
	if err := shutdown(context.Background()); err != nil {
		t.Fatalf("shutdown() error = %v", err)
	}
}
