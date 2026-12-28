package ports

import (
	"context"

	"github.com/ekiametis91/fintech-platform-kit/pkg/money"
	"github.com/google/uuid"
)

// FraudCheck is an external, unreliable dependency a withdrawal
// consults before it is allowed to proceed — the one call in this
// service meant to be wrapped in pkg/resilience's retry and circuit
// breaker, exactly the way example-orders wraps its payment gateway.
// A withdrawal's own correctness (balance, ledger, optimistic lock)
// never depends on FraudCheck being reliable; its availability only
// gates whether a withdrawal is allowed to start.
type FraudCheck interface {
	// Approve reports whether a withdrawal of amount from walletID
	// should proceed.
	Approve(ctx context.Context, walletID uuid.UUID, amount money.Money) (bool, error)
}
