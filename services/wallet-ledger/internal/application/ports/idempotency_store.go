package ports

import (
	"context"
	"errors"
)

// ErrIdempotencyKeyInUse is returned by IdempotencyStore.Reserve when
// key has already been claimed for this operation — a retried or
// duplicated request, not a new one. A use case treats this as "the
// operation already ran; do nothing further", never as a failure to
// surface to the caller.
var ErrIdempotencyKeyInUse = errors.New("ports: idempotency key already in use")

// IdempotencyStore makes a (operation, key) pair claimable exactly
// once, enforced at the database level by a unique constraint — not
// by a distributed lock. Contrast with example-orders, which holds a
// Redis lock for the duration of the whole operation (ADR 0007): here,
// Reserve is one INSERT inside the same transaction as the wallet
// update and the ledger append, so "claim the key" and "apply the
// change" either both commit or both roll back, with no lock to hold,
// renew or leak.
type IdempotencyStore interface {
	// Reserve claims key for operation inside tx. Returns
	// ErrIdempotencyKeyInUse if it is already claimed — the adapter
	// translates its driver's unique-constraint-violation error into
	// this sentinel, so no caller needs to know which database raised
	// it.
	Reserve(ctx context.Context, tx any, operation, key string) error
}
