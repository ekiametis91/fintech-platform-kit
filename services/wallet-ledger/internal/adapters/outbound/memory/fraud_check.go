package memory

import (
	"context"

	"github.com/ekiametis91/fintech-platform-kit/pkg/money"
	"github.com/google/uuid"
)

// FraudCheck is an in-memory ports.FraudCheck that approves every
// withdrawal after optionally failing a fixed number of times first —
// the same "fail N times, then succeed" shape
// memory.FakePaymentGateway uses in example-orders, for exercising a
// caller's retry/circuit-breaker wiring without a real fraud service.
type FraudCheck struct {
	failuresRemaining int
}

// NewFraudCheck builds a FraudCheck that fails failures times before
// approving every call after that.
func NewFraudCheck(failures int) *FraudCheck {
	return &FraudCheck{failuresRemaining: failures}
}

func (f *FraudCheck) Approve(ctx context.Context, walletID uuid.UUID, amount money.Money) (bool, error) {
	if f.failuresRemaining > 0 {
		f.failuresRemaining--
		return false, errTransientFraudCheckFailure
	}
	return true, nil
}

var errTransientFraudCheckFailure = &transientError{"memory: fraud check temporarily unavailable"}

type transientError struct{ msg string }

func (e *transientError) Error() string { return e.msg }
