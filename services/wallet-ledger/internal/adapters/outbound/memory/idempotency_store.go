package memory

import (
	"context"
	"sync"

	"github.com/ekiametis91/fintech-platform-kit/services/wallet-ledger/internal/application/ports"
)

// IdempotencyStore is an in-memory ports.IdempotencyStore.
type IdempotencyStore struct {
	mu      sync.Mutex
	claimed map[string]bool
}

// NewIdempotencyStore builds an empty IdempotencyStore.
func NewIdempotencyStore() *IdempotencyStore {
	return &IdempotencyStore{claimed: make(map[string]bool)}
}

func (s *IdempotencyStore) Reserve(ctx context.Context, tx any, operation, key string) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	compositeKey := operation + ":" + key
	if s.claimed[compositeKey] {
		return ports.ErrIdempotencyKeyInUse
	}
	s.claimed[compositeKey] = true
	return nil
}
