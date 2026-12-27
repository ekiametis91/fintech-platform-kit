package resilience

import (
	"context"
	"time"

	"github.com/sony/gobreaker/v2"
)

// BreakerConfig tunes when a Breaker trips open. It mirrors the fields
// gobreaker exposes directly, but as plain data (no gobreaker import
// needed at the call site), so a service's wiring code never imports the
// underlying library.
type BreakerConfig struct {
	// Name identifies the breaker in logs/metrics — one per external
	// dependency (e.g. "asaas-gateway", "document-analyzer").
	Name string
	// MaxRequestsHalfOpen caps how many trial requests run while the
	// breaker is half-open, deciding whether to close again.
	MaxRequestsHalfOpen uint32
	// OpenTimeout is how long the breaker stays open before allowing a
	// half-open trial.
	OpenTimeout time.Duration
	// TripOnConsecutiveFailures opens the breaker after this many
	// consecutive failures — 0 disables the consecutive-failure trigger
	// (use TripOnFailureRatio instead, or both).
	TripOnConsecutiveFailures uint32
	// TripOnFailureRatio opens the breaker when, over a rolling window of
	// at least MinRequestsForRatio calls, the failure ratio reaches this
	// value (0 disables it).
	TripOnFailureRatio  float64
	MinRequestsForRatio uint32
}

// Breaker wraps a gobreaker.CircuitBreaker behind this package's own
// type, so pkg/resilience is the only place that imports gobreaker
// directly — swapping the underlying breaker library later never touches
// a service's code.
type Breaker[T any] struct {
	inner *gobreaker.CircuitBreaker[T]
}

// NewBreaker builds a Breaker from cfg.
func NewBreaker[T any](cfg BreakerConfig) *Breaker[T] {
	settings := gobreaker.Settings{
		Name:        cfg.Name,
		MaxRequests: cfg.MaxRequestsHalfOpen,
		Timeout:     cfg.OpenTimeout,
		ReadyToTrip: func(counts gobreaker.Counts) bool {
			if cfg.TripOnConsecutiveFailures > 0 && counts.ConsecutiveFailures >= cfg.TripOnConsecutiveFailures {
				return true
			}
			if cfg.TripOnFailureRatio > 0 && counts.Requests >= cfg.MinRequestsForRatio {
				ratio := float64(counts.TotalFailures) / float64(counts.Requests)
				return ratio >= cfg.TripOnFailureRatio
			}
			return false
		},
	}
	return &Breaker[T]{inner: gobreaker.NewCircuitBreaker[T](settings)}
}

// Execute runs fn through the breaker: rejected immediately with
// gobreaker.ErrOpenState while open, and counted toward the trip decision
// either way while closed or half-open.
func (b *Breaker[T]) Execute(ctx context.Context, fn func(ctx context.Context) (T, error)) (T, error) {
	return b.inner.Execute(func() (T, error) { return fn(ctx) })
}

// State exposes the breaker's current state, for a health endpoint or a
// gauge metric — never for branching business logic, which should just
// call Execute and handle the error.
func (b *Breaker[T]) State() gobreaker.State {
	return b.inner.State()
}
