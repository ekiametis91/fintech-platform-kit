package memory

import (
	"context"
	"sync"

	"github.com/ekiametis91/fintech-platform-kit/pkg/money"
	"github.com/ekiametis91/fintech-platform-kit/services/wallet-ledger/internal/domain"
	"github.com/google/uuid"
)

// LedgerRepository is an in-memory ports.LedgerRepository.
type LedgerRepository struct {
	mu      sync.Mutex
	entries []domain.LedgerEntry
}

// NewLedgerRepository builds an empty LedgerRepository.
func NewLedgerRepository() *LedgerRepository {
	return &LedgerRepository{}
}

func (r *LedgerRepository) Append(ctx context.Context, tx any, entry *domain.LedgerEntry) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.entries = append(r.entries, *entry)
	return nil
}

func (r *LedgerRepository) ListByWallet(ctx context.Context, walletID uuid.UUID) ([]domain.LedgerEntry, error) {
	r.mu.Lock()
	defer r.mu.Unlock()

	var out []domain.LedgerEntry
	for _, e := range r.entries {
		if e.WalletID == walletID {
			out = append(out, e)
		}
	}
	return out, nil
}

func (r *LedgerRepository) SumByWallet(ctx context.Context, walletID uuid.UUID, currency money.Currency) (money.Money, error) {
	entries, _ := r.ListByWallet(ctx, walletID)

	sum := money.FromCents(0, currency)
	for _, e := range entries {
		var err error
		sum, err = sum.Add(money.FromCents(e.SignedCents(), currency))
		if err != nil {
			return money.Money{}, err
		}
	}
	return sum, nil
}
