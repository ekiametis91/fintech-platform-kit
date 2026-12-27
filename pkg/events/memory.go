package events

import (
	"context"
	"sync"

	"github.com/google/uuid"
)

// InMemoryOutbox is a reference OutboxWriter+OutboxRelay for tests and
// for the example service's in-memory adapter — never for production,
// since it has no durability and ignores tx (an in-memory store has
// nothing to join the caller's transaction with).
type InMemoryOutbox struct {
	mu        sync.Mutex
	events    map[uuid.UUID]Envelope
	published map[uuid.UUID]bool
}

// NewInMemoryOutbox builds an empty InMemoryOutbox.
func NewInMemoryOutbox() *InMemoryOutbox {
	return &InMemoryOutbox{
		events:    make(map[uuid.UUID]Envelope),
		published: make(map[uuid.UUID]bool),
	}
}

func (o *InMemoryOutbox) Write(ctx context.Context, tx any, event Envelope) error {
	o.mu.Lock()
	defer o.mu.Unlock()
	o.events[event.ID] = event
	return nil
}

func (o *InMemoryOutbox) FetchUnpublished(ctx context.Context, limit int) ([]Envelope, error) {
	o.mu.Lock()
	defer o.mu.Unlock()

	var out []Envelope
	for id, event := range o.events {
		if o.published[id] {
			continue
		}
		out = append(out, event)
		if limit > 0 && len(out) >= limit {
			break
		}
	}
	return out, nil
}

func (o *InMemoryOutbox) MarkPublished(ctx context.Context, ids []uuid.UUID) error {
	o.mu.Lock()
	defer o.mu.Unlock()
	for _, id := range ids {
		o.published[id] = true
	}
	return nil
}

// InMemoryInbox is a reference InboxStore, same production caveat as
// InMemoryOutbox above.
type InMemoryInbox struct {
	mu        sync.Mutex
	processed map[string]bool
}

// NewInMemoryInbox builds an empty InMemoryInbox.
func NewInMemoryInbox() *InMemoryInbox {
	return &InMemoryInbox{processed: make(map[string]bool)}
}

func (i *InMemoryInbox) AlreadyProcessed(ctx context.Context, tx any, consumerName string, eventID uuid.UUID) (bool, error) {
	i.mu.Lock()
	defer i.mu.Unlock()
	return i.processed[dedupeKey(consumerName, eventID)], nil
}

func (i *InMemoryInbox) MarkProcessed(ctx context.Context, tx any, consumerName string, eventID uuid.UUID) error {
	i.mu.Lock()
	defer i.mu.Unlock()
	i.processed[dedupeKey(consumerName, eventID)] = true
	return nil
}

func dedupeKey(consumerName string, eventID uuid.UUID) string {
	return consumerName + ":" + eventID.String()
}
