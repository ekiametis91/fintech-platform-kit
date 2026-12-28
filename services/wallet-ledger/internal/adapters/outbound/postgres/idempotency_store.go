package postgres

import (
	"context"
	"errors"
	"fmt"

	"github.com/ekiametis91/fintech-platform-kit/services/wallet-ledger/internal/application/ports"
	"github.com/jackc/pgx/v5/pgconn"
)

// uniqueViolation is Postgres' SQLSTATE for a unique-constraint
// violation — the one error code this adapter translates into
// ports.ErrIdempotencyKeyInUse; every other error passes through
// unwrapped, as an unexpected failure.
const uniqueViolation = "23505"

// IdempotencyStore is a real ports.IdempotencyStore: Reserve is one
// INSERT against idempotency_keys' (operation, key) primary key, so a
// duplicate reservation fails as a unique-constraint violation rather
// than needing a SELECT-then-INSERT race of its own.
type IdempotencyStore struct{}

// NewIdempotencyStore builds an IdempotencyStore. It holds no state —
// Reserve always runs against whatever tx it is given — so there is
// nothing to construct it with.
func NewIdempotencyStore() *IdempotencyStore {
	return &IdempotencyStore{}
}

func (s *IdempotencyStore) Reserve(ctx context.Context, tx any, operation, key string) error {
	q, err := txQuerier(tx)
	if err != nil {
		return err
	}

	_, err = q.Exec(ctx, `
		INSERT INTO idempotency_keys (operation, key, created_at) VALUES ($1, $2, now())
	`, operation, key)
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == uniqueViolation {
			return ports.ErrIdempotencyKeyInUse
		}
		return fmt.Errorf("postgres: reserve idempotency key: %w", err)
	}
	return nil
}
