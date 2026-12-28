package domain

import (
	"fmt"

	"github.com/ekiametis91/fintech-platform-kit/pkg/money"
	"github.com/google/uuid"
)

// InsufficientFundsError is returned by Wallet.Withdraw. It is a
// structured type, not errors.New, precisely so a caller can
// errors.As it and read Available/Requested — e.g. to show a client
// exactly how far short they are — without parsing an error string.
type InsufficientFundsError struct {
	WalletID  uuid.UUID
	Available money.Money
	Requested money.Money
}

func (e *InsufficientFundsError) Error() string {
	return fmt.Sprintf("domain: wallet %s has %s available, cannot withdraw %s", e.WalletID, e.Available, e.Requested)
}

// InvalidAmountError is returned whenever a caller passes a zero or
// negative amount to Deposit, Withdraw or NewLedgerEntry — every
// money-moving operation in this domain requires a strictly positive
// amount, and Direction is what says which way it moves.
type InvalidAmountError struct {
	Amount money.Money
}

func (e *InvalidAmountError) Error() string {
	return fmt.Sprintf("domain: amount must be positive, got %s", e.Amount)
}
