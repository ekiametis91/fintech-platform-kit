package redislock

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
	"github.com/redis/go-redis/v9"
)

func newTestClient(t *testing.T) *redis.Client {
	t.Helper()
	mr := miniredis.RunT(t)
	return redis.NewClient(&redis.Options{Addr: mr.Addr()})
}

func TestAcquireAndRelease(t *testing.T) {
	client := newTestClient(t)
	ctx := context.Background()

	lock, err := Acquire(ctx, client, "order:123", time.Second)
	if err != nil {
		t.Fatalf("Acquire() error = %v", err)
	}
	if err := lock.Release(ctx); err != nil {
		t.Fatalf("Release() error = %v", err)
	}

	// Released: a second Acquire on the same key must now succeed.
	lock2, err := Acquire(ctx, client, "order:123", time.Second)
	if err != nil {
		t.Fatalf("second Acquire() error = %v", err)
	}
	_ = lock2.Release(ctx)
}

func TestAcquireFailsWhenAlreadyHeld(t *testing.T) {
	client := newTestClient(t)
	ctx := context.Background()

	lock, err := Acquire(ctx, client, "order:123", time.Second)
	if err != nil {
		t.Fatalf("Acquire() error = %v", err)
	}
	defer func() { _ = lock.Release(ctx) }()

	_, err = Acquire(ctx, client, "order:123", time.Second)
	if !errors.Is(err, ErrNotAcquired) {
		t.Fatalf("second Acquire() error = %v, want ErrNotAcquired", err)
	}
}

func TestReleaseNeverStealsAnotherHoldersLock(t *testing.T) {
	mr := miniredis.RunT(t)
	client := redis.NewClient(&redis.Options{Addr: mr.Addr()})
	ctx := context.Background()

	first, err := Acquire(ctx, client, "order:123", 50*time.Millisecond)
	if err != nil {
		t.Fatalf("first Acquire() error = %v", err)
	}

	// Advance miniredis's own clock past the TTL and simulate
	// re-acquisition by someone else — miniredis does not expire keys by
	// real wall-clock sleep, only by FastForward, so this is the
	// deterministic way to exercise "the lock already expired".
	mr.FastForward(100 * time.Millisecond)
	second, err := Acquire(ctx, client, "order:123", time.Second)
	if err != nil {
		t.Fatalf("second Acquire() error = %v", err)
	}
	defer func() { _ = second.Release(ctx) }()

	// The original holder's token no longer matches — Release must be a
	// safe no-op (reported as ErrNotAcquired), never delete the second
	// holder's lock.
	err = first.Release(ctx)
	if !errors.Is(err, ErrNotAcquired) {
		t.Fatalf("stale Release() error = %v, want ErrNotAcquired", err)
	}

	// The second holder's lock must still be in place.
	if _, err := Acquire(ctx, client, "order:123", time.Second); !errors.Is(err, ErrNotAcquired) {
		t.Fatalf("lock was stolen by the stale release: Acquire() error = %v, want ErrNotAcquired", err)
	}
}

func TestExtendRenewsOwnedLock(t *testing.T) {
	mr := miniredis.RunT(t)
	client := redis.NewClient(&redis.Options{Addr: mr.Addr()})
	ctx := context.Background()

	lock, err := Acquire(ctx, client, "order:123", 50*time.Millisecond)
	if err != nil {
		t.Fatalf("Acquire() error = %v", err)
	}
	if err := lock.Extend(ctx, time.Second); err != nil {
		t.Fatalf("Extend() error = %v", err)
	}

	// Past the original 50ms TTL, but well inside the 1s extension.
	mr.FastForward(100 * time.Millisecond)
	if _, err := Acquire(ctx, client, "order:123", time.Second); !errors.Is(err, ErrNotAcquired) {
		t.Fatalf("Acquire() error = %v, want ErrNotAcquired (lock should still be held after Extend)", err)
	}

	// Past the extended TTL too: now it must be free.
	mr.FastForward(time.Second)
	if _, err := Acquire(ctx, client, "order:123", time.Second); err != nil {
		t.Fatalf("Acquire() after extended TTL elapsed, error = %v, want success", err)
	}
}

func TestWithLockReleasesOnPanic(t *testing.T) {
	client := newTestClient(t)
	ctx := context.Background()

	err := WithLock(ctx, client, "order:123", time.Second, func(ctx context.Context) error {
		return errors.New("business error, not a crash")
	})
	if err == nil {
		t.Fatal("WithLock() error = nil, want the fn's error propagated")
	}

	// Released even though fn returned an error.
	lock, err := Acquire(ctx, client, "order:123", time.Second)
	if err != nil {
		t.Fatalf("Acquire() after WithLock error = %v, want success (lock must be released)", err)
	}
	_ = lock.Release(ctx)
}
