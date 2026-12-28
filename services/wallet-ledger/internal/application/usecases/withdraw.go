package usecases

import (
	"context"
	"errors"
	"fmt"
	"log/slog"

	"github.com/ekiametis91/fintech-platform-kit/pkg/events"
	"github.com/ekiametis91/fintech-platform-kit/pkg/money"
	"github.com/ekiametis91/fintech-platform-kit/pkg/resilience"
	"github.com/ekiametis91/fintech-platform-kit/services/wallet-ledger/internal/application/ports"
	"github.com/ekiametis91/fintech-platform-kit/services/wallet-ledger/internal/domain"
	"github.com/google/uuid"
)

// FraudCheckDeniedError is returned when ports.FraudCheck.Approve
// reports a withdrawal should not proceed — a business-rule rejection,
// never retried and never mistaken for the transient failures
// resilience.Do and the breaker already absorbed before this error is
// even possible.
type FraudCheckDeniedError struct {
	WalletID uuid.UUID
}

func (e *FraudCheckDeniedError) Error() string {
	return "usecases: fraud check denied withdrawal for wallet " + e.WalletID.String()
}

// WithdrawUseCase debits a wallet, after confirming with an external
// ports.FraudCheck that the withdrawal should proceed. The fraud
// check call is wrapped first in resilience.Do (a transient failure —
// a timeout, a dropped connection — is retried with backoff) and that
// retried call is itself run through a resilience.Breaker (so once
// the fraud service is reliably failing, this service stops hammering
// it and fails fast instead) — the same two-primitive pattern
// example-orders uses for its payment gateway, applied here to a
// different external dependency.
type WithdrawUseCase struct {
	deps        ledgerDeps
	fraudCheck  ports.FraudCheck
	breaker     *resilience.Breaker[bool]
	retryConfig resilience.RetryConfig
	logger      *slog.Logger
}

// NewWithdrawUseCase builds a WithdrawUseCase. breaker is shared
// across every call (it tracks state across calls, by design);
// passing retryConfig lets a test shrink the backoff instead of
// waiting out resilience.DefaultRetryConfig's real delays.
func NewWithdrawUseCase(
	wallets ports.WalletRepository,
	ledger ports.LedgerRepository,
	outbox events.OutboxWriter,
	idempotency ports.IdempotencyStore,
	fraudCheck ports.FraudCheck,
	breaker *resilience.Breaker[bool],
	retryConfig resilience.RetryConfig,
	logger *slog.Logger,
) *WithdrawUseCase {
	return &WithdrawUseCase{
		deps:        ledgerDeps{wallets: wallets, ledger: ledger, outbox: outbox, idempotency: idempotency},
		fraudCheck:  fraudCheck,
		breaker:     breaker,
		retryConfig: retryConfig,
		logger:      logger,
	}
}

// Execute debits amount from walletID, after the fraud check above
// approves it.
func (uc *WithdrawUseCase) Execute(ctx context.Context, idempotencyKey string, walletID uuid.UUID, amount money.Money) (*domain.Wallet, error) {
	approved, err := uc.checkFraud(ctx, walletID, amount)
	if err != nil {
		uc.logger.ErrorContext(ctx, "fraud check failed", "wallet_id", walletID, "error", err)
		return nil, fmt.Errorf("usecases: fraud check: %w", err)
	}
	if !approved {
		return nil, &FraudCheckDeniedError{WalletID: walletID}
	}

	wallet, err := uc.deps.applyChange(ctx, walletID, domain.DirectionDebit, amount, idempotencyKey, "withdrawal", "withdraw",
		func(w *domain.Wallet, amount money.Money, referenceID string) error {
			return w.Withdraw(amount, referenceID)
		},
	)
	if err == nil {
		return wallet, nil
	}

	if errors.Is(err, ports.ErrIdempotencyKeyInUse) {
		uc.logger.InfoContext(ctx, "withdraw idempotency key already used; returning current state", "idempotency_key", idempotencyKey)
		return uc.deps.wallets.FindByID(ctx, walletID)
	}

	return nil, fmt.Errorf("usecases: withdraw: %w", err)
}

func (uc *WithdrawUseCase) checkFraud(ctx context.Context, walletID uuid.UUID, amount money.Money) (bool, error) {
	return uc.breaker.Execute(ctx, func(ctx context.Context) (bool, error) {
		var approved bool
		err := resilience.Do(ctx, uc.retryConfig, func(ctx context.Context) error {
			var err error
			approved, err = uc.fraudCheck.Approve(ctx, walletID, amount)
			return err
		})
		return approved, err
	})
}
