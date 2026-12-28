package usecases

import (
	"context"

	"github.com/ekiametis91/fintech-platform-kit/services/wallet-ledger/internal/application/ports"
)

// SearchTransactionsUseCase reads the CQRS projection
// (ports.TransactionSearchRepository) — a query-optimized, eventually
// consistent view kept up to date by internal/projector from the same
// domain events the write side recorded. It exists specifically for
// queries the write side's schema is not shaped for (free-text
// description search, cross-field filters); a client that needs the
// authoritative, just-written balance should call GetStatementUseCase
// or read Wallet.Balance instead.
type SearchTransactionsUseCase struct {
	search ports.TransactionSearchRepository
}

// NewSearchTransactionsUseCase builds a SearchTransactionsUseCase.
func NewSearchTransactionsUseCase(search ports.TransactionSearchRepository) *SearchTransactionsUseCase {
	return &SearchTransactionsUseCase{search: search}
}

// Execute runs filter against the CQRS projection.
func (uc *SearchTransactionsUseCase) Execute(ctx context.Context, filter ports.TransactionSearchFilter) ([]ports.TransactionView, error) {
	return uc.search.Search(ctx, filter)
}
