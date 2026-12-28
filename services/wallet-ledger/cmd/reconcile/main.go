// Command reconcile runs internal/reconcile once and exits — meant to
// be invoked on a schedule (a Kubernetes CronJob, a plain cron entry),
// not left running. It exits 1 if it found any discrepancy, so a
// scheduler's own failure alerting is the alerting, with no separate
// metric or dashboard required to notice a mismatch.
package main

import (
	"context"
	"os"

	"github.com/ekiametis91/fintech-platform-kit/pkg/observability"
	"github.com/ekiametis91/fintech-platform-kit/services/wallet-ledger/internal/adapters/outbound/postgres"
	"github.com/ekiametis91/fintech-platform-kit/services/wallet-ledger/internal/reconcile"
	"github.com/jackc/pgx/v5/pgxpool"
)

func main() {
	logger := observability.NewLogger("wallet-ledger-reconcile")

	databaseURL := os.Getenv("DATABASE_URL")
	if databaseURL == "" {
		logger.Error("DATABASE_URL must be set")
		os.Exit(1)
	}

	ctx := context.Background()
	pool, err := pgxpool.New(ctx, databaseURL)
	if err != nil {
		logger.Error("failed to connect to database", "error", err)
		os.Exit(1)
	}
	defer pool.Close()

	wallets := postgres.NewWalletRepository(pool)
	ledger := postgres.NewLedgerRepository(pool)
	r := reconcile.New(wallets, ledger, logger)

	discrepancies, err := r.Run(ctx)
	if err != nil {
		logger.Error("reconciliation run failed", "error", err)
		os.Exit(1)
	}

	if len(discrepancies) > 0 {
		logger.Error("reconciliation found discrepancies", "count", len(discrepancies))
		os.Exit(1)
	}
	logger.Info("reconciliation found no discrepancies")
}
