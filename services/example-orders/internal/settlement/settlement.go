// Package settlement is example-orders' half of the cross-service
// checkout choreography ADR 0011 describes — the mirror of
// wallet-ledger's own internal/settlement package. That package
// consumes this service's OrderCreated and reports back
// OrderPaymentSettled on its own outbox; this package consumes that
// event and confirms or fails the order it names, through
// usecases.SettleOrderUseCase — the exact same persist-and-outbox path
// CreateOrderUseCase itself uses.
package settlement

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"

	"github.com/ekiametis91/fintech-platform-kit/pkg/events"
	"github.com/ekiametis91/fintech-platform-kit/services/example-orders/internal/application/usecases"
	"github.com/ekiametis91/fintech-platform-kit/services/example-orders/internal/domain"
	"github.com/google/uuid"
)

// ConsumerName is this consumer's events.InboxStore dedupe key.
const ConsumerName = "example-orders-payment-settlement"

// orderPaymentSettled is this service's own view of wallet-ledger's
// wire shape for the event it publishes — see that service's
// internal/settlement.orderPaymentSettled for the producing side.
// Two services, two modules, no shared Go type (ADR 0001) — the
// event's JSON shape is the only contract between them.
type orderPaymentSettled struct {
	OrderID string `json:"order_id"`
	Outcome string `json:"outcome"`
	Reason  string `json:"reason,omitempty"`
}

// Consumer subscribes to wallet-ledger's outbox topic and settles any
// order it reports on.
type Consumer struct {
	subscriber events.Subscriber
	inbox      events.InboxStore
	settle     *usecases.SettleOrderUseCase
	logger     *slog.Logger
}

// New builds a Consumer.
func New(subscriber events.Subscriber, inbox events.InboxStore, settle *usecases.SettleOrderUseCase, logger *slog.Logger) *Consumer {
	return &Consumer{subscriber: subscriber, inbox: inbox, settle: settle, logger: logger}
}

// Run subscribes to topic (wallet-ledger's outbox topic) and blocks
// until ctx is cancelled.
func (c *Consumer) Run(ctx context.Context, topic string) error {
	return c.subscriber.Subscribe(ctx, topic, c.handle)
}

func (c *Consumer) handle(ctx context.Context, event events.Envelope) error {
	already, err := c.inbox.AlreadyProcessed(ctx, nil, ConsumerName, event.ID)
	if err != nil {
		return fmt.Errorf("settlement: check inbox: %w", err)
	}
	if already {
		c.logger.DebugContext(ctx, "event already processed; skipping", "event_id", event.ID)
		return nil
	}

	if event.Type != "OrderPaymentSettled" {
		return c.markProcessed(ctx, event.ID)
	}

	var e orderPaymentSettled
	if err := json.Unmarshal(event.Payload, &e); err != nil {
		return fmt.Errorf("settlement: decode OrderPaymentSettled %s: %w", event.ID, err)
	}

	orderID, err := uuid.Parse(e.OrderID)
	if err != nil {
		c.logger.ErrorContext(ctx, "OrderPaymentSettled carries an unparseable order id; dropping", "order_id", e.OrderID)
		return c.markProcessed(ctx, event.ID)
	}

	if err := c.settle.Execute(ctx, orderID, e.Outcome == "paid"); err != nil {
		// A transition error (the order was already confirmed/failed —
		// a redelivered message, or this consumer's own crash-and-retry
		// after having already settled it) is not retried: there is
		// nothing a retry would fix. Any other error (the order isn't
		// in this database at all, a connection failure) is — the
		// event is left unprocessed for Kafka to redeliver.
		if isTransitionError(err) {
			c.logger.InfoContext(ctx, "order already settled; treating redelivery as a no-op", "order_id", orderID, "error", err)
			return c.markProcessed(ctx, event.ID)
		}
		return fmt.Errorf("settlement: settle order %s: %w", orderID, err)
	}

	return c.markProcessed(ctx, event.ID)
}

func (c *Consumer) markProcessed(ctx context.Context, eventID uuid.UUID) error {
	if err := c.inbox.MarkProcessed(ctx, nil, ConsumerName, eventID); err != nil {
		return fmt.Errorf("settlement: mark processed: %w", err)
	}
	return nil
}

func isTransitionError(err error) bool {
	var transitionErr *domain.InvalidTransitionError
	return errors.As(err, &transitionErr)
}
