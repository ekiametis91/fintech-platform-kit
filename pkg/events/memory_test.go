package events

import (
	"context"
	"testing"

	"github.com/google/uuid"
)

func TestOutboxFetchUnpublishedThenMarkPublished(t *testing.T) {
	ctx := context.Background()
	outbox := NewInMemoryOutbox()

	e1 := NewEnvelope("OrderCreated", []byte(`{"id":"1"}`), "Order", "1")
	e2 := NewEnvelope("OrderCreated", []byte(`{"id":"2"}`), "Order", "2")

	if err := outbox.Write(ctx, nil, e1); err != nil {
		t.Fatalf("Write(e1) error = %v", err)
	}
	if err := outbox.Write(ctx, nil, e2); err != nil {
		t.Fatalf("Write(e2) error = %v", err)
	}

	unpublished, err := outbox.FetchUnpublished(ctx, 0)
	if err != nil {
		t.Fatalf("FetchUnpublished() error = %v", err)
	}
	if len(unpublished) != 2 {
		t.Fatalf("FetchUnpublished() returned %d events, want 2", len(unpublished))
	}

	if err := outbox.MarkPublished(ctx, []uuid.UUID{e1.ID}); err != nil {
		t.Fatalf("MarkPublished() error = %v", err)
	}

	remaining, err := outbox.FetchUnpublished(ctx, 0)
	if err != nil {
		t.Fatalf("second FetchUnpublished() error = %v", err)
	}
	if len(remaining) != 1 || remaining[0].ID != e2.ID {
		t.Fatalf("FetchUnpublished() after MarkPublished = %+v, want only e2", remaining)
	}
}

func TestOutboxFetchUnpublishedRespectsLimit(t *testing.T) {
	ctx := context.Background()
	outbox := NewInMemoryOutbox()

	for i := 0; i < 5; i++ {
		event := NewEnvelope("OrderCreated", nil, "Order", "x")
		if err := outbox.Write(ctx, nil, event); err != nil {
			t.Fatalf("Write() error = %v", err)
		}
	}

	batch, err := outbox.FetchUnpublished(ctx, 3)
	if err != nil {
		t.Fatalf("FetchUnpublished() error = %v", err)
	}
	if len(batch) != 3 {
		t.Fatalf("FetchUnpublished(limit=3) returned %d events, want 3", len(batch))
	}
}

func TestInboxDedupesPerConsumer(t *testing.T) {
	ctx := context.Background()
	inbox := NewInMemoryInbox()
	event := NewEnvelope("PaymentConfirmed", nil, "Payment", "1")

	processed, err := inbox.AlreadyProcessed(ctx, nil, "billing-worker", event.ID)
	if err != nil {
		t.Fatalf("AlreadyProcessed() error = %v", err)
	}
	if processed {
		t.Fatal("AlreadyProcessed() = true before MarkProcessed, want false")
	}

	if err := inbox.MarkProcessed(ctx, nil, "billing-worker", event.ID); err != nil {
		t.Fatalf("MarkProcessed() error = %v", err)
	}

	processed, err = inbox.AlreadyProcessed(ctx, nil, "billing-worker", event.ID)
	if err != nil {
		t.Fatalf("second AlreadyProcessed() error = %v", err)
	}
	if !processed {
		t.Fatal("AlreadyProcessed() = false after MarkProcessed, want true")
	}

	// A different consumer must not see it as processed — the dedupe key
	// is per (consumer, event), not global.
	processedByOther, err := inbox.AlreadyProcessed(ctx, nil, "notification-worker", event.ID)
	if err != nil {
		t.Fatalf("AlreadyProcessed(other consumer) error = %v", err)
	}
	if processedByOther {
		t.Fatal("AlreadyProcessed(other consumer) = true, want false (dedupe must be per-consumer)")
	}
}
