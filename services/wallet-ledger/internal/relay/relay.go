// Package relay is wallet-ledger's outbox relay: the background
// process that turns rows a use case wrote via events.OutboxWriter
// into real messages on a broker, by polling events.OutboxRelay and
// calling an events.Publisher. It depends on both as interfaces only —
// see cmd/relay/main.go for the one place either is wired to a
// concrete type (Postgres for the outbox, Kafka or LoggingPublisher
// for the publisher), and services/example-orders/internal/relay for
// why this package is duplicated per service rather than shared: the
// logic is identical, but nothing beyond pkg/events actually needs to
// be.
package relay

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"github.com/ekiametis91/fintech-platform-kit/pkg/events"
	"github.com/google/uuid"
)

// Relay polls an events.OutboxRelay on an interval and publishes every
// unpublished event to one fixed topic via an events.Publisher.
type Relay struct {
	outbox    events.OutboxRelay
	publisher events.Publisher
	topic     string
	batchSize int
	logger    *slog.Logger
}

// New builds a Relay. batchSize bounds how many events one tick
// fetches — small enough that one slow publish doesn't hold a huge
// batch's offsets open, large enough to amortize the outbox round
// trip.
func New(outbox events.OutboxRelay, publisher events.Publisher, topic string, batchSize int, logger *slog.Logger) *Relay {
	return &Relay{outbox: outbox, publisher: publisher, topic: topic, batchSize: batchSize, logger: logger}
}

// Run calls Tick on every interval tick until ctx is cancelled, then
// returns nil — a cancelled context is this relay stopping cleanly,
// not a failure. A Tick error is logged and the loop continues: the
// next tick retries the same unpublished events (FetchUnpublished
// always returns the oldest-first, so nothing is skipped), rather than
// one bad batch taking the whole relay down.
func (r *Relay) Run(ctx context.Context, interval time.Duration) error {
	ticker := time.NewTicker(interval)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return nil
		case <-ticker.C:
			if err := r.Tick(ctx); err != nil {
				r.logger.ErrorContext(ctx, "relay tick failed", "error", err)
			}
		}
	}
}

// Tick fetches up to one batch of unpublished events and publishes
// them in order. It stops at the first publish failure — rather than
// skipping ahead — and marks published only the events that actually
// succeeded, so a retried tick never has to guess which ones to redo.
func (r *Relay) Tick(ctx context.Context) error {
	pending, err := r.outbox.FetchUnpublished(ctx, r.batchSize)
	if err != nil {
		return fmt.Errorf("relay: fetch unpublished: %w", err)
	}
	if len(pending) == 0 {
		return nil
	}

	published := make([]uuid.UUID, 0, len(pending))
	for _, event := range pending {
		if err := r.publisher.Publish(ctx, r.topic, event); err != nil {
			markErr := r.outbox.MarkPublished(ctx, published)
			return fmt.Errorf("relay: publish event %s: %w (marked %d earlier events in this batch published: %v)", event.ID, err, len(published), markErr)
		}
		published = append(published, event.ID)
	}

	if err := r.outbox.MarkPublished(ctx, published); err != nil {
		return fmt.Errorf("relay: mark published: %w", err)
	}
	return nil
}
