package memory

import (
	"context"
	"errors"
	"testing"

	"github.com/ekiametis91/fintech-platform-kit/pkg/money"
)

func TestFakePaymentGatewayAlwaysSucceedsByDefault(t *testing.T) {
	gateway := NewFakePaymentGateway(0)
	if err := gateway.Charge(context.Background(), "order-1", money.FromCents(100, "BRL")); err != nil {
		t.Fatalf("Charge() error = %v", err)
	}
}

func TestFakePaymentGatewayFailsThenSucceeds(t *testing.T) {
	gateway := NewFakePaymentGateway(2)
	amount := money.FromCents(100, "BRL")

	if err := gateway.Charge(context.Background(), "order-1", amount); !errors.Is(err, ErrPaymentDeclined) {
		t.Fatalf("1st Charge() error = %v, want ErrPaymentDeclined", err)
	}
	if err := gateway.Charge(context.Background(), "order-1", amount); !errors.Is(err, ErrPaymentDeclined) {
		t.Fatalf("2nd Charge() error = %v, want ErrPaymentDeclined", err)
	}
	if err := gateway.Charge(context.Background(), "order-1", amount); err != nil {
		t.Fatalf("3rd Charge() error = %v, want nil", err)
	}
	if gateway.Calls() != 3 {
		t.Fatalf("Calls() = %d, want 3", gateway.Calls())
	}
}
