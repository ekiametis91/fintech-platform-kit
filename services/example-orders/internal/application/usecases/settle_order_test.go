package usecases

import (
	"context"
	"io"
	"log/slog"
	"testing"

	"github.com/ekiametis91/fintech-platform-kit/pkg/events"
	"github.com/ekiametis91/fintech-platform-kit/services/example-orders/internal/adapters/outbound/memory"
	"github.com/ekiametis91/fintech-platform-kit/services/example-orders/internal/domain"
)

func newWalletPaidOrder(t *testing.T, repo *memory.OrderRepository, outbox events.OutboxWriter) *domain.Order {
	t.Helper()
	order, err := domain.NewOrder("customer-1", "wallet-1", sampleItems())
	if err != nil {
		t.Fatalf("domain.NewOrder() error = %v", err)
	}
	if err := persistOrder(context.Background(), repo, outbox, order); err != nil {
		t.Fatalf("persistOrder() error = %v", err)
	}
	return order
}

func TestSettleOrderConfirmsOnPaid(t *testing.T) {
	repo := memory.NewOrderRepository()
	outbox := events.NewInMemoryOutbox()
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	order := newWalletPaidOrder(t, repo, outbox)

	uc := NewSettleOrderUseCase(repo, outbox, logger)
	if err := uc.Execute(context.Background(), order.ID, true); err != nil {
		t.Fatalf("Execute() error = %v", err)
	}

	saved, err := repo.FindByID(context.Background(), order.ID)
	if err != nil {
		t.Fatalf("FindByID() error = %v", err)
	}
	if saved.Status != domain.StatusConfirmed {
		t.Fatalf("Status = %q, want confirmed", saved.Status)
	}

	unpublished, err := outbox.FetchUnpublished(context.Background(), 0)
	if err != nil {
		t.Fatalf("FetchUnpublished() error = %v", err)
	}
	// OrderCreated (from persistOrder's own setup call) + OrderConfirmed
	// (from this Execute) — proving settlement writes its own outbox
	// entry on top of whatever creation already wrote.
	var sawConfirmed bool
	for _, env := range unpublished {
		if env.Type == "OrderConfirmed" {
			sawConfirmed = true
		}
	}
	if !sawConfirmed {
		t.Fatalf("outbox events = %+v, want an OrderConfirmed envelope", unpublished)
	}
}

func TestSettleOrderFailsOnNotPaid(t *testing.T) {
	repo := memory.NewOrderRepository()
	outbox := events.NewInMemoryOutbox()
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	order := newWalletPaidOrder(t, repo, outbox)

	uc := NewSettleOrderUseCase(repo, outbox, logger)
	if err := uc.Execute(context.Background(), order.ID, false); err != nil {
		t.Fatalf("Execute() error = %v", err)
	}

	saved, err := repo.FindByID(context.Background(), order.ID)
	if err != nil {
		t.Fatalf("FindByID() error = %v", err)
	}
	if saved.Status != domain.StatusFailed {
		t.Fatalf("Status = %q, want failed", saved.Status)
	}
}

// TestSettleOrderOnAlreadySettledOrderIsIdempotent exercises the case
// a redelivered Kafka message (at-least-once) produces: the consumer
// calling Execute a second time on an order Confirm already moved out
// of Pending. domain.Order.Confirm/Fail already reject that transition
// — this proves the use case surfaces that error rather than silently
// double-writing a second OrderConfirmed.
func TestSettleOrderOnAlreadySettledOrderIsIdempotent(t *testing.T) {
	repo := memory.NewOrderRepository()
	outbox := events.NewInMemoryOutbox()
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	order := newWalletPaidOrder(t, repo, outbox)

	uc := NewSettleOrderUseCase(repo, outbox, logger)
	if err := uc.Execute(context.Background(), order.ID, true); err != nil {
		t.Fatalf("first Execute() error = %v", err)
	}
	if err := uc.Execute(context.Background(), order.ID, true); err == nil {
		t.Fatalf("second Execute() error = nil, want a transition error — Pending->Confirmed only happens once")
	}
}
