// Command reconcile runs the sweep ADR 0011 added for the one gap
// Kafka's own at-least-once redelivery does not cover: a wallet-paid
// order stuck Pending because its settlement event was lost outright,
// not merely delayed. It is a one-shot job, meant for cron (same
// shape as wallet-ledger's own cmd/reconcile) — run it, let it exit,
// schedule it again.
package main

import (
	"context"
	"net/http"
	"os"
	"time"

	"github.com/ekiametis91/fintech-platform-kit/pkg/auth"
	"github.com/ekiametis91/fintech-platform-kit/pkg/observability"
	outboundconnect "github.com/ekiametis91/fintech-platform-kit/services/example-orders/internal/adapters/outbound/connect"
	"github.com/ekiametis91/fintech-platform-kit/services/example-orders/internal/adapters/outbound/postgres"
	"github.com/ekiametis91/fintech-platform-kit/services/example-orders/internal/application/usecases"
	"github.com/ekiametis91/fintech-platform-kit/services/example-orders/internal/reconcile"
	"github.com/jackc/pgx/v5/pgxpool"
)

func main() {
	logger := observability.NewLogger("example-orders-reconcile")

	databaseURL := os.Getenv("DATABASE_URL")
	if databaseURL == "" {
		logger.Error("DATABASE_URL must be set")
		os.Exit(1)
	}
	walletLedgerURL := os.Getenv("WALLET_LEDGER_URL")
	if walletLedgerURL == "" {
		logger.Error("WALLET_LEDGER_URL must be set")
		os.Exit(1)
	}
	// Deliberately its own env var, never this service's own
	// JWT_SECRET: the two services mint and verify completely
	// separate tokens, even though a real deployment of this kit
	// happens to give them the same value in dev — see the "Per
	// service env var naming" convention this kit follows everywhere
	// a secret crosses a service boundary.
	walletLedgerJWTSecret := os.Getenv("WALLET_LEDGER_JWT_SECRET")
	if walletLedgerJWTSecret == "" {
		logger.Error("WALLET_LEDGER_JWT_SECRET must be set")
		os.Exit(1)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	pool, err := pgxpool.New(ctx, databaseURL)
	if err != nil {
		logger.Error("failed to connect to database", "error", err)
		os.Exit(1)
	}
	defer pool.Close()

	// A token this service mints for itself, asserting wallet-ledger's
	// own issuer string — the same cross-service pattern this kit's
	// own tests already use (see e.g. wallet-ledger's connect
	// handler_test.go). One token for the whole run is enough for a
	// one-shot job; see internal/adapters/outbound/connect.WalletClient's
	// own doc comment for why a long-running process would need to
	// refresh it instead.
	issuer, err := auth.NewTokenIssuer([]byte(walletLedgerJWTSecret), "wallet-ledger")
	if err != nil {
		logger.Error("failed to set up token issuer", "error", err)
		os.Exit(1)
	}
	token, err := issuer.Issue("system:example-orders-reconcile", "", []string{"service"}, 5*time.Minute)
	if err != nil {
		logger.Error("failed to mint service token", "error", err)
		os.Exit(1)
	}

	repo := postgres.NewOrderRepository(pool)
	outbox := postgres.NewOutbox(pool)
	settle := usecases.NewSettleOrderUseCase(repo, outbox, logger)
	walletClient := outboundconnect.NewWalletClient(http.DefaultClient, walletLedgerURL, token)

	staleAfter := 5 * time.Minute
	if raw := os.Getenv("RECONCILE_STALE_AFTER"); raw != "" {
		parsed, err := time.ParseDuration(raw)
		if err != nil {
			logger.Error("RECONCILE_STALE_AFTER is not a valid duration", "value", raw, "error", err)
			os.Exit(1)
		}
		staleAfter = parsed
	}

	r := reconcile.New(repo, walletClient, settle, staleAfter, logger)

	resolved, err := r.Run(ctx)
	if err != nil {
		logger.Error("reconcile sweep failed", "error", err)
		os.Exit(1)
	}
	logger.Info("reconcile sweep finished", "resolved", resolved)
}
