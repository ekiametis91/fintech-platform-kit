package usecases

import (
	"context"
	"fmt"

	"github.com/ekiametis91/fintech-platform-kit/pkg/events"
	"github.com/ekiametis91/fintech-platform-kit/pkg/money"
	"github.com/ekiametis91/fintech-platform-kit/services/wallet-ledger/internal/application/ports"
	"github.com/ekiametis91/fintech-platform-kit/services/wallet-ledger/internal/domain"
)

// OpenWalletUseCase creates a new, zero-balance wallet. It is the one
// way a wallet's first row ever gets written — WalletRepository.Save's
// insert path requires Version 0, which only a freshly constructed,
// never-deposited domain.Wallet has, by construction. Funding a wallet
// is a separate call (DepositUseCase) on purpose: "this owner exists
// and has an account" and "this account now has money in it" are two
// different facts, two different domain events, and in general happen
// at two different times.
type OpenWalletUseCase struct {
	wallets ports.WalletRepository
	outbox  events.OutboxWriter
}

// NewOpenWalletUseCase builds an OpenWalletUseCase.
func NewOpenWalletUseCase(wallets ports.WalletRepository, outbox events.OutboxWriter) *OpenWalletUseCase {
	return &OpenWalletUseCase{wallets: wallets, outbox: outbox}
}

// Execute opens a new wallet for ownerID in currency.
func (uc *OpenWalletUseCase) Execute(ctx context.Context, ownerID string, currency money.Currency) (*domain.Wallet, error) {
	wallet := domain.NewWallet(ownerID, currency)

	err := uc.wallets.WithTransaction(ctx, func(ctx context.Context, tx any) error {
		if err := uc.wallets.Save(ctx, tx, wallet); err != nil {
			return err
		}

		envelopes, err := toEnvelopes(wallet)
		if err != nil {
			return err
		}
		for _, envelope := range envelopes {
			if err := uc.outbox.Write(ctx, tx, envelope); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("usecases: open wallet: %w", err)
	}

	wallet.ClearEvents()
	return wallet, nil
}
