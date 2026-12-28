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
	"github.com/ekiametis91/fintech-platform-kit/pkg/resilience"
	"github.com/ekiametis91/fintech-platform-kit/services/wallet-ledger/internal/adapters/outbound/memory"
	"github.com/ekiametis91/fintech-platform-kit/services/wallet-ledger/internal/application/ports"
	"github.com/ekiametis91/fintech-platform-kit/services/wallet-ledger/internal/application/usecases"
	"github.com/ekiametis91/fintech-platform-kit/services/wallet-ledger/internal/domain"
	"github.com/ekiametis91/fintech-platform-kit/services/wallet-ledger/internal/settlement"
	"github.com/google/uuid"
)

const ordersTopic = "example-orders.events"

func discardLogger() *slog.Logger {
	return slog.New(slog.NewTextHandler(io.Discard, nil))
}

func fastRetry() resilience.RetryConfig {
	return resilience.RetryConfig{MaxAttempts: 2, BaseDelay: time.Microsecond, MaxDelay: time.Microsecond}
}

func newBreaker() *resilience.Breaker[bool] {
	return resilience.NewBreaker[bool](resilience.BreakerConfig{
		Name:                      "test-settlement-fraud-check",
		MaxRequestsHalfOpen:       1,
		OpenTimeout:               time.Minute,
		TripOnConsecutiveFailures: 10,
	})
}

// alwaysDenies is a ports.FraudCheck stub this test package needs
// that memory.FraudCheck itself cannot provide — memory.FraudCheck
// only ever fails transiently before approving, it never actually
// denies (see its own doc comment) — so a dedicated fake is the only
// way to exercise settlement's fraud_check_denied classification.
type alwaysDenies struct{}

func (alwaysDenies) Approve(ctx context.Context, walletID uuid.UUID, amount money.Money) (bool, error) {
	return false, nil
}

type fixture struct {
	wallets *memory.WalletRepository
	ledger  *memory.LedgerRepository
	outbox  *events.InMemoryOutbox
	broker  *events.InMemoryBroker
	inbox   *events.InMemoryInbox
}

func newFixture(fraud ports.FraudCheck) (fixture, *settlement.Consumer) {
	f := fixture{
		wallets: memory.NewWalletRepository(),
		ledger:  memory.NewLedgerRepository(),
		outbox:  events.NewInMemoryOutbox(),
		broker:  events.NewInMemoryBroker(),
		inbox:   events.NewInMemoryInbox(),
	}
	withdraw := usecases.NewWithdrawUseCase(f.wallets, f.ledger, f.outbox, memory.NewIdempotencyStore(), fraud, newBreaker(), fastRetry(), discardLogger())
	consumer := settlement.New(f.broker, f.inbox, withdraw, f.outbox, discardLogger())
	return f, consumer
}

func seedWallet(t *testing.T, wallets *memory.WalletRepository, balanceCents int64) *domain.Wallet {
	t.Helper()
	wallet := domain.NewWallet("owner-1", "BRL")
	if err := wallets.Save(context.Background(), nil, wallet); err != nil {
		t.Fatalf("seed wallet (open): %v", err)
	}
	if balanceCents > 0 {
		if err := wallet.Deposit(money.FromCents(balanceCents, "BRL"), "seed"); err != nil {
			t.Fatalf("seed deposit: %v", err)
		}
		if err := wallets.Save(context.Background(), nil, wallet); err != nil {
			t.Fatalf("seed wallet (fund): %v", err)
		}
	}
	return wallet
}

func orderCreatedPayload(t *testing.T, orderID, walletID string, totalCents int64) []byte {
	t.Helper()
	payload, err := json.Marshal(struct {
		OrderID    string `json:"order_id"`
		CustomerID string `json:"customer_id"`
		WalletID   string `json:"wallet_id,omitempty"`
		TotalCents int64  `json:"total_cents"`
		Currency   string `json:"currency"`
	}{OrderID: orderID, CustomerID: "customer-1", WalletID: walletID, TotalCents: totalCents, Currency: "BRL"})
	if err != nil {
		t.Fatalf("marshal OrderCreated: %v", err)
	}
	return payload
}

