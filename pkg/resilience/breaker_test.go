package resilience

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/sony/gobreaker/v2"
)

func TestBreakerOpensAfterConsecutiveFailures(t *testing.T) {
	b := NewBreaker[string](BreakerConfig{
		Name:                      "test",
		TripOnConsecutiveFailures: 2,
		OpenTimeout:               time.Minute,
	})

	fail := func(ctx context.Context) (string, error) { return "", errors.New("down") }

	if _, err := b.Execute(context.Background(), fail); err == nil {
		t.Fatal("1st call: error = nil, want failure")
	}
	if _, err := b.Execute(context.Background(), fail); err == nil {
		t.Fatal("2nd call: error = nil, want failure")
	}
	if got := b.State(); got != gobreaker.StateOpen {
		t.Fatalf("State() = %v, want Open after 2 consecutive failures", got)
	}

	// While open, Execute must reject immediately without calling fn.
	called := false
	_, err := b.Execute(context.Background(), func(ctx context.Context) (string, error) {
		called = true
		return "", nil
	})
	if !errors.Is(err, gobreaker.ErrOpenState) {
		t.Fatalf("Execute() error = %v, want ErrOpenState", err)
	}
	if called {
		t.Fatal("fn was called while breaker is open")
	}
}

func TestBreakerStaysClosedOnSuccess(t *testing.T) {
	b := NewBreaker[int](BreakerConfig{Name: "test", TripOnConsecutiveFailures: 1})

	v, err := b.Execute(context.Background(), func(ctx context.Context) (int, error) { return 42, nil })
	if err != nil {
		t.Fatalf("Execute() error = %v", err)
	}
	if v != 42 {
		t.Fatalf("Execute() = %d, want 42", v)
	}
	if got := b.State(); got != gobreaker.StateClosed {
		t.Fatalf("State() = %v, want Closed", got)
	}
}
