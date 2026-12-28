package memory

import (
	"context"
	"errors"
	"sync/atomic"

	"github.com/ekiametis91/fintech-platform-kit/pkg/money"
)

// ErrPaymentDeclined is returned by FakePaymentGateway when it is
// configured to fail.
var ErrPaymentDeclined = errors.New("memory: payment declined")

// FakePaymentGateway is a deterministic ports.PaymentGateway stand-in: it
// fails the first FailuresBeforeSuccess calls, then succeeds — enough to
// exercise CreateOrderUseCase's retry without a real gateway, and
// without flakiness from real randomness.
type FakePaymentGateway struct {
	failuresBeforeSuccess int64
	calls                 atomic.Int64
}

// NewFakePaymentGateway builds a gateway that declines the first
// failuresBeforeSuccess calls and succeeds afterward. 0 means "always
// succeeds".
func NewFakePaymentGateway(failuresBeforeSuccess int64) *FakePaymentGateway {
	return &FakePaymentGateway{failuresBeforeSuccess: failuresBeforeSuccess}
}

func (g *FakePaymentGateway) Charge(ctx context.Context, orderID string, amount money.Money) error {
	n := g.calls.Add(1)
	if n <= g.failuresBeforeSuccess {
		return ErrPaymentDeclined
	}
	return nil
}

// Calls returns how many times Charge has been called, for a test to
// assert the retry count.
func (g *FakePaymentGateway) Calls() int64 {
	return g.calls.Load()
}
