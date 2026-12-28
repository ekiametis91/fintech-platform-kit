package memory

import (
	"context"
	"sync"

	"github.com/ekiametis91/fintech-platform-kit/services/wallet-ledger/internal/application/ports"
)

// TransactionSearch is an in-memory ports.TransactionSearchRepository
// — the fake a projector's and a use case's tests index into directly,
// with no eventual-consistency delay, unlike the real Elasticsearch
// adapter it stands in for.
type TransactionSearch struct {
	mu    sync.Mutex
	views []ports.TransactionView
}

// NewTransactionSearch builds an empty TransactionSearch.
func NewTransactionSearch() *TransactionSearch {
	return &TransactionSearch{}
}

func (s *TransactionSearch) Index(ctx context.Context, view ports.TransactionView) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.views = append(s.views, view)
	return nil
}

func (s *TransactionSearch) Search(ctx context.Context, filter ports.TransactionSearchFilter) ([]ports.TransactionView, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	var out []ports.TransactionView
	for _, v := range s.views {
		if v.WalletID != filter.WalletID {
			continue
		}
		if filter.Direction != "" && v.Direction != filter.Direction {
			continue
		}
		if filter.ReferenceID != "" && v.ReferenceID != filter.ReferenceID {
			continue
		}
		out = append(out, v)
		if filter.Limit > 0 && len(out) >= filter.Limit {
			break
		}
	}
	return out, nil
}
