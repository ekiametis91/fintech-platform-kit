// Command settlement-consumer runs wallet-ledger's half of the
// cross-service checkout choreography (ADR 0011): it consumes
// example-orders' outbox topic, debits the right wallet for any
// wallet-paid OrderCreated it sees, and reports the outcome back as
// OrderPaymentSettled on wallet-ledger's own outbox. Unlike every
// other process in this service, it has no credible in-memory
// fallback — there is no "running without Kafka" mode for a consumer
// whose entire job is reading a Kafka topic — so DATABASE_URL and
// KAFKA_BROKERS are both required, not optional.
package main

import (
	"context"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/ekiametis91/fintech-platform-kit/pkg/broker/kafka"
	"github.com/ekiametis91/fintech-platform-kit/pkg/observability"
	"github.com/ekiametis91/fintech-platform-kit/pkg/resilience"
	"github.com/ekiametis91/fintech-platform-kit/services/wallet-ledger/internal/adapters/outbound/memory"
	"github.com/ekiametis91/fintech-platform-kit/services/wallet-ledger/internal/adapters/outbound/postgres"
	"github.com/ekiametis91/fintech-platform-kit/services/wallet-ledger/internal/application/usecases"
	"github.com/ekiametis91/fintech-platform-kit/services/wallet-ledger/internal/settlement"
	"github.com/jackc/pgx/v5/pgxpool"
)

func main() {
	logger := observability.NewLogger("wallet-ledger-settlement-consumer")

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

	wallets := postgres.NewWalletRepository(pool)
	ledger := postgres.NewLedgerRepository(pool)
	outbox := postgres.NewOutbox(pool)
	idempotency := postgres.NewIdempotencyStore()

	// Same fraud-check wiring as cmd/api: this kit ships only the
	// always-approve in-memory fake, on purpose (see cmd/api/main.go's
	// own doc comment) — a real integration replaces just this one
	// line.
	fraudCheck := memory.NewFraudCheck(0)
	breaker := resilience.NewBreaker[bool](resilience.BreakerConfig{
		Name:                      "wallet-ledger-settlement-fraud-check",
		MaxRequestsHalfOpen:       1,
		OpenTimeout:               30 * time.Second,
		TripOnConsecutiveFailures: 5,
	})
	withdraw := usecases.NewWithdrawUseCase(wallets, ledger, outbox, idempotency, fraudCheck, breaker, resilience.DefaultRetryConfig, logger)

	inbox := postgres.NewInbox(pool)
	kafkaConsumer := kafka.NewConsumer(strings.Split(brokers, ","), settlement.ConsumerName)
	consumer := settlement.New(kafkaConsumer, inbox, withdraw, outbox, logger)

	logger.InfoContext(ctx, "settlement consumer starting", "topic", "example-orders.events")
	if err := consumer.Run(ctx, "example-orders.events"); err != nil {
		logger.Error("settlement consumer stopped", "error", err)
		os.Exit(1)
	}
	logger.Info("settlement consumer stopped cleanly")
}
