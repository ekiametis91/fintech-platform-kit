package usecases

import (
	"context"

	"github.com/ekiametis91/fintech-platform-kit/services/wallet-ledger/internal/application/ports"
	"github.com/ekiametis91/fintech-platform-kit/services/wallet-ledger/internal/domain"
	"github.com/google/uuid"
)

// GetStatementUseCase reads a wallet's full transaction history from
// LedgerRepository — the source of truth, strongly consistent with
// whatever the last committed Deposit/Withdraw/Transfer leg did.
// Contrast with SearchTransactionsUseCase, which reads the CQRS
// projection instead and may lag behind by however long the projector
// takes to catch up.
type GetStatementUseCase struct {
	ledger ports.LedgerRepository
}

// NewGetStatementUseCase builds a GetStatementUseCase.
func NewGetStatementUseCase(ledger ports.LedgerRepository) *GetStatementUseCase {
	return &GetStatementUseCase{ledger: ledger}
}

// Execute returns every LedgerEntry for walletID.
func (uc *GetStatementUseCase) Execute(ctx context.Context, walletID uuid.UUID) ([]domain.LedgerEntry, error) {
	return uc.ledger.ListByWallet(ctx, walletID)
}
