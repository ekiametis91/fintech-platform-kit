package projector_test

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"testing"
	"time"

	"github.com/ekiametis91/fintech-platform-kit/pkg/events"
	"github.com/ekiametis91/fintech-platform-kit/services/wallet-ledger/internal/adapters/outbound/memory"
	"github.com/ekiametis91/fintech-platform-kit/services/wallet-ledger/internal/application/ports"
	"github.com/ekiametis91/fintech-platform-kit/services/wallet-ledger/internal/domain"
	"github.com/ekiametis91/fintech-platform-kit/services/wallet-ledger/internal/projector"
	"github.com/google/uuid"
)

func discardLogger() *slog.Logger {
	return slog.New(slog.NewTextHandler(io.Discard, nil))
}

func depositEnvelope(t *testing.T, walletID uuid.UUID) events.Envelope {
	t.Helper()
	payload, err := json.Marshal(domain.FundsDeposited{
		WalletID:    walletID,
		OwnerID:     "owner-1",
		Amount:      1000,
		Currency:    "BRL",
		ReferenceID: "ref-1",
		OccurredAt:  time.Now().UTC(),
	})
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	return events.NewEnvelope("FundsDeposited", payload, "Wallet", walletID.String())
}

func TestProjectorIndexesRecognizedEventsExactlyOnce(t *testing.T) {
	broker := events.NewInMemoryBroker()
	inbox := events.NewInMemoryInbox()
	search := memory.NewTransactionSearch()
	p := projector.New(broker, inbox, search, discardLogger())

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go func() { _ = p.Run(ctx, "wallet-ledger.events") }()

	walletID := uuid.New()
	envelope := depositEnvelope(t, walletID)

	waitUntilIndexed(t, ctx, broker, "wallet-ledger.events", envelope, search, walletID)
	// Redeliver the exact same event — simulating Kafka's
	// at-least-once semantics. By now the subscriber is registered
	// for certain, so one more Publish is enough to prove redelivery
	// is a no-op.
	if err := broker.Publish(ctx, "wallet-ledger.events", envelope); err != nil {
		t.Fatalf("redeliver: %v", err)
	}

	views, err := search.Search(ctx, ports.TransactionSearchFilter{WalletID: walletID})
	if err != nil {
		t.Fatalf("Search: %v", err)
	}
	if len(views) != 1 {
		t.Fatalf("got %d indexed views after redelivery, want exactly 1", len(views))
	}
	if views[0].EntryID != envelope.ID || views[0].AmountCents != 1000 || views[0].Direction != "credit" {
		t.Fatalf("got %+v", views[0])
	}
}

func TestProjectorIgnoresUnrecognizedEventTypes(t *testing.T) {
	broker := events.NewInMemoryBroker()
	inbox := events.NewInMemoryInbox()
	search := memory.NewTransactionSearch()
	p := projector.New(broker, inbox, search, discardLogger())

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go func() { _ = p.Run(ctx, "wallet-ledger.events") }()

	walletID := uuid.New()
	payload, err := json.Marshal(domain.WalletOpened{WalletID: walletID, OwnerID: "owner-1", Currency: "BRL", OccurredAt: time.Now().UTC()})
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	envelope := events.NewEnvelope("WalletOpened", payload, "Wallet", walletID.String())

	// There is nothing to wait for being indexed (this event type is
	// never indexed), so just give the subscriber a moment to be
	// registered before publishing once.
	deadline := time.Now().Add(100 * time.Millisecond)
	for time.Now().Before(deadline) {
		time.Sleep(time.Millisecond)
	}
	if err := broker.Publish(ctx, "wallet-ledger.events", envelope); err != nil {
		t.Fatalf("publish: %v", err)
	}

	views, err := search.Search(ctx, ports.TransactionSearchFilter{WalletID: walletID})
	if err != nil {
		t.Fatalf("Search: %v", err)
	}
	if len(views) != 0 {
		t.Fatalf("got %d indexed views for a WalletOpened event, want 0", len(views))
	}
}

func waitUntilIndexed(t *testing.T, ctx context.Context, broker *events.InMemoryBroker, topic string, envelope events.Envelope, search *memory.TransactionSearch, walletID uuid.UUID) {
	t.Helper()
	deadline := time.Now().Add(time.Second)
	for {
		if err := broker.Publish(ctx, topic, envelope); err != nil {
			t.Fatalf("publish: %v", err)
		}
		views, err := search.Search(ctx, ports.TransactionSearchFilter{WalletID: walletID})
		if err != nil {
			t.Fatalf("Search: %v", err)
		}
		if len(views) > 0 {
			return
		}
		if time.Now().After(deadline) {
			t.Fatal("event was never indexed")
		}
		time.Sleep(time.Millisecond)
	}
}
