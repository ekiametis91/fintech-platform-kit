// Command api runs example-orders: this kit's one demonstration service,
// wiring pkg/money, pkg/events, pkg/resilience, pkg/concurrency,
// pkg/observability and pkg/auth together over a hexagonal layout. Its
// default wiring uses the in-memory adapters, so `go run ./cmd/api` works
// with nothing but a Redis instance (REDIS_ADDR, default
// localhost:6379) for the idempotency lock.
package main

import (
	"context"
	"net/http"
	"os"

	"github.com/ekiametis91/go-fintech-saas-kit/pkg/auth"
	"github.com/ekiametis91/go-fintech-saas-kit/pkg/events"
	"github.com/ekiametis91/go-fintech-saas-kit/pkg/observability"
	httpadapter "github.com/ekiametis91/go-fintech-saas-kit/services/example-orders/internal/adapters/inbound/http"
	"github.com/ekiametis91/go-fintech-saas-kit/services/example-orders/internal/adapters/outbound/memory"
	"github.com/ekiametis91/go-fintech-saas-kit/services/example-orders/internal/application/usecases"
	"github.com/go-chi/chi/v5"
	"github.com/redis/go-redis/v9"
	"go.opentelemetry.io/otel"
)

func main() {
	logger := observability.NewLogger("example-orders")

	shutdownTracing, err := observability.NewTracerProvider(context.Background(), observability.TracerProviderConfig{
		ServiceName:  "example-orders",
		OTLPEndpoint: os.Getenv("OTEL_EXPORTER_OTLP_ENDPOINT"),
	})
	if err != nil {
		logger.Error("failed to set up tracing", "error", err)
		os.Exit(1)
	}
	defer func() { _ = shutdownTracing(context.Background()) }()

	meter := otel.GetMeterProvider().Meter("example-orders")
	paymentMetrics, err := observability.NewRedMetrics(meter, "payment_gateway")
	if err != nil {
		logger.Error("failed to set up payment gateway metrics", "error", err)
		os.Exit(1)
	}

	redisAddr := os.Getenv("REDIS_ADDR")
	if redisAddr == "" {
		redisAddr = "localhost:6379"
	}
	redisClient := redis.NewClient(&redis.Options{Addr: redisAddr})

	jwtSecret := os.Getenv("JWT_SECRET")
	if jwtSecret == "" {
		logger.Error("JWT_SECRET must be set")
		os.Exit(1)
	}
	tokenIssuer, err := auth.NewTokenIssuer([]byte(jwtSecret), "example-orders")
	if err != nil {
		logger.Error("failed to set up token issuer", "error", err)
		os.Exit(1)
	}

	orderRepo := memory.NewOrderRepository()
	outbox := events.NewInMemoryOutbox()
	gateway := memory.NewFakePaymentGateway(0)

	createOrder := usecases.NewCreateOrderUseCase(orderRepo, outbox, gateway, redisClient, paymentMetrics, logger)
	getOrder := usecases.NewGetOrderUseCase(orderRepo)

	handler := httpadapter.NewHandler(createOrder, getOrder, logger)

	router := chi.NewRouter()
	handler.Routes(router, auth.Middleware(tokenIssuer))

	addr := ":8080"
	logger.Info("example-orders listening", "addr", addr)
	if err := http.ListenAndServe(addr, router); err != nil {
		logger.Error("server stopped", "error", err)
		os.Exit(1)
	}
}
