// Package resilience gives every outbound integration the same two
// primitives: Retry (exponential backoff with full jitter) and Breaker (a
// typed wrapper over sony/gobreaker/v2). A service wraps a call with
// exactly one of these — never hand-rolled retry loops or ad hoc "try 3
// times" constants scattered across call sites.
package resilience

import (
	"context"
	"errors"
	"math"
	"math/rand/v2"
	"time"
)

// RetryConfig bounds a retry loop. MaxAttempts counts the first try, so 1
// means "no retry". BaseDelay and MaxDelay bound the exponential backoff;
// full jitter (Do picks a random delay in [0, computed]) is what actually
// prevents a thundering herd after a shared dependency recovers — a fixed
// or even non-jittered exponential backoff still synchronizes retries
// across every caller that failed at the same moment.
type RetryConfig struct {
	MaxAttempts int
	BaseDelay   time.Duration
	MaxDelay    time.Duration
}

// DefaultRetryConfig is a sane default for a synchronous outbound call: 4
// attempts, starting at 100ms, capped at 2s.
var DefaultRetryConfig = RetryConfig{MaxAttempts: 4, BaseDelay: 100 * time.Millisecond, MaxDelay: 2 * time.Second}

// Permanent wraps an error to signal Do that no further retry is worth
// it — a 4xx-style "this will never succeed" response, as opposed to a
// 5xx/timeout/connection-reset that a retry might fix. Do never guesses
// this from the error type; the caller decides and wraps explicitly.
func Permanent(err error) error {
	if err == nil {
		return nil
	}
	return &permanentError{err: err}
}

type permanentError struct{ err error }

func (p *permanentError) Error() string { return p.err.Error() }
func (p *permanentError) Unwrap() error { return p.err }

// Do runs fn up to cfg.MaxAttempts times, sleeping with exponential
// backoff and full jitter between attempts, and stops early if ctx is
// done or fn returns a Permanent error. It returns the last error
// encountered, or nil on the first success.
func Do(ctx context.Context, cfg RetryConfig, fn func(ctx context.Context) error) error {
	var lastErr error
	for attempt := 0; attempt < cfg.MaxAttempts; attempt++ {
		if err := ctx.Err(); err != nil {
			return err
		}

		err := fn(ctx)
		if err == nil {
			return nil
		}
		lastErr = err

		var perm *permanentError
		if errors.As(err, &perm) {
			return perm.err
		}

		if attempt == cfg.MaxAttempts-1 {
			break
		}

		delay := backoffDelay(cfg, attempt)
		timer := time.NewTimer(delay)
		select {
		case <-ctx.Done():
			timer.Stop()
			return ctx.Err()
		case <-timer.C:
		}
	}
	return lastErr
}

// backoffDelay computes a full-jitter exponential delay for the given
// zero-based attempt index: a uniform random value in [0, min(maxDelay,
// baseDelay*2^attempt)].
func backoffDelay(cfg RetryConfig, attempt int) time.Duration {
	exp := float64(cfg.BaseDelay) * math.Pow(2, float64(attempt))
	capped := math.Min(exp, float64(cfg.MaxDelay))
	if capped <= 0 {
		return 0
	}
	return time.Duration(rand.Int64N(int64(capped)))
}
