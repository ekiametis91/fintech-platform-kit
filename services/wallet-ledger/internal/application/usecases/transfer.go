package usecases

import (
	"context"
	"errors"
	"fmt"
	"log/slog"

	"github.com/ekiametis91/fintech-platform-kit/pkg/events"
	"github.com/ekiametis91/fintech-platform-kit/pkg/money"
	"github.com/ekiametis91/fintech-platform-kit/pkg/saga"
	"github.com/ekiametis91/fintech-platform-kit/services/wallet-ledger/internal/application/ports"
	"github.com/ekiametis91/fintech-platform-kit/services/wallet-ledger/internal/domain"
	"github.com/google/uuid"
)

// TransferUseCase moves amount from one wallet to another using
// pkg/saga: step one debits the source wallet, step two credits the
// destination. If the credit step fails — the destination wallet
// doesn't exist, a currency mismatch, one optimistic-lock retry budget
// exhausted — pkg/saga compensates step one by crediting the source
// back. On this append-only ledger, "crediting back" always means
// appending a new, reversing LedgerEntry; the original debit entry is
// never edited or deleted (ADR 0009). The two legs are never one
// database transaction — they are two wallets, each with its own row
// and its own lock, and Postgres gives no single-transaction way to
// update both under separate optimistic-lock retries. The saga's
// compensation is what makes the overall operation correct anyway: a
// failed credit leaves the source debited only as long as it takes
// the compensation step to run, not durably.
type TransferUseCase struct {
	wallets     ports.WalletRepository
	idempotency ports.IdempotencyStore
	debit       ledgerDeps
	credit      ledgerDeps
	logger      *slog.Logger
}

// NewTransferUseCase builds a TransferUseCase. ledger and outbox are
// shared by both legs — there is exactly one ledger and one outbox in
// this service, regardless of how many wallets are involved.
func NewTransferUseCase(wallets ports.WalletRepository, ledger ports.LedgerRepository, outbox events.OutboxWriter, idempotency ports.IdempotencyStore, logger *slog.Logger) *TransferUseCase {
	deps := ledgerDeps{wallets: wallets, ledger: ledger, outbox: outbox, idempotency: idempotency}
	return &TransferUseCase{wallets: wallets, idempotency: idempotency, debit: deps, credit: deps, logger: logger}
}

// Execute transfers amount from fromWalletID to toWalletID.
// idempotencyKey covers the whole transfer, claimed once before the
// saga starts; retrying the same request is a no-op, not a second
// transfer.
func (uc *TransferUseCase) Execute(ctx context.Context, idempotencyKey string, fromWalletID, toWalletID uuid.UUID, amount money.Money) error {
	err := reserveTransferKey(ctx, uc.wallets, uc.idempotency, idempotencyKey)
	if err != nil {
		if errors.Is(err, ports.ErrIdempotencyKeyInUse) {
			uc.logger.InfoContext(ctx, "transfer idempotency key already used; nothing further to do", "idempotency_key", idempotencyKey)
			return nil
		}
		return fmt.Errorf("usecases: transfer: reserve idempotency key: %w", err)
	}

	debitRef := idempotencyKey + ":debit"
	creditRef := idempotencyKey + ":credit"
	reversalRef := idempotencyKey + ":debit:reversal"

	steps := []saga.Step{
		{
			Name: "debit-source",
			Execute: func(ctx context.Context) error {
				_, err := uc.debit.applyChange(ctx, fromWalletID, domain.DirectionDebit, amount, debitRef, "transfer out", "",
					func(w *domain.Wallet, amount money.Money, referenceID string) error {
						return w.Withdraw(amount, referenceID)
					},
				)
				return err
			},
			Compensate: func(ctx context.Context) error {
				_, err := uc.credit.applyChange(ctx, fromWalletID, domain.DirectionCredit, amount, reversalRef, "transfer reversal", "",
					func(w *domain.Wallet, amount money.Money, referenceID string) error {
						return w.Deposit(amount, referenceID)
					},
				)
				return err
			},
		},
		{
			Name: "credit-destination",
			Execute: func(ctx context.Context) error {
				_, err := uc.credit.applyChange(ctx, toWalletID, domain.DirectionCredit, amount, creditRef, "transfer in", "",
					func(w *domain.Wallet, amount money.Money, referenceID string) error {
						return w.Deposit(amount, referenceID)
					},
				)
				return err
			},
			// Nothing to compensate here: if this step itself fails, it
			// never applied anything to toWalletID — only debit-source's
			// compensation (above) needs to run.
		},
	}

	if err := saga.Run(ctx, steps); err != nil {
		uc.logger.ErrorContext(ctx, "transfer saga failed", "idempotency_key", idempotencyKey, "error", err)
		return fmt.Errorf("usecases: transfer: %w", err)
	}
	return nil
}
