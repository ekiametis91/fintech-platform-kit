// Package memory holds wallet-ledger's in-memory reference adapters —
// fast, disposable, used by every use-case test in this service and by
// `go run ./cmd/api` with no DATABASE_URL set. Never for production:
// nothing here is durable, and WithTransaction does not even open a
// real transaction (there is nothing to roll back in a map).
package memory

import (
	"context"
	"sync"

	"github.com/ekiametis91/fintech-platform-kit/services/wallet-ledger/internal/application/ports"
	"github.com/ekiametis91/fintech-platform-kit/services/wallet-ledger/internal/domain"
	"github.com/google/uuid"
)

// WalletRepository is an in-memory ports.WalletRepository, including a
// real optimistic-lock check — the one piece of WalletRepository's
// contract a fake cannot skip and still be useful for testing a use
// case's retry-on-conflict logic.
type WalletRepository struct {
	mu      sync.Mutex
	wallets map[uuid.UUID]domain.Wallet
}

// NewWalletRepository builds an empty WalletRepository.
func NewWalletRepository() *WalletRepository {
	return &WalletRepository{wallets: make(map[uuid.UUID]domain.Wallet)}
}

func (r *WalletRepository) Save(ctx context.Context, tx any, wallet *domain.Wallet) error {
	r.mu.Lock()
	defer r.mu.Unlock()

	existing, found := r.wallets[wallet.ID]
	if !found {
		// A never-before-saved wallet always has Version 0 (set by
		// domain.NewWallet and never bumped before its first Save) —
		// anything else means a caller tried to insert a wallet that
		// was already mutated without ever being loaded from storage.
		if wallet.Version != 0 {
			return &ports.OptimisticLockError{WalletID: wallet.ID, Expected: 0, Actual: wallet.Version}
		}
	} else if expectedPriorVersion := wallet.Version - 1; existing.Version != expectedPriorVersion {
		return &ports.OptimisticLockError{WalletID: wallet.ID, Expected: expectedPriorVersion, Actual: existing.Version}
	}

	r.wallets[wallet.ID] = *wallet.Snapshot()
	return nil
}

func (r *WalletRepository) FindByID(ctx context.Context, id uuid.UUID) (*domain.Wallet, error) {
	r.mu.Lock()
	defer r.mu.Unlock()

	w, ok := r.wallets[id]
	if !ok {
		return nil, ports.ErrWalletNotFound
	}
	return &w, nil
}

func (r *WalletRepository) ListAll(ctx context.Context) ([]*domain.Wallet, error) {
	r.mu.Lock()
	defer r.mu.Unlock()

	out := make([]*domain.Wallet, 0, len(r.wallets))
	for _, w := range r.wallets {
		w := w
		out = append(out, &w)
	}
	return out, nil
}

// WithTransaction just calls fn with a nil tx — there is no real
// transaction to open over a map, and every method here already
// locks mu for the duration of its own call.
func (r *WalletRepository) WithTransaction(ctx context.Context, fn func(ctx context.Context, tx any) error) error {
	return fn(ctx, nil)
}
