package domain

import (
	"testing"

	"github.com/ekiametis91/fintech-platform-kit/pkg/money"
)

func TestOrderEvents(t *testing.T) {
	newOrder := func(t *testing.T) *Order {
		t.Helper()
		order, err := NewOrder("customer-1", "", []LineItem{
			{SKU: "sku-1", Quantity: 1, UnitPrice: money.FromCents(100, "BRL")},
		})
		if err != nil {
			t.Fatalf("NewOrder() error = %v", err)
		}
		return order
	}

	tests := []struct {
		name      string
		do        func(t *testing.T, order *Order)
		wantTypes []string
	}{
		{
			name:      "NewOrder alone records OrderCreated",
			do:        func(t *testing.T, order *Order) {},
			wantTypes: []string{"OrderCreated"},
		},
		{
			name: "Confirm adds OrderConfirmed, on top of OrderCreated",
			do: func(t *testing.T, order *Order) {
				if err := order.Confirm(); err != nil {
					t.Fatalf("Confirm() error = %v", err)
				}
			},
			wantTypes: []string{"OrderCreated", "OrderConfirmed"},
		},
		{
			name: "Fail adds OrderFailed, on top of OrderCreated",
			do: func(t *testing.T, order *Order) {
				if err := order.Fail(); err != nil {
					t.Fatalf("Fail() error = %v", err)
				}
			},
			wantTypes: []string{"OrderCreated", "OrderFailed"},
		},
		{
			name: "a rejected transition records no additional event",
			do: func(t *testing.T, order *Order) {
				if err := order.Confirm(); err != nil {
					t.Fatalf("Confirm() error = %v", err)
				}
				if err := order.Fail(); err == nil {
					t.Fatal("Fail() after Confirm() error = nil, want an error")
				}
			},
			wantTypes: []string{"OrderCreated", "OrderConfirmed"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			order := newOrder(t)
			tt.do(t, order)

			gotTypes := make([]string, 0, len(order.Events()))
			for _, e := range order.Events() {
				gotTypes = append(gotTypes, e.EventType())
			}

			if len(gotTypes) != len(tt.wantTypes) {
				t.Fatalf("Events() = %v, want %v", gotTypes, tt.wantTypes)
			}
			for i, want := range tt.wantTypes {
				if gotTypes[i] != want {
					t.Fatalf("Events()[%d].EventType() = %q, want %q", i, gotTypes[i], want)
				}
			}
		})
	}
}

func TestClearEventsEmptiesTheList(t *testing.T) {
	order, err := NewOrder("customer-1", "", []LineItem{
		{SKU: "sku-1", Quantity: 1, UnitPrice: money.FromCents(100, "BRL")},
	})
	if err != nil {
		t.Fatalf("NewOrder() error = %v", err)
	}

	if len(order.Events()) == 0 {
		t.Fatal("Events() is empty right after NewOrder, want at least OrderCreated")
	}

	order.ClearEvents()

	if len(order.Events()) != 0 {
		t.Fatalf("Events() after ClearEvents() = %v, want empty", order.Events())
	}

	// Clearing must not stop future events from being recorded.
	if err := order.Confirm(); err != nil {
		t.Fatalf("Confirm() error = %v", err)
	}
	if len(order.Events()) != 1 || order.Events()[0].EventType() != "OrderConfirmed" {
		t.Fatalf("Events() after Confirm() post-clear = %v, want exactly [OrderConfirmed]", order.Events())
	}
}
