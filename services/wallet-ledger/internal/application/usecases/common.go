// Package usecases holds wallet-ledger's application logic: Deposit,
// Withdraw, Transfer (via pkg/saga) and the read use cases. Every
// balance-changing use case shares one small piece of plumbing —
// ledgerDeps.applyChange, below — so the optimistic-lock retry loop,
// the idempotency reservation, the ledger append and the outbox write
// are written and tested once, not three times with three chances to
// drift apart.
package usecases

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/ekiametis91/fintech-platform-kit/pkg/events"
	"github.com/ekiametis91/fintech-platform-kit/pkg/money"
	"github.com/ekiametis91/fintech-platform-kit/services/wallet-ledger/internal/application/ports"
	"github.com/ekiametis91/fintech-platform-kit/services/wallet-ledger/internal/domain"
	"github.com/google/uuid"
)

// maxOptimisticLockRetries bounds how many times applyChange reloads
// and retries a change after losing an optimistic-lock race. It is
// not configurable per call: every use case in this service accepts
// the same small, fixed retry budget, so "how many times do we retry"
// is answered in exactly one place.
const maxOptimisticLockRetries = 3

// ledgerDeps bundles the repositories every ledger-mutating use case
// needs. Deposit, Withdraw and Transfer each embed one.
type ledgerDeps struct {
	wallets     ports.WalletRepository
	ledger      ports.LedgerRepository
	outbox      events.OutboxWriter
	idempotency ports.IdempotencyStore
}

// mutation is a domain.Wallet method shape: Deposit or Withdraw, both
// (amount money.Money, referenceID string) error.
type mutation func(w *domain.Wallet, amount money.Money, referenceID string) error

// applyChange loads walletID, applies mutate to it, saves it, appends
// one LedgerEntry in direction, and writes the wallet's recorded
// domain events to the outbox — all inside one transaction.
//
// If idempotencyOp is non-empty, the very first thing that transaction
// does is Reserve(idempotencyOp, referenceID): a caller that sees
// ports.ErrIdempotencyKeyInUse come back from applyChange should treat
// the whole operation as already applied by an earlier, successful
// call, not as a failure — see DepositUseCase and WithdrawUseCase. An
// empty idempotencyOp skips the reservation entirely; Transfer's two
// internal steps pass empty, because the transfer as a whole already
// reserved one key before the saga started (see TransferUseCase).
//
// If Save reports a *ports.OptimisticLockError — another transaction
// won the race — the whole attempt, reservation included, rolls back
// and is retried from a fresh FindByID, up to maxOptimisticLockRetries
// times (retrying the reservation is safe precisely because the
// losing attempt's transaction, and therefore its Reserve insert,
// never committed). A business-rule error from mutate (e.g.
// *domain.InsufficientFundsError) is returned immediately, never
// retried — retrying a rejected withdrawal would just reject it again.
func (d ledgerDeps) applyChange(
	ctx context.Context,
	walletID uuid.UUID,
	direction domain.Direction,
	amount money.Money,
	referenceID, description, idempotencyOp string,
	mutate mutation,
) (*domain.Wallet, error) {
	var result *domain.Wallet
	var lastErr error

	for attempt := 0; attempt < maxOptimisticLockRetries; attempt++ {
		err := d.wallets.WithTransaction(ctx, func(ctx context.Context, tx any) error {
			if idempotencyOp != "" {
				if err := d.idempotency.Reserve(ctx, tx, idempotencyOp, referenceID); err != nil {
					return err
				}
			}

			wallet, err := d.wallets.FindByID(ctx, walletID)
			if err != nil {
				return err
			}

			if err := mutate(wallet, amount, referenceID); err != nil {
				return err
			}

			if err := d.wallets.Save(ctx, tx, wallet); err != nil {
				return err
			}

			entry, err := domain.NewLedgerEntry(wallet.ID, direction, amount, referenceID, description)
			if err != nil {
				return err
			}
			if err := d.ledger.Append(ctx, tx, entry); err != nil {
				return err
			}

			envelopes, err := toEnvelopes(wallet)
			if err != nil {
				return err
			}
			wallet.ClearEvents()
			for _, envelope := range envelopes {
				if err := d.outbox.Write(ctx, tx, envelope); err != nil {
					return err
				}
			}

			result = wallet
			return nil
		})
		if err == nil {
			return result, nil
		}
		lastErr = err

		var lockErr *ports.OptimisticLockError
		if errors.As(err, &lockErr) {
			continue
		}
		return nil, err
	}
	return nil, fmt.Errorf("usecases: gave up after %d optimistic-lock retries: %w", maxOptimisticLockRetries, lastErr)
}

// toEnvelopes mirrors example-orders' own toEnvelopes: the domain
// records what happened, this application-layer function is where
// that becomes JSON wrapped in an events.Envelope — the domain itself
// never imports encoding/json.
func toEnvelopes(wallet *domain.Wallet) ([]events.Envelope, error) {
	domainEvents := wallet.Events()
	envelopes := make([]events.Envelope, 0, len(domainEvents))
	for _, event := range domainEvents {
		payload, err := json.Marshal(event)
		if err != nil {
			return nil, fmt.Errorf("usecases: marshal %s: %w", event.EventType(), err)
		}
		envelopes = append(envelopes, events.NewEnvelope(event.EventType(), payload, "Wallet", wallet.ID.String()))
	}
	return envelopes, nil
}

// reserveTransferKey claims idempotencyKey for a whole transfer, once,
// before TransferUseCase starts its saga. Its own transaction is
// independent of the saga's two steps: either it commits a fresh
// claim (and the saga proceeds) or it reports the transfer as already
// claimed (and TransferUseCase treats the transfer as already done).
func reserveTransferKey(ctx context.Context, wallets ports.WalletRepository, idempotency ports.IdempotencyStore, idempotencyKey string) error {
	return wallets.WithTransaction(ctx, func(ctx context.Context, tx any) error {
		return idempotency.Reserve(ctx, tx, "transfer", idempotencyKey)
	})
}
