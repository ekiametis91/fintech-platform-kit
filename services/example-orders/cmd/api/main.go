// Command api runs example-orders: this kit's one demonstration service,
// wiring pkg/money, pkg/events, pkg/resilience, pkg/concurrency,
// pkg/observability and pkg/auth together over a hexagonal layout.
// With no DATABASE_URL set, it wires the in-memory adapters, so
// `go run ./cmd/api` works with nothing but a Redis instance
// (REDIS_ADDR, default localhost:6379) for the idempotency lock; with
// DATABASE_URL set, it wires the real Postgres adapters (see
// migrations/0001_init.sql) instead. Either way the use cases and the
// HTTP handler are built against the same ports.OrderRepository and
// events.OutboxWriter interfaces — this function is the only place
// that decides which adapter answers them.
package main

import (
	"context"
	"log/slog"
	"net/http"
	"os"

	connectrpc "connectrpc.com/connect"
	"github.com/ekiametis91/fintech-platform-kit/pkg/auth"
	"github.com/ekiametis91/fintech-platform-kit/pkg/events"
	"github.com/ekiametis91/fintech-platform-kit/pkg/observability"
	connectadapter "github.com/ekiametis91/fintech-platform-kit/services/example-orders/internal/adapters/inbound/connect"
	"github.com/ekiametis91/fintech-platform-kit/services/example-orders/internal/adapters/inbound/connect/gen/orders/v1/ordersv1connect"
	httpadapter "github.com/ekiametis91/fintech-platform-kit/services/example-orders/internal/adapters/inbound/http"
	"github.com/ekiametis91/fintech-platform-kit/services/example-orders/internal/adapters/outbound/memory"
	"github.com/ekiametis91/fintech-platform-kit/services/example-orders/internal/adapters/outbound/postgres"
	"github.com/ekiametis91/fintech-platform-kit/services/example-orders/internal/application/ports"
	"github.com/ekiametis91/fintech-platform-kit/services/example-orders/internal/application/usecases"
	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5/pgxpool"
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

	orderRepo, outbox, err := newRepositoryAndOutbox(context.Background(), logger)
	if err != nil {
		logger.Error("failed to set up storage", "error", err)
		os.Exit(1)
	}
	gateway := memory.NewFakePaymentGateway(0)

	createOrder := usecases.NewCreateOrderUseCase(orderRepo, outbox, gateway, redisClient, paymentMetrics, logger)
	getOrder := usecases.NewGetOrderUseCase(orderRepo)

	handler := httpadapter.NewHandler(createOrder, getOrder, logger)

	router := chi.NewRouter()
	handler.Routes(router, auth.Middleware(tokenIssuer))

	// ConnectRPC is this service's second inbound adapter (ADR 0010):
	// the synchronous, internal transport a BFF or another service
	// calls through, mounted alongside — never instead of — the REST
	// routes above, onto the same chi router (chi.Mount accepts any
	// http.Handler, and a generated ConnectRPC handler is exactly
	// that). CreateOrder requires a caller's token the same way its
	// REST route does; GetOrder doesn't, same asymmetry as REST.
	connectHandler := connectadapter.NewHandler(createOrder, getOrder, logger)
	authInterceptor := connectadapter.AuthInterceptor(tokenIssuer, map[string]bool{
		ordersv1connect.OrdersServiceCreateOrderProcedure: true,
	})
	connectPath, connectHTTPHandler := ordersv1connect.NewOrdersServiceHandler(connectHandler, connectrpc.WithInterceptors(authInterceptor))
	router.Mount(connectPath, connectHTTPHandler)

	addr := ":8080"
	logger.Info("example-orders listening", "addr", addr)
	if err := http.ListenAndServe(addr, router); err != nil {
		logger.Error("server stopped", "error", err)
		os.Exit(1)
	}
}

// newRepositoryAndOutbox is the one place this service decides between
// its in-memory adapters (no DATABASE_URL: fast, disposable, exactly
// what the test suite and a first `go run` use) and its real Postgres
// adapters (DATABASE_URL set: durable, what a deployed instance should
// run). Both pairs satisfy the same ports.OrderRepository and
// events.OutboxWriter interfaces, so nothing past this function — not
// the use cases, not the HTTP handler — knows or cares which one it
// got.
func newRepositoryAndOutbox(ctx context.Context, logger *slog.Logger) (ports.OrderRepository, events.OutboxWriter, error) {
	databaseURL := os.Getenv("DATABASE_URL")
	if databaseURL == "" {
		logger.Info("DATABASE_URL not set; using in-memory storage")
		return memory.NewOrderRepository(), events.NewInMemoryOutbox(), nil
	}

	logger.Info("DATABASE_URL set; using Postgres storage")
	pool, err := pgxpool.New(ctx, databaseURL)
	if err != nil {
		return nil, nil, err
	}
	return postgres.NewOrderRepository(pool), postgres.NewOutbox(pool), nil
}
