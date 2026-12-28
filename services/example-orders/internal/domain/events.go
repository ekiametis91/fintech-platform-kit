package domain

import (
	"time"

	"github.com/google/uuid"
)

// DomainEvent is something that happened to an Order, worth telling the
// rest of the system about. The domain only ever produces these — it
// has no idea an outbox or JSON exists. Translating a DomainEvent into
// an events.Envelope (pkg/events' wire-level type) is the application
// layer's job; see CreateOrderUseCase's toEnvelopes.
type DomainEvent interface {
	EventType() string
}

// OrderCreated is recorded once, inside NewOrder, the moment a new
// order is constructed.
type OrderCreated struct {
	OrderID    uuid.UUID `json:"order_id"`
	CustomerID string    `json:"customer_id"`
	// WalletID, non-empty, is wallet-ledger's cross-service signal
	// (ADR 0011) that this order is awaiting an asynchronous wallet
	// debit rather than already settled through PaymentGateway —
	// wallet-ledger's own settlement consumer is this field's only
	// reader.
	WalletID   string `json:"wallet_id,omitempty"`
	TotalCents int64  `json:"total_cents"`
	Currency   string `json:"currency"`
	// OccurredAt is when the domain considers this to have happened —
	// not necessarily the same instant the outbox envelope wrapping it
	// gets written, a transaction or two later.
	OccurredAt time.Time `json:"occurred_at"`
}

func (OrderCreated) EventType() string { return "OrderCreated" }

// OrderConfirmed is recorded by Confirm.
type OrderConfirmed struct {
	OrderID    uuid.UUID `json:"order_id"`
	OccurredAt time.Time `json:"occurred_at"`
}

func (OrderConfirmed) EventType() string { return "OrderConfirmed" }

// OrderFailed is recorded by Fail.
type OrderFailed struct {
	OrderID    uuid.UUID `json:"order_id"`
	OccurredAt time.Time `json:"occurred_at"`
}

func (OrderFailed) EventType() string { return "OrderFailed" }
