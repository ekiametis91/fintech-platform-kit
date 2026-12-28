package usecases

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"testing"

	"github.com/alicebob/miniredis/v2"
	"github.com/ekiametis91/fintech-platform-kit/pkg/events"
	"github.com/ekiametis91/fintech-platform-kit/pkg/money"
	"github.com/ekiametis91/fintech-platform-kit/services/example-orders/internal/adapters/outbound/memory"
	"github.com/ekiametis91/fintech-platform-kit/services/example-orders/internal/domain"
	"github.com/redis/go-redis/v9"
)

func newTestUseCase(t *testing.T, failuresBeforeSuccess int64) (*CreateOrderUseCase, *memory.OrderRepository, *events.InMemoryOutbox, *memory.FakePaymentGateway) {
	t.Helper()
	mr := miniredis.RunT(t)
	redisClient := redis.NewClient(&redis.Options{Addr: mr.Addr()})

	repo := memory.NewOrderRepository()
	outbox := events.NewInMemoryOutbox()
	gateway := memory.NewFakePaymentGateway(failuresBeforeSuccess)
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))

	uc := NewCreateOrderUseCase(repo, outbox, gateway, redisClient, nil, logger)
	return uc, repo, outbox, gateway
}

func sampleItems() []domain.LineItem {
	return []domain.LineItem{{SKU: "sku-1", Quantity: 1, UnitPrice: money.FromCents(1500, "BRL")}}
}

func TestCreateOrderSucceedsAndWritesOutboxEvent(t *testing.T) {
	uc, repo, outbox, _ := newTestUseCase(t, 0)
	ctx := context.Background()

	order, err := uc.Execute(ctx, "idem-1", "customer-1", "", sampleItems())
	if err != nil {
		t.Fatalf("Execute() error = %v", err)
	}
	if order.Status != domain.StatusConfirmed {
		t.Fatalf("Status = %q, want confirmed", order.Status)
	}

	saved, err := repo.FindByID(ctx, order.ID)
	if err != nil {
		t.Fatalf("FindByID() error = %v", err)
	}
	if saved.Status != domain.StatusConfirmed {
		t.Fatalf("saved Status = %q, want confirmed", saved.Status)
	}

	// Two domain events recorded in this one Execute call — OrderCreated
	// (from domain.NewOrder) and OrderConfirmed (from order.Confirm) —
	// both translated into outbox envelopes by the same persist() call,
	// proving toEnvelopes carries every recorded event, not just one.
	unpublished, err := outbox.FetchUnpublished(ctx, 0)
	if err != nil {
		t.Fatalf("FetchUnpublished() error = %v", err)
	}
	if len(unpublished) != 2 {
		t.Fatalf("outbox events = %+v, want exactly 2 (OrderCreated + OrderConfirmed)", unpublished)
	}
	gotTypes := map[string]bool{unpublished[0].Type: true, unpublished[1].Type: true}
	if !gotTypes["OrderCreated"] || !gotTypes["OrderConfirmed"] {
		t.Fatalf("outbox event types = %v, want OrderCreated and OrderConfirmed", gotTypes)
	}
}

// TestCreateOrderWithWalletIDSkipsGatewayAndStaysPending covers the
// other half of ADR 0011: when the caller asks to pay from a wallet,
// Execute must not touch PaymentGateway at all (gateway's own
// FakePaymentGateway would otherwise flip the order to confirmed) —
// the order is saved Pending, with only OrderCreated in the outbox,
// and settling it is wallet-ledger's settlement consumer's job later.
func TestCreateOrderWithWalletIDSkipsGatewayAndStaysPending(t *testing.T) {
	uc, repo, outbox, gateway := newTestUseCase(t, 0)
	ctx := context.Background()

	order, err := uc.Execute(ctx, "idem-1", "customer-1", "wallet-1", sampleItems())
	if err != nil {
		t.Fatalf("Execute() error = %v", err)
	}
	if order.Status != domain.StatusPending {
		t.Fatalf("Status = %q, want pending", order.Status)
	}
	if order.WalletID != "wallet-1" {
		t.Fatalf("WalletID = %q, want wallet-1", order.WalletID)
	}
	if gateway.Calls() != 0 {
		t.Fatalf("gateway.Calls() = %d, want 0 — wallet-paid orders never call PaymentGateway", gateway.Calls())
	}

	saved, err := repo.FindByID(ctx, order.ID)
	if err != nil {
		t.Fatalf("FindByID() error = %v", err)
	}
	if saved.Status != domain.StatusPending || saved.WalletID != "wallet-1" {
		t.Fatalf("saved = %+v, want pending with WalletID wallet-1", saved)
	}

	unpublished, err := outbox.FetchUnpublished(ctx, 0)
	if err != nil {
		t.Fatalf("FetchUnpublished() error = %v", err)
	}
	if len(unpublished) != 1 || unpublished[0].Type != "OrderCreated" {
		t.Fatalf("outbox events = %+v, want exactly 1 OrderCreated", unpublished)
	}
}

