// Package projector is the bridge between wallet-ledger's write side
// and its CQRS read side (ADR 0008): it subscribes to the same domain
// events the outbox relay publishes, and turns each one it recognizes
// into a ports.TransactionView written through
// ports.TransactionSearchRepository. It never touches
// WalletRepository or LedgerRepository — the write side has no idea
// this package exists, which is the whole point of CQRS: the read
// model can be deleted, rebuilt from scratch by replaying the topic,
// or swapped for a different store, without the write path changing
// at all.
package projector

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"

	"github.com/ekiametis91/fintech-platform-kit/pkg/events"
	"github.com/ekiametis91/fintech-platform-kit/services/wallet-ledger/internal/application/ports"
	"github.com/ekiametis91/fintech-platform-kit/services/wallet-ledger/internal/domain"
)

// ConsumerName identifies this projector in events.InboxStore's
// dedupe key — one name, used consistently so a redeployed or
// restarted projector recognizes its own prior work instead of
// re-indexing everything from the beginning of the topic.
const ConsumerName = "wallet-ledger-projector"

// Projector wires an events.Subscriber to a
// ports.TransactionSearchRepository, with an events.InboxStore in
// between to make redelivery a no-op rather than a duplicate.
type Projector struct {
	subscriber events.Subscriber
	inbox      events.InboxStore
	search     ports.TransactionSearchRepository
	logger     *slog.Logger
}

// New builds a Projector.
func New(subscriber events.Subscriber, inbox events.InboxStore, search ports.TransactionSearchRepository, logger *slog.Logger) *Projector {
	return &Projector{subscriber: subscriber, inbox: inbox, search: search, logger: logger}
}

// Run subscribes to topic and blocks until ctx is cancelled — the
// same "cancelled context means a clean stop" contract
// events.Subscriber documents.
func (p *Projector) Run(ctx context.Context, topic string) error {
	return p.subscriber.Subscribe(ctx, topic, p.handle)
}

// handle is this projector's events.Handler. Its three possible
// outcomes: the event was already processed (skip, no error); the
// event type is one this projector doesn't project (WalletOpened —
// mark processed and move on, since there is nothing to index but
// redelivery still shouldn't be reconsidered forever); or it is
// FundsDeposited/FundsWithdrawn (index, then mark processed).
func (p *Projector) handle(ctx context.Context, event events.Envelope) error {
	already, err := p.inbox.AlreadyProcessed(ctx, nil, ConsumerName, event.ID)
	if err != nil {
		return fmt.Errorf("projector: check inbox: %w", err)
	}
	if already {
		p.logger.DebugContext(ctx, "event already processed; skipping", "event_id", event.ID, "event_type", event.Type)
		return nil
	}

	view, recognized, err := toView(event)
	if err != nil {
		return fmt.Errorf("projector: decode %s event %s: %w", event.Type, event.ID, err)
	}

	if recognized {
		if err := p.search.Index(ctx, view); err != nil {
			return fmt.Errorf("projector: index event %s: %w", event.ID, err)
		}
	} else {
		p.logger.DebugContext(ctx, "event type not projected; marking processed and moving on", "event_id", event.ID, "event_type", event.Type)
	}

	if err := p.inbox.MarkProcessed(ctx, nil, ConsumerName, event.ID); err != nil {
		return fmt.Errorf("projector: mark processed: %w", err)
	}
	return nil
}

// toView decodes event into a ports.TransactionView if its Type is
// one this projector understands. recognized is false, with a nil
// error, for any other event type — not every domain event belongs in
// the transaction search index (WalletOpened, for one, has no amount
// or direction to show).
func toView(event events.Envelope) (view ports.TransactionView, recognized bool, err error) {
	switch event.Type {
	case "FundsDeposited":
		var e domain.FundsDeposited
		if err := json.Unmarshal(event.Payload, &e); err != nil {
			return ports.TransactionView{}, false, err
		}
		return ports.TransactionView{
			EntryID:     event.ID,
			WalletID:    e.WalletID,
			OwnerID:     e.OwnerID,
			Direction:   string(domain.DirectionCredit),
			AmountCents: e.Amount,
			Currency:    e.Currency,
			ReferenceID: e.ReferenceID,
			Description: "deposit",
			OccurredAt:  e.OccurredAt,
		}, true, nil

	case "FundsWithdrawn":
		var e domain.FundsWithdrawn
		if err := json.Unmarshal(event.Payload, &e); err != nil {
			return ports.TransactionView{}, false, err
		}
		return ports.TransactionView{
			EntryID:     event.ID,
			WalletID:    e.WalletID,
			OwnerID:     e.OwnerID,
			Direction:   string(domain.DirectionDebit),
			AmountCents: e.Amount,
			Currency:    e.Currency,
			ReferenceID: e.ReferenceID,
			Description: "withdrawal",
			OccurredAt:  e.OccurredAt,
		}, true, nil

	default:
		return ports.TransactionView{}, false, nil
	}
}