// publishUntil re-publishes envelope (InMemoryBroker.Subscribe runs
// asynchronously, same as internal/projector's own tests) until check
// reports the consumer's effect has landed, or fails the test after a
// second — the same pattern projector_test.go's waitUntilIndexed
// uses, generalized to whatever condition each test below needs.
func publishUntil(t *testing.T, ctx context.Context, broker *events.InMemoryBroker, envelope events.Envelope, check func() bool) {
	t.Helper()
	deadline := time.Now().Add(time.Second)
	for {
		if err := broker.Publish(ctx, ordersTopic, envelope); err != nil {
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

func settledPayload(t *testing.T, f fixture) (string, string, bool) {
	t.Helper()
	unpublished, err := f.outbox.FetchUnpublished(context.Background(), 0)
	if err != nil {
		t.Fatalf("FetchUnpublished: %v", err)
	}
	for _, env := range unpublished {
		if env.Type != "OrderPaymentSettled" {
			continue
		}
		var decoded struct {
			OrderID string `json:"order_id"`
			Outcome string `json:"outcome"`
			Reason  string `json:"reason,omitempty"`
		}
		if err := json.Unmarshal(env.Payload, &decoded); err != nil {
			t.Fatalf("decode OrderPaymentSettled: %v", err)
		}
		return decoded.Outcome, decoded.Reason, true
	}
	return "", "", false
}

func TestConsumerSettlesWalletPaidOrderAsPaid(t *testing.T) {
	f, consumer := newFixture(memory.NewFraudCheck(0))
	wallet := seedWallet(t, f.wallets, 1000)

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go func() { _ = consumer.Run(ctx, ordersTopic) }()

	envelope := events.NewEnvelope("OrderCreated", orderCreatedPayload(t, "order-1", wallet.ID.String(), 400), "Order", "order-1")

	var outcome, reason string
	publishUntil(t, ctx, f.broker, envelope, func() bool {
		var ok bool
		outcome, reason, ok = settledPayload(t, f)
		return ok
	})
	if outcome != "paid" || reason != "" {
		t.Fatalf("outcome = %q, reason = %q, want paid/\"\"", outcome, reason)
	}

	got, err := f.wallets.FindByID(ctx, wallet.ID)
	if err != nil {
		t.Fatalf("FindByID: %v", err)
	}
	if got.Balance.Cents() != 600 {
		t.Fatalf("balance = %d, want 600", got.Balance.Cents())
	}
}

func TestConsumerSettlesAsFailedOnInsufficientFunds(t *testing.T) {
	f, consumer := newFixture(memory.NewFraudCheck(0))
	wallet := seedWallet(t, f.wallets, 100)

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go func() { _ = consumer.Run(ctx, ordersTopic) }()

	envelope := events.NewEnvelope("OrderCreated", orderCreatedPayload(t, "order-2", wallet.ID.String(), 400), "Order", "order-2")

	var outcome, reason string
	publishUntil(t, ctx, f.broker, envelope, func() bool {
		var ok bool
		outcome, reason, ok = settledPayload(t, f)
		return ok
	})
	if outcome != "failed" || reason != "insufficient_funds" {
		t.Fatalf("outcome = %q, reason = %q, want failed/insufficient_funds", outcome, reason)
	}
}

func TestConsumerSettlesAsFailedOnFraudCheckDenied(t *testing.T) {
	f, consumer := newFixture(alwaysDenies{})
	wallet := seedWallet(t, f.wallets, 1000)

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go func() { _ = consumer.Run(ctx, ordersTopic) }()

	envelope := events.NewEnvelope("OrderCreated", orderCreatedPayload(t, "order-3", wallet.ID.String(), 400), "Order", "order-3")

	var outcome, reason string
	publishUntil(t, ctx, f.broker, envelope, func() bool {
		var ok bool
		outcome, reason, ok = settledPayload(t, f)
		return ok
	})
	if outcome != "failed" || reason != "fraud_check_denied" {
		t.Fatalf("outcome = %q, reason = %q, want failed/fraud_check_denied", outcome, reason)
	}
}

func TestConsumerIgnoresOrderCreatedWithoutWalletID(t *testing.T) {
	f, consumer := newFixture(memory.NewFraudCheck(0))

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go func() { _ = consumer.Run(ctx, ordersTopic) }()

	envelope := events.NewEnvelope("OrderCreated", orderCreatedPayload(t, "order-4", "", 400), "Order", "order-4")

	// There is nothing to poll for (this event is never settled), so
	// give the subscriber a moment to register, publish once, then
	// assert nothing ever landed in the outbox.
	deadline := time.Now().Add(100 * time.Millisecond)
	for time.Now().Before(deadline) {
		time.Sleep(time.Millisecond)
	}
	if err := f.broker.Publish(ctx, ordersTopic, envelope); err != nil {
		t.Fatalf("publish: %v", err)
	}
	time.Sleep(50 * time.Millisecond)

	if _, _, ok := settledPayload(t, f); ok {
		t.Fatal("got an OrderPaymentSettled event for an order with no wallet_id, want none")
	}
}

func TestConsumerRedeliveryIsIdempotent(t *testing.T) {
	f, consumer := newFixture(memory.NewFraudCheck(0))
	wallet := seedWallet(t, f.wallets, 1000)

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go func() { _ = consumer.Run(ctx, ordersTopic) }()

	envelope := events.NewEnvelope("OrderCreated", orderCreatedPayload(t, "order-5", wallet.ID.String(), 400), "Order", "order-5")
	publishUntil(t, ctx, f.broker, envelope, func() bool {
		_, _, ok := settledPayload(t, f)
		return ok
	})

	// Redeliver the exact same envelope — the inbox should recognize
	// it and skip, so the wallet is debited exactly once.
	if err := f.broker.Publish(ctx, ordersTopic, envelope); err != nil {
		t.Fatalf("redeliver: %v", err)
	}
	time.Sleep(50 * time.Millisecond)

	got, err := f.wallets.FindByID(ctx, wallet.ID)
	if err != nil {
		t.Fatalf("FindByID: %v", err)
	}
	if got.Balance.Cents() != 600 {
		t.Fatalf("balance = %d after redelivery, want 600 (debited exactly once)", got.Balance.Cents())
	}

	unpublished, err := f.outbox.FetchUnpublished(ctx, 0)
	if err != nil {
		t.Fatalf("FetchUnpublished: %v", err)
	}
	var settledCount int
	for _, env := range unpublished {
		if env.Type == "OrderPaymentSettled" {
			settledCount++
		}
	}
	if settledCount != 1 {
		t.Fatalf("got %d OrderPaymentSettled events after redelivery, want exactly 1", settledCount)
	}
}
