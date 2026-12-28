// Command settlement-consumer runs example-orders' half of the
// cross-service checkout choreography (ADR 0011): it consumes
// wallet-ledger's outbox topic and confirms or fails whichever order
// each OrderPaymentSettled event names. Like wallet-ledger's own
// settlement-consumer, it has no in-memory fallback — DATABASE_URL
// and KAFKA_BROKERS are both required.
package main

import (
	"context"
	"os"
	"os/signal"
	"strings"
	"syscall"

	"github.com/ekiametis91/fintech-platform-kit/pkg/broker/kafka"
	"github.com/ekiametis91/fintech-platform-kit/pkg/observability"
	"github.com/ekiametis91/fintech-platform-kit/services/example-orders/internal/adapters/outbound/postgres"
	"github.com/ekiametis91/fintech-platform-kit/services/example-orders/internal/application/usecases"
	"github.com/ekiametis91/fintech-platform-kit/services/example-orders/internal/settlement"
	"github.com/jackc/pgx/v5/pgxpool"
)

func main() {
	logger := observability.NewLogger("example-orders-settlement-consumer")

	databaseURL := os.Getenv("DATABASE_URL")
	if databaseURL == "" {
		logger.Error("DATABASE_URL must be set")
		os.Exit(1)
	}
	brokers := os.Getenv("KAFKA_BROKERS")
	if brokers == "" {
		logger.Error("KAFKA_BROKERS must be set")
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

	repo := postgres.NewOrderRepository(pool)
	outbox := postgres.NewOutbox(pool)
	settle := usecases.NewSettleOrderUseCase(repo, outbox, logger)

	inbox := postgres.NewInbox(pool)
	kafkaConsumer := kafka.NewConsumer(strings.Split(brokers, ","), settlement.ConsumerName)
	consumer := settlement.New(kafkaConsumer, inbox, settle, logger)

	logger.InfoContext(ctx, "settlement consumer starting", "topic", "wallet-ledger.events")
	if err := consumer.Run(ctx, "wallet-ledger.events"); err != nil {
		logger.Error("settlement consumer stopped", "error", err)
		os.Exit(1)
	}
	logger.Info("settlement consumer stopped cleanly")
}
