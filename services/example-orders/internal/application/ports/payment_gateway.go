package ports

import (
	"context"

	"github.com/ekiametis91/fintech-platform-kit/pkg/money"
)

// PaymentGateway charges an amount for an order. It is the one port in
// this service that models a real external dependency — the kind of
// call pkg/resilience's retry and breaker exist to wrap, and
// pkg/observability's RED metrics exist to measure. A real adapter talks
// to a real gateway's SDK; the memory adapter used by this demo and its
// tests fakes success/failure deterministically.
type PaymentGateway interface {
	Charge(ctx context.Context, orderID string, amount money.Money) error
}
