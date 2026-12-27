// Package domain holds the example-orders service's aggregate: a
// deliberately generic "order" (no real business vocabulary from any
// product this kit's authors run), used only to show the other pkg/*
// packages wired into one hexagonal service end to end.
package domain

import (
	"errors"
	"time"

	"github.com/ekiametis91/go-fintech-saas-kit/pkg/money"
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
type Order struct {
	ID         uuid.UUID
	CustomerID string
	Items      []LineItem
	Total      money.Money
	Status     Status
	CreatedAt  time.Time
}

// NewOrder builds a Pending order from customerID and items, computing
// Total by summing every line's Subtotal. Returns ErrEmptyOrder if items
// is empty, and propagates money.ErrCurrencyMismatch if the items don't
// all share one currency — an order has exactly one total, in exactly
// one currency.
func NewOrder(customerID string, items []LineItem) (*Order, error) {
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

	return &Order{
		ID:         uuid.New(),
		CustomerID: customerID,
		Items:      items,
		Total:      total,
		Status:     StatusPending,
		CreatedAt:  time.Now().UTC(),
	}, nil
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
	return nil
}

// Fail transitions a Pending order to Failed, same one-shot rule as
// Confirm.
func (o *Order) Fail() error {
	if o.Status != StatusPending {
		return statusTransitionError(o.Status, StatusFailed)
	}
	o.Status = StatusFailed
	return nil
}

func statusTransitionError(from, to Status) error {
	return errors.New("domain: cannot transition order from " + string(from) + " to " + string(to))
}
