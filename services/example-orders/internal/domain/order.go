// Package domain holds the example-orders service's aggregate: a
// deliberately generic "order" (no real business vocabulary from any
// product this kit's authors run), used only to show the other pkg/*
// packages wired into one hexagonal service end to end.
package domain

import (
	"errors"
	"time"

	"github.com/ekiametis91/fintech-platform-kit/pkg/money"
	"github.com/google/uuid"
	"github.com/shopspring/decimal"
)

// ErrEmptyOrder is returned by NewOrder when items is empty — an order
// with nothing in it is not a state the domain accepts, so this is
// checked at construction, not left for a later validation pass.
var ErrEmptyOrder = errors.New("domain: order must have at least one line item")

// Status is an Order's lifecycle state. The zero value is intentionally
// not a valid status (there is no "StatusUnknown" consumers can
// accidentally leave unset and have it compile).
type Status string

const (
	StatusPending   Status = "pending"
	StatusConfirmed Status = "confirmed"
	StatusFailed    Status = "failed"
)

// LineItem is one line of an order. UnitPrice uses money.Money, never a
// float, for the same reason pkg/money exists at all.
type LineItem struct {
	SKU       string
	Quantity  int
	UnitPrice money.Money
}

// Subtotal is UnitPrice times Quantity.
func (l LineItem) Subtotal() money.Money {
	return l.UnitPrice.MulFraction(decimal.NewFromInt(int64(l.Quantity)))
}

// Order is this service's one aggregate: a customer, its line items, a
// total derived from them (never passed in independently, so it can
// never drift from the items it is supposed to summarize), and a
// lifecycle status.
//
// Order also records its own domain events (events field, unexported):
// every state change that the rest of the system should hear about —
// NewOrder, Confirm, Fail — appends one via recordEvent. A caller reads
// them back with Events() and clears them with ClearEvents() once
// they've been handed to the outbox; the aggregate itself never
// publishes anything; it only remembers what happened.
type Order struct {
	ID         uuid.UUID
	CustomerID string
	// WalletID, when non-empty, means this order is paid from a
	// wallet-ledger balance rather than through PaymentGateway — see
	// CreateOrderUseCase.Execute and ADR 0011. Empty is the original,
	// unchanged golden path.
	WalletID  string
	Items     []LineItem
	Total     money.Money
	Status    Status
	CreatedAt time.Time

	events []DomainEvent
}

// Events returns every domain event recorded since the last
// ClearEvents call (or since construction, if never called).
func (o *Order) Events() []DomainEvent {
	return o.events
}

// ClearEvents discards every recorded event — call this once they've
// been durably handed off (e.g. written to the outbox in the same
// transaction as the order itself), so persisting and reloading this
// same Order later never replays them.
func (o *Order) ClearEvents() {
	o.events = nil
}

func (o *Order) recordEvent(e DomainEvent) {
	o.events = append(o.events, e)
}

// NewOrder builds a Pending order from customerID and items, computing
// Total by summing every line's Subtotal. Returns ErrEmptyOrder if items
// is empty, and propagates money.ErrCurrencyMismatch if the items don't
// all share one currency — an order has exactly one total, in exactly
// one currency.
func NewOrder(customerID, walletID string, items []LineItem) (*Order, error) {
	if len(items) == 0 {
		return nil, ErrEmptyOrder
	}

	total := items[0].Subtotal()
	for _, item := range items[1:] {
		sum, err := total.Add(item.Subtotal())
		if err != nil {
			return nil, err
		}
		total = sum
	}

	order := &Order{
		ID:         uuid.New(),
		CustomerID: customerID,
		WalletID:   walletID,
		Items:      items,
		Total:      total,
		Status:     StatusPending,
		CreatedAt:  time.Now().UTC(),
	}
	order.recordEvent(OrderCreated{
		OrderID:    order.ID,
		CustomerID: order.CustomerID,
		WalletID:   order.WalletID,
		TotalCents: order.Total.Cents(),
		Currency:   string(order.Total.Currency()),
		OccurredAt: order.CreatedAt,
	})
	return order, nil
}

// Confirm transitions a Pending order to Confirmed. It is an error to
// confirm an order that is not Pending — confirmation happens exactly
// once, driven by one successful payment, never idempotently re-applied
// as a no-op (a caller that re-confirms a Confirmed order has a bug
// worth surfacing, not silently swallowing).
func (o *Order) Confirm() error {
	if o.Status != StatusPending {
		return statusTransitionError(o.Status, StatusConfirmed)
	}
	o.Status = StatusConfirmed
	o.recordEvent(OrderConfirmed{OrderID: o.ID, OccurredAt: time.Now().UTC()})
	return nil
}

// Fail transitions a Pending order to Failed, same one-shot rule as
// Confirm.
func (o *Order) Fail() error {
	if o.Status != StatusPending {
		return statusTransitionError(o.Status, StatusFailed)
	}
	o.Status = StatusFailed
	o.recordEvent(OrderFailed{OrderID: o.ID, OccurredAt: time.Now().UTC()})
	return nil
}

// InvalidTransitionError is returned by Confirm/Fail when the order is
// not in the one status that transition is valid from. It is a
// structured type, not a plain errors.New string, so a caller — the
// HTTP handler, in this service — can errors.As it and read From/To to
// decide how to respond, instead of pattern-matching an error string.
type InvalidTransitionError struct {
	From Status
	To   Status
}

func (e *InvalidTransitionError) Error() string {
	return "domain: cannot transition order from " + string(e.From) + " to " + string(e.To)
}

func statusTransitionError(from, to Status) error {
	return &InvalidTransitionError{From: from, To: to}
}
