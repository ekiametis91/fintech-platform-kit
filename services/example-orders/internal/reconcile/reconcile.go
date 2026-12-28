// Package reconcile closes the one gap Kafka's own at-least-once
// redelivery does not cover in ADR 0011's cross-service choreography:
// an OrderCreated or OrderPaymentSettled event lost outright — a long
// enough outage for the topic's retention to pass, a bug upstream
// that never retries because the message simply never arrived —
// rather than merely delayed, which redelivery already handles on its
// own. Reconciler periodically finds every wallet-paid order still
// Pending past a threshold and resolves it by calling wallet-ledger
// directly, synchronously, over ConnectRPC (ADR 0010) — the one place
// in this kit's whole choreography a service calls another rather
// than reacting to its events.
package reconcile

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"github.com/ekiametis91/fintech-platform-kit/services/example-orders/internal/application/ports"
	"github.com/ekiametis91/fintech-platform-kit/services/example-orders/internal/application/usecases"
)

// Reconciler resolves orders a normal Kafka-driven settlement should
// have reached by now, but hasn't.
type Reconciler struct {
	orders     ports.OrderRepository
	wallet     ports.WalletSettlementClient
	settle     *usecases.SettleOrderUseCase
	staleAfter time.Duration
	logger     *slog.Logger
}

// New builds a Reconciler. staleAfter is how long a wallet-paid order
// is allowed to sit Pending before Run treats it as stuck — it should
// comfortably exceed the time a healthy choreography ever actually
// takes (seconds), so this never races the normal async path; the
// kit's own default, wired in cmd/reconcile, is five minutes.
func New(orders ports.OrderRepository, wallet ports.WalletSettlementClient, settle *usecases.SettleOrderUseCase, staleAfter time.Duration, logger *slog.Logger) *Reconciler {
	return &Reconciler{orders: orders, wallet: wallet, settle: settle, staleAfter: staleAfter, logger: logger}
}

// Run resolves every stuck order it finds and returns how many it
// resolved. One order's own failure to resolve (a transient
// wallet-ledger error, a settle error) is logged and skipped, not
// returned — only a failure of the sweep itself (listing orders
// failed) is. The next scheduled run tries any order this run skipped
// again.
func (r *Reconciler) Run(ctx context.Context) (int, error) {
	stale, err := r.orders.ListStalePendingWalletOrders(ctx, time.Now().Add(-r.staleAfter))
	if err != nil {
		return 0, fmt.Errorf("reconcile: list stale orders: %w", err)
	}

	var resolved int
	for _, order := range stale {
		idempotencyKey := "order-settlement:" + order.ID.String()
		paid, err := r.wallet.Withdraw(ctx, idempotencyKey, order.WalletID, order.Total.Cents(), string(order.Total.Currency()))
		if err != nil {
			r.logger.WarnContext(ctx, "reconcile: wallet-ledger call failed; will retry next sweep", "order_id", order.ID, "error", err)
			continue
		}

		if err := r.settle.Execute(ctx, order.ID, paid); err != nil {
			r.logger.ErrorContext(ctx, "reconcile: settle failed", "order_id", order.ID, "error", err)
			continue
		}

		r.logger.InfoContext(ctx, "reconcile: resolved a stuck wallet-paid order", "order_id", order.ID, "paid", paid)
		resolved++
	}
	return resolved, nil
}
