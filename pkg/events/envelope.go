// Package events defines the shape of the transactional outbox/inbox
// pattern as storage-agnostic ports: a service's domain code depends on
// these interfaces, and a Postgres (or any other) adapter implements
// them. The point of the pattern is that writing the event row and
// writing the business row happen in the same database transaction, so
// "the order was created" and "an OrderCreated event will be published"
// can never disagree — this package cannot enforce the single-transaction
// part itself (that's the adapter's job, since it owns the DB handle),
// but every method here takes the transaction/execution context as its
// first real argument so an adapter has no excuse to open a second one.
package events

import (
	"context"
	"time"

	"github.com/google/uuid"
)

// Envelope is one event, in or out. Payload is left as raw bytes
// (typically JSON) rather than `any`, so a Postgres adapter can store and
// query it without round-tripping through an encoding step this package
// would have to own, and so a consumer decides its own decoding.
type Envelope struct {
	ID            uuid.UUID
	Type          string
	Payload       []byte
	OccurredAt    time.Time
	AggregateID   string
	AggregateType string
}

// NewEnvelope builds an Envelope with a fresh ID and OccurredAt set to
// now — the two fields a caller should never have to compute by hand.
func NewEnvelope(eventType string, payload []byte, aggregateType, aggregateID string) Envelope {
	return Envelope{
		ID:            uuid.New(),
		Type:          eventType,
		Payload:       payload,
		OccurredAt:    time.Now().UTC(),
		AggregateID:   aggregateID,
		AggregateType: aggregateType,
	}
}

// OutboxWriter appends an event to the outbox as part of the caller's own
// transaction. tx is an adapter-defined handle (e.g. a *sql.Tx) passed as
// `any` here on purpose: this package has no opinion on which SQL driver
// a service uses, only on the shape of the write.
type OutboxWriter interface {
	Write(ctx context.Context, tx any, event Envelope) error
}

// OutboxRelay reads events that have not yet been published and marks
// them published — the background process that turns outbox rows into
// real messages on a broker. Fetch and MarkPublished are separate calls
// (not "fetch-and-delete") so a relay can retry a batch whose publish
// step failed without having lost the rows.
type OutboxRelay interface {
	FetchUnpublished(ctx context.Context, limit int) ([]Envelope, error)
	MarkPublished(ctx context.Context, ids []uuid.UUID) error
}

// InboxStore records that this consumer has already processed a given
// event ID, so a redelivered message (at-least-once delivery, by
// definition, can redeliver) is recognized and skipped instead of
// reapplied. Dedupe key is (consumerName, event.ID) — one event can be
// consumed exactly once per named consumer, not globally once.
type InboxStore interface {
	// AlreadyProcessed reports whether consumerName has processed
	// eventID before.
	AlreadyProcessed(ctx context.Context, tx any, consumerName string, eventID uuid.UUID) (bool, error)
	// MarkProcessed records that consumerName has now processed eventID,
	// in the same transaction as the side effect it guards.
	MarkProcessed(ctx context.Context, tx any, consumerName string, eventID uuid.UUID) error
}
