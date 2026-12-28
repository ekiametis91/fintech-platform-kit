// Command projector runs wallet-ledger's CQRS projector: it consumes
// the same domain events the outbox relay publishes to Kafka and
// indexes them into Elasticsearch via internal/projector. It needs a
// running Kafka and a running Postgres (for its inbox dedupe table)
// — see "Removing this" in
// internal/adapters/outbound/elasticsearch/README.md for what to
// delete if a project built on this kit has no use for CQRS at all.
package main

import (
	"context"
	"os"
	"os/signal"
	"strings"
	"syscall"

	"github.com/ekiametis91/fintech-platform-kit/pkg/broker/kafka"
	"github.com/ekiametis91/fintech-platform-kit/pkg/observability"
	"github.com/ekiametis91/fintech-platform-kit/services/wallet-ledger/internal/adapters/outbound/elasticsearch"
	"github.com/ekiametis91/fintech-platform-kit/services/wallet-ledger/internal/adapters/outbound/postgres"
	"github.com/ekiametis91/fintech-platform-kit/services/wallet-ledger/internal/projector"
	"github.com/jackc/pgx/v5/pgxpool"
)

func main() {
	logger := observability.NewLogger("wallet-ledger-projector")

	databaseURL := os.Getenv("DATABASE_URL")
	if databaseURL == "" {
		logger.Error("DATABASE_URL must be set")
		os.Exit(1)
	}
	esURL := os.Getenv("ELASTICSEARCH_URL")
	if esURL == "" {
		logger.Error("ELASTICSEARCH_URL must be set")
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

	inbox := postgres.NewInbox(pool)
	search := elasticsearch.NewClient(esURL, "wallet-ledger-transactions")
	consumer := kafka.NewConsumer(strings.Split(brokers, ","), projector.ConsumerName)

	p := projector.New(consumer, inbox, search, logger)

	logger.InfoContext(ctx, "projector starting", "topic", "wallet-ledger.events")
	if err := p.Run(ctx, "wallet-ledger.events"); err != nil {
		logger.Error("projector stopped", "error", err)
		os.Exit(1)
	}
	logger.Info("projector stopped cleanly")
}
