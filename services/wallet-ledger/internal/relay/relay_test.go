package relay_test

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"testing"
	"time"

	"github.com/ekiametis91/fintech-platform-kit/pkg/events"
	"github.com/ekiametis91/fintech-platform-kit/services/wallet-ledger/internal/relay"
	"github.com/google/uuid"
)

// fakePublisher lets a test control exactly which Publish calls fail,
// and records every call it saw, in order.
type fakePublisher struct {
	failOn   map[uuid.UUID]error
	received []events.Envelope
}

func (f *fakePublisher) Publish(_ context.Context, _ string, event events.Envelope) error {
	f.received = append(f.received, event)
	if err, ok := f.failOn[event.ID]; ok {
		return err
	}
	return nil
}

func discardLogger() *slog.Logger {
	return slog.New(slog.NewTextHandler(io.Discard, nil))
}

func TestTickPublishesAndMarksEveryPendingEvent(t *testing.T) {
	outbox := events.NewInMemoryOutbox()
	e1 := events.NewEnvelope("WalletOpened", nil, "Wallet", "wallet-1")
	e2 := events.NewEnvelope("FundsDeposited", nil, "Wallet", "wallet-1")
	_ = outbox.Write(context.Background(), nil, e1)
	_ = outbox.Write(context.Background(), nil, e2)

	publisher := &fakePublisher{}
	r := relay.New(outbox, publisher, "wallet-ledger.events", 10, discardLogger())

	if err := r.Tick(context.Background()); err != nil {
		t.Fatalf("Tick: %v", err)
	}

	if len(publisher.received) != 2 {
		t.Fatalf("got %d published events, want 2", len(publisher.received))
	}

	pending, err := outbox.FetchUnpublished(context.Background(), 0)
	if err != nil {
		t.Fatalf("FetchUnpublished: %v", err)
	}
	if len(pending) != 0 {
		t.Fatalf("got %d still-pending events after Tick, want 0", len(pending))
	}
}

func TestTickWithNoPendingEventsIsANoop(t *testing.T) {
	outbox := events.NewInMemoryOutbox()
	publisher := &fakePublisher{}
	r := relay.New(outbox, publisher, "wallet-ledger.events", 10, discardLogger())

	if err := r.Tick(context.Background()); err != nil {
		t.Fatalf("Tick: %v", err)
	}
	if len(publisher.received) != 0 {
		t.Fatalf("got %d published events, want 0", len(publisher.received))
	}
}

func TestTickStopsAtFirstFailureAndOnlyMarksEarlierSuccesses(t *testing.T) {
	outbox := events.NewInMemoryOutbox()
	e1 := events.NewEnvelope("WalletOpened", nil, "Wallet", "wallet-1")
	e2 := events.NewEnvelope("FundsDeposited", nil, "Wallet", "wallet-1")
	e3 := events.NewEnvelope("FundsWithdrawn", nil, "Wallet", "wallet-1")
	_ = outbox.Write(context.Background(), nil, e1)
	_ = outbox.Write(context.Background(), nil, e2)
	_ = outbox.Write(context.Background(), nil, e3)

	boom := errors.New("broker unavailable")
	publisher := &fakePublisher{failOn: map[uuid.UUID]error{e2.ID: boom}}
	r := relay.New(outbox, publisher, "wallet-ledger.events", 10, discardLogger())

	err := r.Tick(context.Background())
	if !errors.Is(err, boom) {
		t.Fatalf("Tick error = %v, want it to wrap boom", err)
	}

	pending, fetchErr := outbox.FetchUnpublished(context.Background(), 0)
	if fetchErr != nil {
		t.Fatalf("FetchUnpublished: %v", fetchErr)
	}
	if len(pending) != 2 {
		t.Fatalf("got %d still-pending events, want 2 (e2 and e3, since e2 failed and e3 was never attempted)", len(pending))
	}
	for _, p := range pending {
		if p.ID == e1.ID {
			t.Fatal("e1 succeeded and should have been marked published, but it is still pending")
		}
	}
}

func TestTickRespectsBatchSize(t *testing.T) {
	outbox := events.NewInMemoryOutbox()
	for i := 0; i < 5; i++ {
		_ = outbox.Write(context.Background(), nil, events.NewEnvelope("X", nil, "Agg", "1"))
	}

	publisher := &fakePublisher{}
	r := relay.New(outbox, publisher, "topic", 2, discardLogger())

	if err := r.Tick(context.Background()); err != nil {
		t.Fatalf("Tick: %v", err)
	}
	if len(publisher.received) != 2 {
		t.Fatalf("got %d published events, want exactly batchSize=2", len(publisher.received))
	}
}

func TestRunStopsCleanlyOnContextCancellation(t *testing.T) {
	outbox := events.NewInMemoryOutbox()
	publisher := &fakePublisher{}
	r := relay.New(outbox, publisher, "topic", 10, discardLogger())

	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- r.Run(ctx, time.Millisecond) }()

	cancel()

	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("Run returned %v after cancellation, want nil", err)
		}
	case <-time.After(time.Second):
		t.Fatal("Run did not return after context cancellation")
	}
}
