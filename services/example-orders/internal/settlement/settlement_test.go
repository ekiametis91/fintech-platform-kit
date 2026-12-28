package settlement_test

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"testing"
	"time"

	"github.com/ekiametis91/fintech-platform-kit/pkg/events"
	"github.com/ekiametis91/fintech-platform-kit/pkg/money"
	"github.com/ekiametis91/fintech-platform-kit/services/example-orders/internal/adapters/outbound/memory"
	"github.com/ekiametis91/fintech-platform-kit/services/example-orders/internal/application/usecases"
	"github.com/ekiametis91/fintech-platform-kit/services/example-orders/internal/domain"
	"github.com/ekiametis91/fintech-platform-kit/services/example-orders/internal/settlement"
)

const walletTopic = "wallet-ledger.events"

func discardLogger() *slog.Logger {
	return slog.New(slog.NewTextHandler(io.Discard, nil))
}

type fixture struct {
	repo   *memory.OrderRepository
	outbox *events.InMemoryOutbox
	broker *events.InMemoryBroker
	inbox  *events.InMemoryInbox
}

func newFixture() (fixture, *settlement.Consumer) {
	f := fixture{
		repo:   memory.NewOrderRepository(),
		outbox: events.NewInMemoryOutbox(),
		broker: events.NewInMemoryBroker(),
		inbox:  events.NewInMemoryInbox(),
	}
	settle := usecases.NewSettleOrderUseCase(f.repo, f.outbox, discardLogger())
	consumer := settlement.New(f.broker, f.inbox, settle, discardLogger())
	return f, consumer
}

// newPendingWalletOrder builds and saves a Pending, wallet-paid order
// directly through repo.Save — this test only needs the order to
// exist for SettleOrderUseCase.Execute to find and transition; it
// doesn't assert anything about the outbox entries creating it would
// have written, so there's no need to go through persistOrder (an
// unexported helper this _test package, outside usecases, can't call
// anyway).
func newPendingWalletOrder(t *testing.T, repo *memory.OrderRepository) *domain.Order {
	t.Helper()
	order, err := domain.NewOrder("customer-1", "wallet-1", []domain.LineItem{{
		SKU: "sku-1", Quantity: 1, UnitPrice: money.FromCents(1500, "BRL"),
	}})
	if err != nil {
		t.Fatalf("domain.NewOrder: %v", err)
	}
	order.ClearEvents()
	if err := repo.Save(context.Background(), nil, order); err != nil {
		t.Fatalf("Save: %v", err)
	}
	return order
}

func settledEnvelope(t *testing.T, orderID, outcome string) events.Envelope {
	t.Helper()
	payload, err := json.Marshal(struct {
		OrderID string `json:"order_id"`
		Outcome string `json:"outcome"`
		Reason  string `json:"reason,omitempty"`
	}{OrderID: orderID, Outcome: outcome})
	if err != nil {
		t.Fatalf("marshal OrderPaymentSettled: %v", err)
	}
	return events.NewEnvelope("OrderPaymentSettled", payload, "Order", orderID)
}

func publishUntil(t *testing.T, ctx context.Context, broker *events.InMemoryBroker, envelope events.Envelope, check func() bool) {
	t.Helper()
	deadline := time.Now().Add(time.Second)
	for {
		if err := broker.Publish(ctx, walletTopic, envelope); err != nil {
			t.Fatalf("publish: %v", err)
		}
		if check() {
			return
		}
		if time.Now().After(deadline) {
			t.Fatal("condition was never met")
		}
		time.Sleep(time.Millisecond)
	}
}

func TestConsumerConfirmsOrderOnPaid(t *testing.T) {
	f, consumer := newFixture()
	order := newPendingWalletOrder(t, f.repo)

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go func() { _ = consumer.Run(ctx, walletTopic) }()

	envelope := settledEnvelope(t, order.ID.String(), "paid")
	publishUntil(t, ctx, f.broker, envelope, func() bool {
		saved, err := f.repo.FindByID(ctx, order.ID)
		if err != nil {
			t.Fatalf("FindByID: %v", err)
		}
		return saved.Status == domain.StatusConfirmed
	})
}

func TestConsumerFailsOrderOnNotPaid(t *testing.T) {
	f, consumer := newFixture()
	order := newPendingWalletOrder(t, f.repo)

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go func() { _ = consumer.Run(ctx, walletTopic) }()

	envelope := settledEnvelope(t, order.ID.String(), "failed")
	publishUntil(t, ctx, f.broker, envelope, func() bool {
		saved, err := f.repo.FindByID(ctx, order.ID)
		if err != nil {
			t.Fatalf("FindByID: %v", err)
		}
		return saved.Status == domain.StatusFailed
	})
}

func TestConsumerRedeliveryAfterSettlingIsANoOp(t *testing.T) {
	f, consumer := newFixture()
	order := newPendingWalletOrder(t, f.repo)

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go func() { _ = consumer.Run(ctx, walletTopic) }()

	envelope := settledEnvelope(t, order.ID.String(), "paid")
	publishUntil(t, ctx, f.broker, envelope, func() bool {
		saved, err := f.repo.FindByID(ctx, order.ID)
		if err != nil {
			t.Fatalf("FindByID: %v", err)
		}
		return saved.Status == domain.StatusConfirmed
	})

	// Redeliver the exact same envelope (the inbox recognizes it) and,
	// for good measure, a second, distinct OrderPaymentSettled with
	// the same order id (simulating this consumer's own crash after
	// settling but before marking the inbox, so wallet-ledger's at-
	// least-once delivery sends a fresh event ID for the same order).
	// Either way, Confirm()'s own one-shot invariant is what actually
	// prevents a second transition — isTransitionError's job is only
	// to make that expected case a quiet no-op, not an error the
	// consumer keeps retrying forever.
	if err := f.broker.Publish(ctx, walletTopic, envelope); err != nil {
		t.Fatalf("redeliver: %v", err)
	}
	second := settledEnvelope(t, order.ID.String(), "paid")
	if err := f.broker.Publish(ctx, walletTopic, second); err != nil {
		t.Fatalf("publish second: %v", err)
	}
	time.Sleep(50 * time.Millisecond)

	saved, err := f.repo.FindByID(ctx, order.ID)
	if err != nil {
		t.Fatalf("FindByID: %v", err)
	}
	if saved.Status != domain.StatusConfirmed {
		t.Fatalf("Status = %q, want confirmed", saved.Status)
	}
}
