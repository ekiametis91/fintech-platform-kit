package domain

import (
	"errors"
	"testing"

	"github.com/ekiametis91/fintech-platform-kit/pkg/money"
)

func TestNewOrderComputesTotalFromItems(t *testing.T) {
	items := []LineItem{
		{SKU: "sku-1", Quantity: 2, UnitPrice: money.FromCents(1000, "BRL")},
		{SKU: "sku-2", Quantity: 1, UnitPrice: money.FromCents(500, "BRL")},
	}

	order, err := NewOrder("customer-1", "", items)
	if err != nil {
		t.Fatalf("NewOrder() error = %v", err)
	}
	if got := order.Total.Cents(); got != 2500 {
		t.Fatalf("Total.Cents() = %d, want 2500", got)
	}
	if order.Status != StatusPending {
		t.Fatalf("Status = %q, want pending", order.Status)
	}
}

func TestNewOrderRejectsEmptyItems(t *testing.T) {
	_, err := NewOrder("customer-1", "", nil)
	if !errors.Is(err, ErrEmptyOrder) {
		t.Fatalf("NewOrder() error = %v, want ErrEmptyOrder", err)
	}
}

func TestNewOrderRejectsMixedCurrencies(t *testing.T) {
	items := []LineItem{
		{SKU: "sku-1", Quantity: 1, UnitPrice: money.FromCents(1000, "BRL")},
		{SKU: "sku-2", Quantity: 1, UnitPrice: money.FromCents(500, "USD")},
	}

	_, err := NewOrder("customer-1", "", items)
	if !errors.Is(err, money.ErrCurrencyMismatch) {
		t.Fatalf("NewOrder() error = %v, want ErrCurrencyMismatch", err)
	}
}

func TestConfirmThenFailIsRejected(t *testing.T) {
	order, err := NewOrder("customer-1", "", []LineItem{{SKU: "sku-1", Quantity: 1, UnitPrice: money.FromCents(100, "BRL")}})
	if err != nil {
		t.Fatalf("NewOrder() error = %v", err)
	}

	if err := order.Confirm(); err != nil {
		t.Fatalf("Confirm() error = %v", err)
	}
	if order.Status != StatusConfirmed {
		t.Fatalf("Status = %q, want confirmed", order.Status)
	}

	err = order.Fail()
	if err == nil {
		t.Fatal("Fail() after Confirm() error = nil, want an error (one-shot transition)")
	}

	var transitionErr *InvalidTransitionError
	if !errors.As(err, &transitionErr) {
		t.Fatalf("Fail() error = %v, want an *InvalidTransitionError", err)
	}
	if transitionErr.From != StatusConfirmed || transitionErr.To != StatusFailed {
		t.Fatalf("got From=%q To=%q, want From=%q To=%q", transitionErr.From, transitionErr.To, StatusConfirmed, StatusFailed)
	}
}

func TestFailFromPending(t *testing.T) {
	order, err := NewOrder("customer-1", "", []LineItem{{SKU: "sku-1", Quantity: 1, UnitPrice: money.FromCents(100, "BRL")}})
	if err != nil {
		t.Fatalf("NewOrder() error = %v", err)
	}

	if err := order.Fail(); err != nil {
		t.Fatalf("Fail() error = %v", err)
	}
	if order.Status != StatusFailed {
		t.Fatalf("Status = %q, want failed", order.Status)
	}

	if err := order.Confirm(); err == nil {
		t.Fatal("Confirm() after Fail() error = nil, want an error (one-shot transition)")
	}
}
