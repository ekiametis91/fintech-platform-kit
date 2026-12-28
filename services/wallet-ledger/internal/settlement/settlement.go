// Package settlement is wallet-ledger's half of the cross-service
// checkout choreography ADR 0011 describes: example-orders hands a
// wallet-paid order's payment to this service by publishing
// OrderCreated with a non-empty wallet_id, instead of charging a
// PaymentGateway itself. This package consumes that event, attempts
// the matching withdrawal, and reports the outcome back — as
// OrderPaymentSettled, on wallet-ledger's own outbox — for
// example-orders' own internal/settlement to consume in turn and
// confirm or fail the order. Neither service ever calls the other
// synchronously for this; Kafka is the only connection between them.
package settlement

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"

	"github.com/ekiametis91/fintech-platform-kit/pkg/events"
	"github.com/ekiametis91/fintech-platform-kit/pkg/money"
	"github.com/ekiametis91/fintech-platform-kit/services/wallet-ledger/internal/application/ports"
	"github.com/ekiametis91/fintech-platform-kit/services/wallet-ledger/internal/application/usecases"
	"github.com/ekiametis91/fintech-platform-kit/services/wallet-ledger/internal/domain"
	"github.com/google/uuid"
)

// ConsumerName is this consumer's events.InboxStore dedupe key — see
// internal/projector.ConsumerName for why it has to be one fixed
// string, used consistently across restarts/redeploys.
const ConsumerName = "wallet-ledger-order-settlement"

// orderCreated is this service's own view of example-orders'
// domain.OrderCreated wire shape (proto/orders and this service share
// no Go types — two services, two modules, by design; see ADR 0001).
// Only the fields this consumer actually needs are declared; every
// other field in the real payload is silently ignored by
// encoding/json, which is exactly the loose coupling an event
// contract is supposed to allow.
type orderCreated struct {
	OrderID    string `json:"order_id"`
	WalletID   string `json:"wallet_id"`
	TotalCents int64  `json:"total_cents"`
	Currency   string `json:"currency"`
}

// orderPaymentSettled is the event this consumer produces.
// example-orders' own internal/settlement package defines the
// matching decode-side struct independently — same reasoning as
// orderCreated above, the other direction.
type orderPaymentSettled struct {
	OrderID string `json:"order_id"`
	// Outcome is "paid" or "failed" — a plain string, not a shared
	// enum type, for the same cross-module reason as above.
	Outcome string `json:"outcome"`
	// Reason is empty when Outcome is "paid"; one of
	// insufficient_funds, wallet_not_found, invalid_amount,
	// fraud_check_denied, or invalid_wallet_id otherwise — enough for
	// example-orders to log something more useful than "failed" on
	// its own side, without wallet-ledger handing over internal error
	// types across the service boundary.
	Reason string `json:"reason,omitempty"`
}

// Consumer subscribes to example-orders' outbox topic and settles any
// wallet-paid order it announces.
type Consumer struct {
	subscriber events.Subscriber
	inbox      events.InboxStore
	withdraw   *usecases.WithdrawUseCase
	outbox     events.OutboxWriter
	logger     *slog.Logger
}

// New builds a Consumer.
func New(subscriber events.Subscriber, inbox events.InboxStore, withdraw *usecases.WithdrawUseCase, outbox events.OutboxWriter, logger *slog.Logger) *Consumer {
	return &Consumer{subscriber: subscriber, inbox: inbox, withdraw: withdraw, outbox: outbox, logger: logger}
}

// Run subscribes to topic (example-orders' outbox topic) and blocks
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

	if event.Type != "OrderCreated" {
		return c.markProcessed(ctx, event.ID)
	}

	var e orderCreated
	if err := json.Unmarshal(event.Payload, &e); err != nil {
		return fmt.Errorf("settlement: decode OrderCreated %s: %w", event.ID, err)
	}

	if e.WalletID == "" {
		// Not a wallet-paid order — example-orders already settled it
		// itself, synchronously, through PaymentGateway. Nothing for
		// this consumer to do.
		return c.markProcessed(ctx, event.ID)
	}

	outcome, reason, err := c.settle(ctx, e)
	if err != nil {
		// An unexpected failure (DB down, broker publish failing) —
		// leave the event unprocessed so Kafka redelivers it. A retry
		// re-running Withdraw.Execute with the same idempotency key is
		// safe: WithdrawUseCase.Execute itself turns a reused key into
		// "return current wallet state, no error."
		return err
	}

	payload, err := json.Marshal(orderPaymentSettled{OrderID: e.OrderID, Outcome: outcome, Reason: reason})
	if err != nil {
		return fmt.Errorf("settlement: encode OrderPaymentSettled: %w", err)
	}
	envelope := events.NewEnvelope("OrderPaymentSettled", payload, "Order", e.OrderID)
	// tx is nil on purpose: Deposit/Withdraw already committed in its
	// own transaction before this runs, so there is nothing left open
	// to join — see postgres.Outbox.Write's own doc comment.
	if err := c.outbox.Write(ctx, nil, envelope); err != nil {
		return fmt.Errorf("settlement: write OrderPaymentSettled outbox event: %w", err)
	}

	return c.markProcessed(ctx, event.ID)
}

// settle attempts the withdrawal and classifies the result into the
// outcome/reason pair OrderPaymentSettled carries. A business-level
// rejection (insufficient funds, fraud check denied, ...) is a
// successful run of this method — err is nil, outcome is "failed".
// err is non-nil only for a genuinely unexpected failure the caller
// should retry for.
func (c *Consumer) settle(ctx context.Context, e orderCreated) (outcome, reason string, err error) {
	walletID, parseErr := uuid.Parse(e.WalletID)
	if parseErr != nil {
		c.logger.WarnContext(ctx, "order carries an unparseable wallet id; failing settlement", "order_id", e.OrderID, "wallet_id", e.WalletID)
		return "failed", "invalid_wallet_id", nil
	}

	idempotencyKey := "order-settlement:" + e.OrderID
	_, withdrawErr := c.withdraw.Execute(ctx, idempotencyKey, walletID, money.FromCents(e.TotalCents, money.Currency(e.Currency)))
	if withdrawErr == nil {
		return "paid", "", nil
	}

	var insufficient *domain.InsufficientFundsError
	var invalidAmount *domain.InvalidAmountError
	var fraudDenied *usecases.FraudCheckDeniedError
	switch {
	case errors.As(withdrawErr, &insufficient):
		return "failed", "insufficient_funds", nil
	case errors.As(withdrawErr, &invalidAmount):
		return "failed", "invalid_amount", nil
	case errors.As(withdrawErr, &fraudDenied):
		return "failed", "fraud_check_denied", nil
	case errors.Is(withdrawErr, ports.ErrWalletNotFound):
		return "failed", "wallet_not_found", nil
	default:
		c.logger.ErrorContext(ctx, "unexpected error settling order", "order_id", e.OrderID, "error", withdrawErr)
		return "", "", fmt.Errorf("settlement: withdraw: %w", withdrawErr)
	}
}

func (c *Consumer) markProcessed(ctx context.Context, eventID uuid.UUID) error {
	if err := c.inbox.MarkProcessed(ctx, nil, ConsumerName, eventID); err != nil {
		return fmt.Errorf("settlement: mark processed: %w", err)
	}
	return nil
}
