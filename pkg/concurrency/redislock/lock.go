// Package redislock implements a distributed lock over Redis with a
// mandatory TTL and an ownership token, so the two failure modes a naive
// SETNX lock has — a lock held forever by a crashed holder, and a holder
// releasing a lock it no longer owns because it expired and someone else
// acquired it — are both structurally impossible here, not just
// "unlikely".
package redislock

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/redis/go-redis/v9"
)

// ErrNotAcquired is returned by Acquire when the key is already locked by
// someone else.
var ErrNotAcquired = errors.New("redislock: not acquired")

// releaseScript deletes the key only if it still holds this exact token —
// a plain DEL after the TTL check would race: the lock could expire and
// be re-acquired by another holder in between the GET and the DEL. The
// Lua script runs atomically inside Redis, so there is no such window.
var releaseScript = redis.NewScript(`
if redis.call("GET", KEYS[1]) == ARGV[1] then
	return redis.call("DEL", KEYS[1])
else
	return 0
end
`)

// extendScript renews the TTL only if the caller still owns the lock —
// same atomicity reasoning as releaseScript.
var extendScript = redis.NewScript(`
if redis.call("GET", KEYS[1]) == ARGV[1] then
	return redis.call("PEXPIRE", KEYS[1], ARGV[2])
else
	return 0
end
`)

// Lock is a held distributed lock. It is only ever constructed by
// Acquire, never zero-valued by a caller, so Release always has a real
// token to check against.
type Lock struct {
	client *redis.Client
	key    string
	token  string
}

// Acquire takes the lock identified by key for ttl, or returns
// ErrNotAcquired if someone else already holds it. ttl must be long
// enough to cover the critical section it protects — there is no
// auto-renew here on purpose: a caller whose section can run longer than
// it expected should call Extend explicitly, not rely on magic.
func Acquire(ctx context.Context, client *redis.Client, key string, ttl time.Duration) (*Lock, error) {
	if ttl <= 0 {
		return nil, fmt.Errorf("redislock: ttl must be positive, got %v", ttl)
	}
	token := uuid.NewString()

	ok, err := client.SetNX(ctx, key, token, ttl).Result()
	if err != nil {
		return nil, fmt.Errorf("redislock: SETNX %s: %w", key, err)
	}
	if !ok {
		return nil, ErrNotAcquired
	}
	return &Lock{client: client, key: key, token: token}, nil
}

// Release frees the lock, but only if it is still this Lock's token —
// releasing a lock that already expired and was re-acquired by someone
// else is a no-op, never a DEL of that other holder's lock.
func (l *Lock) Release(ctx context.Context) error {
	n, err := releaseScript.Run(ctx, l.client, []string{l.key}, l.token).Int()
	if err != nil {
		return fmt.Errorf("redislock: release %s: %w", l.key, err)
	}
	if n == 0 {
		return fmt.Errorf("redislock: release %s: %w (lock expired or stolen)", l.key, ErrNotAcquired)
	}
	return nil
}

// Extend renews the lock's TTL, failing the same way Release does if the
// lock is no longer owned by this token.
func (l *Lock) Extend(ctx context.Context, ttl time.Duration) error {
	n, err := extendScript.Run(ctx, l.client, []string{l.key}, l.token, ttl.Milliseconds()).Int()
	if err != nil {
		return fmt.Errorf("redislock: extend %s: %w", l.key, err)
	}
	if n == 0 {
		return fmt.Errorf("redislock: extend %s: %w (lock expired or stolen)", l.key, ErrNotAcquired)
	}
	return nil
}

// WithLock acquires key, runs fn, and always releases afterward — the
// shape most call sites actually want, so the common case never forgets
// to release.
func WithLock(ctx context.Context, client *redis.Client, key string, ttl time.Duration, fn func(ctx context.Context) error) error {
	lock, err := Acquire(ctx, client, key, ttl)
	if err != nil {
		return err
	}
	defer func() { _ = lock.Release(ctx) }()
	return fn(ctx)
}