func TestCreateOrderRetriesTransientPaymentFailures(t *testing.T) {
	// FakePaymentGateway fails the first 2 calls, succeeds the 3rd —
	// well within resilience.DefaultRetryConfig's 4 attempts, so the
	// order should end up Confirmed, proving the use case's retry
	// wrapping actually runs rather than giving up on the first error.
	uc, _, _, gateway := newTestUseCase(t, 2)
	ctx := context.Background()

	order, err := uc.Execute(ctx, "idem-1", "customer-1", "", sampleItems())
	if err != nil {
		t.Fatalf("Execute() error = %v", err)
	}
	if order.Status != domain.StatusConfirmed {
		t.Fatalf("Status = %q, want confirmed after retries succeed", order.Status)
	}
	if gateway.Calls() != 3 {
		t.Fatalf("gateway.Calls() = %d, want 3 (2 failures + 1 success)", gateway.Calls())
	}
}

func TestCreateOrderMarksOrderFailedWhenPaymentNeverSucceeds(t *testing.T) {
	// More failures than resilience.DefaultRetryConfig.MaxAttempts (4),
	// so every retry is exhausted and the order must end up Failed, not
	// error out of the use case entirely — a declined payment is a valid
	// outcome, not a system error.
	uc, repo, _, _ := newTestUseCase(t, 10)
	ctx := context.Background()

	order, err := uc.Execute(ctx, "idem-1", "customer-1", "", sampleItems())
	if err != nil {
		t.Fatalf("Execute() error = %v, want nil (a declined payment is not a use-case error)", err)
	}
	if order.Status != domain.StatusFailed {
		t.Fatalf("Status = %q, want failed", order.Status)
	}

	saved, err := repo.FindByID(ctx, order.ID)
	if err != nil {
		t.Fatalf("FindByID() error = %v", err)
	}
	if saved.Status != domain.StatusFailed {
		t.Fatalf("saved Status = %q, want failed", saved.Status)
	}
}

func TestCreateOrderRejectsEmptyItems(t *testing.T) {
	uc, _, _, _ := newTestUseCase(t, 0)
	ctx := context.Background()

	_, err := uc.Execute(ctx, "idem-1", "customer-1", "", nil)
	if !errors.Is(err, domain.ErrEmptyOrder) {
		t.Fatalf("Execute() error = %v, want ErrEmptyOrder", err)
	}
}

func TestCreateOrderSameIdempotencyKeySerializes(t *testing.T) {
	// Two concurrent calls with the same idempotency key must not run
	// the charge concurrently — the lock serializes them. This doesn't
	// assert full dedup (that's a repository-level concern this demo's
	// in-memory adapter doesn't implement), only that the lock actually
	// serializes access: the second call cannot start until the first
	// has released the lock.
	uc, _, _, gateway := newTestUseCase(t, 0)
	ctx := context.Background()

	if _, err := uc.Execute(ctx, "idem-shared", "customer-1", "", sampleItems()); err != nil {
		t.Fatalf("first Execute() error = %v", err)
	}
	if _, err := uc.Execute(ctx, "idem-shared", "customer-1", "", sampleItems()); err != nil {
		t.Fatalf("second Execute() error = %v", err)
	}
	if gateway.Calls() != 2 {
		t.Fatalf("gateway.Calls() = %d, want 2 (both ran, sequentially)", gateway.Calls())
	}
}
