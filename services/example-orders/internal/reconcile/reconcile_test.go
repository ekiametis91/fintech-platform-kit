package reconcile_test

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"testing"
	"time"

	"github.com/ekiametis91/fintech-platform-kit/pkg/events"
	"github.com/ekiametis91/fintech-platform-kit/pkg/money"
	"github.com/ekiametis91/fintech-platform-kit/services/example-orders/internal/adapters/outbound/memory"
	"github.com/ekiametis91/fintech-platform-kit/services/example-orders/internal/application/usecases"
	"github.com/ekiametis91/fintech-platform-kit/services/example-orders/internal/domain"
	"github.com/ekiametis91/fintech-platform-kit/services/example-orders/internal/reconcile"
	"github.com/google/uuid"
)

func discardLogger() *slog.Logger {
	return slog.New(slog.NewTextHandler(io.Discard, nil))
}

// stubWallet is a fixed-answer ports.WalletSettlementClient — a real
// WalletClient would make a ConnectRPC call; this stub exists so the
// reconciler's own branching (paid, failed, transient error) can be
// tested without a running wallet-ledger.
type stubWallet struct {
	paid bool
	err  error
	// idempotencyKeys records every key this stub was called with, so
	// a test can assert the reconciler reuses the exact key the async
	// path would have used.
	idempotencyKeys []string
}

func (s *stubWallet) Withdraw(ctx context.Context, idempotencyKey, walletID string, totalCents int64, currency string) (bool, error) {
	s.idempotencyKeys = append(s.idempotencyKeys, idempotencyKey)
	return s.paid, s.err
}

func seedStaleOrder(t *testing.T, repo *memory.OrderRepository, age time.Duration) *domain.Order {
	t.Helper()
	order := &domain.Order{
		ID:         uuid.New(),
		CustomerID: "customer-1",
		WalletID:   "wallet-1",
		Items:      []domain.LineItem{{SKU: "sku-1", Quantity: 1, UnitPrice: money.FromCents(1500, "BRL")}},
		Total:      money.FromCents(1500, "BRL"),
		Status:     domain.StatusPending,
		CreatedAt:  time.Now().Add(-age),
	}
	if err := repo.Save(context.Background(), nil, order); err != nil {
		t.Fatalf("Save: %v", err)
	}
	return order
}

func newReconciler(repo *memory.OrderRepository, wallet *stubWallet) *reconcile.Reconciler {
	outbox := events.NewInMemoryOutbox()
	settle := usecases.NewSettleOrderUseCase(repo, outbox, discardLogger())
	return reconcile.New(repo, wallet, settle, 5*time.Minute, discardLogger())
}

func TestRunConfirmsStaleOrderWhenWalletLedgerReportsPaid(t *testing.T) {
	repo := memory.NewOrderRepository()
	order := seedStaleOrder(t, repo, 10*time.Minute)
	wallet := &stubWallet{paid: true}
	r := newReconciler(repo, wallet)

	resolved, err := r.Run(context.Background())
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if resolved != 1 {
		t.Fatalf("resolved = %d, want 1", resolved)
	}

	saved, err := repo.FindByID(context.Background(), order.ID)
	if err != nil {
		t.Fatalf("FindByID: %v", err)
	}
	if saved.Status != domain.StatusConfirmed {
		t.Fatalf("Status = %q, want confirmed", saved.Status)
	}

	wantKey := "order-settlement:" + order.ID.String()
	if len(wallet.idempotencyKeys) != 1 || wallet.idempotencyKeys[0] != wantKey {
		t.Fatalf("idempotency keys = %v, want exactly [%q] — the sweep must reuse the same key the async path uses", wallet.idempotencyKeys, wantKey)
	}
}

func TestRunFailsStaleOrderWhenWalletLedgerReportsNotPaid(t *testing.T) {
	repo := memory.NewOrderRepository()
	order := seedStaleOrder(t, repo, 10*time.Minute)
	wallet := &stubWallet{paid: false}
	r := newReconciler(repo, wallet)

	resolved, err := r.Run(context.Background())
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if resolved != 1 {
		t.Fatalf("resolved = %d, want 1", resolved)
	}

	saved, err := repo.FindByID(context.Background(), order.ID)
	if err != nil {
		t.Fatalf("FindByID: %v", err)
	}
	if saved.Status != domain.StatusFailed {
		t.Fatalf("Status = %q, want failed", saved.Status)
	}
}

func TestRunLeavesOrderPendingOnTransientWalletError(t *testing.T) {
	repo := memory.NewOrderRepository()
	order := seedStaleOrder(t, repo, 10*time.Minute)
	wallet := &stubWallet{err: errors.New("wallet-ledger unreachable")}
	r := newReconciler(repo, wallet)

	resolved, err := r.Run(context.Background())
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if resolved != 0 {
		t.Fatalf("resolved = %d, want 0 — a transient error must not settle the order", resolved)
	}

	saved, err := repo.FindByID(context.Background(), order.ID)
	if err != nil {
		t.Fatalf("FindByID: %v", err)
	}
	if saved.Status != domain.StatusPending {
		t.Fatalf("Status = %q, want pending (untouched)", saved.Status)
	}
}

func TestRunIgnoresOrdersNotYetStale(t *testing.T) {
	repo := memory.NewOrderRepository()
	seedStaleOrder(t, repo, 10*time.Second) // well under the 5-minute threshold
	wallet := &stubWallet{paid: true}
	r := newReconciler(repo, wallet)

	resolved, err := r.Run(context.Background())
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if resolved != 0 {
		t.Fatalf("resolved = %d, want 0 — a fresh order must not be swept", resolved)
	}
	if len(wallet.idempotencyKeys) != 0 {
		t.Fatalf("wallet-ledger called %d times, want 0", len(wallet.idempotencyKeys))
	}
}
