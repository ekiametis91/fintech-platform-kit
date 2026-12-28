// Package ports holds every interface wallet-ledger's use cases depend
// on. As in example-orders, nothing in application or domain imports
// an adapter package directly.
package ports

import (
	"context"
	"errors"

	"github.com/ekiametis91/fintech-platform-kit/services/wallet-ledger/internal/domain"
	"github.com/google/uuid"
)

// ErrWalletNotFound is the port-level "no such wallet" sentinel, same
// convention as example-orders' ports.ErrOrderNotFound.
var ErrWalletNotFound = errors.New("ports: wallet not found")

// OptimisticLockError is returned by WalletRepository.Save when the
// wallet row's version in the database no longer matches Expected —
// another transaction committed a change first. It is a structured
// type, not a sentinel, because a caller (a use case) needs Expected
// and Actual to decide how to respond: a use case reloads the wallet
// and retries the whole operation a bounded number of times (see
// internal/application/usecases' retry loop); an HTTP handler that
// somehow still sees this after retries map it to apierrors.Conflict.
// Contrast with example-orders, which avoids this class of conflict
// entirely by serializing idempotency keys through a Redis lock before
// a use case ever starts (ADR 0007).
type OptimisticLockError struct {
	WalletID uuid.UUID
	Expected int64
	Actual   int64
}

func (e *OptimisticLockError) Error() string {
	return "ports: wallet " + e.WalletID.String() + " version conflict"
}

// WalletRepository persists and retrieves Wallets. Save's optimistic
// check is: the row's current version must equal wallet.Version-1
// (the version the aggregate had before this change), and it writes
// wallet.Version (after the change) — see the Postgres adapter for the
// exact UPDATE ... WHERE version = $old this implements.
type WalletRepository interface {
	// Save persists wallet. For a wallet whose Version is 0, this is an
	// insert. For any other Version, it is a compare-and-swap update
	// that returns *OptimisticLockError if the row's version has moved
	// on since wallet was loaded.
	Save(ctx context.Context, tx any, wallet *domain.Wallet) error
	FindByID(ctx context.Context, id uuid.UUID) (*domain.Wallet, error)
	ListAll(ctx context.Context) ([]*domain.Wallet, error)
	WithTransaction(ctx context.Context, fn func(ctx context.Context, tx any) error) error
}
