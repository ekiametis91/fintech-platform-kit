package events

import (
	"context"
	"sort"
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
	sequence  map[uuid.UUID]int64
	nextSeq   int64
	published map[uuid.UUID]bool
}

// NewInMemoryOutbox builds an empty InMemoryOutbox.
func NewInMemoryOutbox() *InMemoryOutbox {
	return &InMemoryOutbox{
		events:    make(map[uuid.UUID]Envelope),
		sequence:  make(map[uuid.UUID]int64),
		published: make(map[uuid.UUID]bool),
	}
}

func (o *InMemoryOutbox) Write(ctx context.Context, tx any, event Envelope) error {
	o.mu.Lock()
	defer o.mu.Unlock()
	o.events[event.ID] = event
	if _, seen := o.sequence[event.ID]; !seen {
		o.sequence[event.ID] = o.nextSeq
		o.nextSeq++
	}
	return nil
}

// FetchUnpublished returns the oldest unpublished events first, by
// write order — tracked with an explicit sequence number rather than
// Envelope.OccurredAt, which two events written in the same tick can
// share — matching every real OutboxRelay adapter's own contract (e.g.
// the Postgres adapters' `ORDER BY occurred_at`), which this package's
// own Relay implementations rely on when resuming after a failed
// batch.
func (o *InMemoryOutbox) FetchUnpublished(ctx context.Context, limit int) ([]Envelope, error) {
	o.mu.Lock()
	defer o.mu.Unlock()

	var out []Envelope
	for id, event := range o.events {
		if o.published[id] {
			continue
		}
		out = append(out, event)
	}
	sort.Slice(out, func(i, j int) bool {
		return o.sequence[out[i].ID] < o.sequence[out[j].ID]
	})
	if limit > 0 && len(out) > limit {
		out = out[:limit]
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

// InMemoryBroker is a reference Publisher+Subscriber for tests — an
// in-process, synchronous fan-out with no network, no partitions, no
// at-least-once redelivery. It exists so a relay or a projector can be
// unit-tested against the Publisher/Subscriber interfaces without a real
// broker, the same role InMemoryOutbox and InMemoryInbox play for their
// own interfaces above. Never use this in production: it forgets
// everything on process restart, and Subscribe only sees events
// published after it was called.
type InMemoryBroker struct {
	mu     sync.Mutex
	nextID int
	subs   map[string]map[int]Handler
}

// NewInMemoryBroker builds an empty InMemoryBroker.
func NewInMemoryBroker() *InMemoryBroker {
	return &InMemoryBroker{subs: make(map[string]map[int]Handler)}
}

// Publish calls every handler currently subscribed to topic,
// synchronously, on the caller's goroutine. A handler error is
// returned immediately — it does not stop later handlers in the loop
// from running first, but it does stop Publish from calling any
// handler after the failing one.
func (b *InMemoryBroker) Publish(ctx context.Context, topic string, event Envelope) error {
	b.mu.Lock()
	handlers := make([]Handler, 0, len(b.subs[topic]))
	for _, h := range b.subs[topic] {
		handlers = append(handlers, h)
	}
	b.mu.Unlock()

	for _, h := range handlers {
		if err := h(ctx, event); err != nil {
			return err
		}
	}
	return nil
}

// Subscribe registers handler for topic and blocks until ctx is
// cancelled, then deregisters itself and returns nil. There is no
// background goroutine: delivery happens inline inside Publish, on
// Publish's own caller's goroutine.
func (b *InMemoryBroker) Subscribe(ctx context.Context, topic string, handler Handler) error {
	b.mu.Lock()
	if b.subs[topic] == nil {
		b.subs[topic] = make(map[int]Handler)
	}
	id := b.nextID
	b.nextID++
	b.subs[topic][id] = handler
	b.mu.Unlock()

	<-ctx.Done()

	b.mu.Lock()
	delete(b.subs[topic], id)
	b.mu.Unlock()
	return nil
}
