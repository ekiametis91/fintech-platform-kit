// Command relay runs example-orders' outbox relay: the background
// process that reads outbox_events rows a running api instance wrote
// and publishes them to a broker. It is a separate binary from
// cmd/api on purpose — the relay scales and restarts independently of
// the HTTP server, and a crash in one never takes the other down.
package main

import (
	"context"
	"log/slog"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/ekiametis91/fintech-platform-kit/pkg/broker/kafka"
	"github.com/ekiametis91/fintech-platform-kit/pkg/events"
	"github.com/ekiametis91/fintech-platform-kit/pkg/observability"
	"github.com/ekiametis91/fintech-platform-kit/services/example-orders/internal/adapters/outbound/postgres"
	"github.com/ekiametis91/fintech-platform-kit/services/example-orders/internal/relay"
	"github.com/jackc/pgx/v5/pgxpool"
)

func main() {
	logger := observability.NewLogger("example-orders-relay")

	databaseURL := os.Getenv("DATABASE_URL")
	if databaseURL == "" {
		logger.Error("DATABASE_URL must be set")
		os.Exit(1)
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	pool, err := pgxpool.New(ctx, databaseURL)
	if err != nil {
		logger.Error("failed to connect to database", "error", err)
		os.Exit(1)
	}
	defer pool.Close()

	outbox := postgres.NewOutbox(pool)
	publisher, closePublisher := newPublisher(logger)
	defer closePublisher()

	r := relay.New(outbox, publisher, "example-orders.events", 100, logger)

	logger.InfoContext(ctx, "relay starting", "interval", "1s")
	if err := r.Run(ctx, time.Second); err != nil {
		logger.Error("relay stopped", "error", err)
		os.Exit(1)
	}
	logger.Info("relay stopped cleanly")
}

// newPublisher picks the broker at the one place this service chooses
// one: KAFKA_BROKERS set (comma-separated host:port list) means real
// Kafka, via pkg/broker/kafka; unset means relay.LoggingPublisher, so
// `go run ./cmd/relay` works with nothing but Postgres. Swapping
// brokers — or removing Kafka from a project built on this kit
// entirely, per pkg/broker/kafka's own README — never requires
// touching internal/relay, only this function.
func newPublisher(logger *slog.Logger) (events.Publisher, func()) {
	brokers := os.Getenv("KAFKA_BROKERS")
	if brokers == "" {
		logger.Info("KAFKA_BROKERS not set; publishing by logging only")
		return relay.NewLoggingPublisher(logger), func() {}
	}

	logger.Info("publishing to Kafka", "brokers", brokers)
	producer := kafka.NewProducer(strings.Split(brokers, ","))
	return producer, func() {
		if err := producer.Close(); err != nil {
			logger.Error("failed to close Kafka producer", "error", err)
		}
	}
}
