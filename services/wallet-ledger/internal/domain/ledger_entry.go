package domain

import (
	"time"

	"github.com/ekiametis91/fintech-platform-kit/pkg/money"
	"github.com/google/uuid"
)

// Direction is which way a LedgerEntry moves money, relative to the
// wallet it belongs to.
type Direction string

const (
	DirectionCredit Direction = "credit"
	DirectionDebit  Direction = "debit"
)

// LedgerEntry is one append-only row of the double-entry ledger — the
// source of truth a Wallet's cached Balance is derived from and
// reconciled against (see internal/reconcile). An entry is never
// updated or deleted once written; reversing one means appending a new
// entry in the opposite Direction with the same ReferenceID family —
// see pkg/saga's compensation in TransferUseCase and ADR 0009.
type LedgerEntry struct {
	ID          uuid.UUID
	WalletID    uuid.UUID
	Direction   Direction
	Amount      money.Money
	ReferenceID string
	Description string
	CreatedAt   time.Time
}

// NewLedgerEntry builds a LedgerEntry. amount must be positive — a
// debit is still recorded with a positive Amount and DirectionDebit,
// never as a negative credit, so "how much moved" and "which way" are
// never conflated into one signed number.
func NewLedgerEntry(walletID uuid.UUID, direction Direction, amount money.Money, referenceID, description string) (*LedgerEntry, error) {
	if amount.IsNegative() || amount.IsZero() {
		return nil, &InvalidAmountError{Amount: amount}
	}
	return &LedgerEntry{
		ID:          uuid.New(),
		WalletID:    walletID,
		Direction:   direction,
		Amount:      amount,
		ReferenceID: referenceID,
		Description: description,
		CreatedAt:   time.Now().UTC(),
	}, nil
}

// SignedCents returns Amount in cents, positive for a credit and
// negative for a debit — the one place this package turns
// Direction+Amount into the single signed number a SUM() reconciliation
// query needs.
func (e LedgerEntry) SignedCents() int64 {
	if e.Direction == DirectionDebit {
		return -e.Amount.Cents()
	}
	return e.Amount.Cents()
}
