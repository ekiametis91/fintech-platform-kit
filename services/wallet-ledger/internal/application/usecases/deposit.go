package usecases

import (
	"context"
	"errors"
	"fmt"
	"log/slog"

	"github.com/ekiametis91/fintech-platform-kit/pkg/events"
	"github.com/ekiametis91/fintech-platform-kit/pkg/money"
	"github.com/ekiametis91/fintech-platform-kit/services/wallet-ledger/internal/application/ports"
	"github.com/ekiametis91/fintech-platform-kit/services/wallet-ledger/internal/domain"
	"github.com/google/uuid"
)

// DepositUseCase credits a wallet: golden path is
// applyChange(DirectionCredit) with idempotencyOp "deposit", so a
// retried request with the same idempotencyKey is recognized at the
// database's unique constraint and answered with the wallet's current
// state instead of being applied twice.
type DepositUseCase struct {
	deps   ledgerDeps
	logger *slog.Logger
}

// NewDepositUseCase builds a DepositUseCase.
func NewDepositUseCase(wallets ports.WalletRepository, ledger ports.LedgerRepository, outbox events.OutboxWriter, idempotency ports.IdempotencyStore, logger *slog.Logger) *DepositUseCase {
	return &DepositUseCase{
		deps:   ledgerDeps{wallets: wallets, ledger: ledger, outbox: outbox, idempotency: idempotency},
		logger: logger,
	}
}

// Execute credits amount to walletID. idempotencyKey must be unique
// per logical deposit — a client-generated key, not derived from
// amount/walletID, exactly like example-orders' idempotency_key.
func (uc *DepositUseCase) Execute(ctx context.Context, idempotencyKey string, walletID uuid.UUID, amount money.Money) (*domain.Wallet, error) {
	wallet, err := uc.deps.applyChange(ctx, walletID, domain.DirectionCredit, amount, idempotencyKey, "deposit", "deposit",
		func(w *domain.Wallet, amount money.Money, referenceID string) error {
			return w.Deposit(amount, referenceID)
		},
	)
	if err == nil {
		return wallet, nil
	}

	if errors.Is(err, ports.ErrIdempotencyKeyInUse) {
		uc.logger.InfoContext(ctx, "deposit idempotency key already used; returning current state", "idempotency_key", idempotencyKey)
		return uc.deps.wallets.FindByID(ctx, walletID)
	}

	return nil, fmt.Errorf("usecases: deposit: %w", err)
}
