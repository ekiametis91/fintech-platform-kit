package events_test

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/ekiametis91/fintech-platform-kit/pkg/events"
)

func TestInMemoryBrokerPublishDeliversToSubscriber(t *testing.T) {
	broker := events.NewInMemoryBroker()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	var mu sync.Mutex
	var received []string

	done := make(chan error, 1)
	go func() {
		done <- broker.Subscribe(ctx, "orders", func(_ context.Context, e events.Envelope) error {
			mu.Lock()
			received = append(received, e.Type)
			mu.Unlock()
			return nil
		})
	}()

	// Subscribe registers under the broker's mutex before it blocks on
	// ctx.Done(); the retry loop below tolerates an early Publish that
	// finds no subscriber registered yet and simply tries again.
	deadline := time.Now().Add(time.Second)
	for {
		if err := broker.Publish(ctx, "orders", events.NewEnvelope("OrderCreated", nil, "Order", "order-1")); err != nil {
			t.Fatalf("Publish: %v", err)
		}
		mu.Lock()
		count := len(received)
		mu.Unlock()
		if count > 0 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("subscriber never received the published event")
		}
		time.Sleep(time.Millisecond)
	}

	mu.Lock()
	got := append([]string(nil), received...)
	mu.Unlock()
	for _, eventType := range got {
		if eventType != "OrderCreated" {
			t.Fatalf("got event type %q, want OrderCreated", eventType)
		}
	}

	cancel()
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("Subscribe returned %v after ctx cancellation, want nil", err)
		}
	case <-time.After(time.Second):
		t.Fatal("Subscribe did not return after ctx cancellation")
	}
}

func TestInMemoryBrokerPublishWithNoSubscribersIsANoop(t *testing.T) {
	broker := events.NewInMemoryBroker()
	err := broker.Publish(context.Background(), "nobody-listening", events.NewEnvelope("X", nil, "Agg", "1"))
	if err != nil {
		t.Fatalf("Publish with no subscribers: %v", err)
	}
}

func TestInMemoryBrokerPublishStopsAtFirstHandlerError(t *testing.T) {
	broker := events.NewInMemoryBroker()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	boom := errors.New("boom")
	go func() {
		_ = broker.Subscribe(ctx, "topic", func(context.Context, events.Envelope) error { return boom })
	}()

	deadline := time.Now().Add(time.Second)
	var lastErr error
	for time.Now().Before(deadline) {
		lastErr = broker.Publish(ctx, "topic", events.NewEnvelope("X", nil, "Agg", "1"))
		if lastErr != nil {
			break
		}
		time.Sleep(time.Millisecond)
	}

	if !errors.Is(lastErr, boom) {
		t.Fatalf("got %v, want boom", lastErr)
	}
}
