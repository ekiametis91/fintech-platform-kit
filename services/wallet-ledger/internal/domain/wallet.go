// Package domain is wallet-ledger's aggregate: a Wallet whose Balance is
// a cache, never the source of truth, and a LedgerEntry, which is. Every
// balance change goes through a Wallet method (Deposit/Withdraw), which
// both updates the cache and records the domain event a caller turns
// into both an outbox envelope and a LedgerEntry — see
// internal/application/usecases for where those two writes happen
// together, in one transaction.
package domain

import (
	"time"

	"github.com/ekiametis91/fintech-platform-kit/pkg/money"
	"github.com/google/uuid"
)

// Wallet is one owner's balance in one currency. Version exists purely
// for optimistic concurrency: a repository's Save compares it against
// the row it is about to overwrite and fails the whole operation if
// another transaction updated the wallet in between — see ADR 0007 for
// why this aggregate uses optimistic locking rather than the Redis
// pessimistic lock example-orders uses for its idempotency key.
type Wallet struct {
	ID        uuid.UUID
	OwnerID   string
	Balance   money.Money
	Version   int64
	CreatedAt time.Time

	events []DomainEvent
}

// NewWallet opens a new wallet for ownerID with a zero balance in
// currency. Version starts at 0; a repository's first Save is an
// insert, which has no prior version to compare against.
func NewWallet(ownerID string, currency money.Currency) *Wallet {
	w := &Wallet{
		ID:        uuid.New(),
		OwnerID:   ownerID,
		Balance:   money.FromCents(0, currency),
		Version:   0,
		CreatedAt: time.Now().UTC(),
	}
	w.recordEvent(WalletOpened{WalletID: w.ID, OwnerID: ownerID, Currency: string(currency), OccurredAt: w.CreatedAt})
	return w
}

// Events returns every domain event recorded since the last
// ClearEvents call.
func (w *Wallet) Events() []DomainEvent { return w.events }

// ClearEvents discards every recorded event — call once they have been
// durably handed to the outbox in the same transaction as Save.
func (w *Wallet) ClearEvents() { w.events = nil }

func (w *Wallet) recordEvent(e DomainEvent) { w.events = append(w.events, e) }

// Snapshot returns a copy of w with no recorded events. Events are a
// transient, in-process signal for "what just happened" — not a
// persisted column — so a repository adapter that stores or returns a
// whole Wallet value (as the in-memory adapter does; a SQL adapter's
// FindByID never populates events in the first place, since it builds
// a Wallet from column values alone) should store/return Snapshot(),
// never w itself, or an uncommitted caller's pending events would leak
// into what "loading this wallet fresh" is supposed to mean.
func (w *Wallet) Snapshot() *Wallet {
	cp := *w
	cp.events = nil
	return &cp
}

// Deposit credits amount to the wallet's cached Balance, bumps Version,
// and records a FundsDeposited event. It never touches the ledger —
// appending the LedgerEntry that makes this change real is the use
// case's job (internal/application/usecases.DepositUseCase), in the
// same transaction as the Save this Deposit call is about to need.
func (w *Wallet) Deposit(amount money.Money, referenceID string) error {
	if amount.IsNegative() || amount.IsZero() {
		return &InvalidAmountError{Amount: amount}
	}

	newBalance, err := w.Balance.Add(amount)
	if err != nil {
		return err
	}

	w.Balance = newBalance
	w.Version++
	w.recordEvent(FundsDeposited{
		WalletID:    w.ID,
		OwnerID:     w.OwnerID,
		Amount:      amount.Cents(),
		Currency:    string(amount.Currency()),
		ReferenceID: referenceID,
		OccurredAt:  time.Now().UTC(),
	})
	return nil
}

// Withdraw debits amount from the wallet's cached Balance, same
// bookkeeping as Deposit, but first refuses to go negative:
// *InsufficientFundsError carries the shortfall so a caller — a use
// case, an HTTP handler — can report it without recomputing anything.
func (w *Wallet) Withdraw(amount money.Money, referenceID string) error {
	if amount.IsNegative() || amount.IsZero() {
		return &InvalidAmountError{Amount: amount}
	}

	newBalance, err := w.Balance.Sub(amount)
	if err != nil {
		return err
	}
	if newBalance.IsNegative() {
		return &InsufficientFundsError{WalletID: w.ID, Available: w.Balance, Requested: amount}
	}

	w.Balance = newBalance
	w.Version++
	w.recordEvent(FundsWithdrawn{
		WalletID:    w.ID,
		OwnerID:     w.OwnerID,
		Amount:      amount.Cents(),
		Currency:    string(amount.Currency()),
		ReferenceID: referenceID,
		OccurredAt:  time.Now().UTC(),
	})
	return nil
}
