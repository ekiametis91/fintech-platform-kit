package domain

import (
	"time"

	"github.com/google/uuid"
)

// DomainEvent is this service's own copy of the same small convention
// example-orders uses: the domain records what happened; the
// application layer (never the domain) turns a DomainEvent into an
// events.Envelope for the outbox. See
// services/example-orders/internal/domain/events.go for the sibling
// definition — kept duplicated rather than factored into a shared
// package, since the two have nothing to actually share beyond this
// one-method shape (a shared package here would be coupling for its
// own sake, not reuse).
type DomainEvent interface {
	EventType() string
}

// WalletOpened is recorded once, by NewWallet.
type WalletOpened struct {
	WalletID   uuid.UUID `json:"wallet_id"`
	OwnerID    string    `json:"owner_id"`
	Currency   string    `json:"currency"`
	OccurredAt time.Time `json:"occurred_at"`
}

func (WalletOpened) EventType() string { return "WalletOpened" }

// FundsDeposited is recorded by Wallet.Deposit. It carries OwnerID —
// not strictly needed to replay the balance change itself, but needed
// by internal/projector to build a ports.TransactionView without a
// second lookup back to the write side, which would reintroduce the
// very coupling CQRS is meant to avoid.
type FundsDeposited struct {
	WalletID    uuid.UUID `json:"wallet_id"`
	OwnerID     string    `json:"owner_id"`
	Amount      int64     `json:"amount_cents"`
	Currency    string    `json:"currency"`
	ReferenceID string    `json:"reference_id"`
	OccurredAt  time.Time `json:"occurred_at"`
}

func (FundsDeposited) EventType() string { return "FundsDeposited" }

// FundsWithdrawn is recorded by Wallet.Withdraw. Same OwnerID
// rationale as FundsDeposited above.
type FundsWithdrawn struct {
	WalletID    uuid.UUID `json:"wallet_id"`
	OwnerID     string    `json:"owner_id"`
	Amount      int64     `json:"amount_cents"`
	Currency    string    `json:"currency"`
	ReferenceID string    `json:"reference_id"`
	OccurredAt  time.Time `json:"occurred_at"`
}

func (FundsWithdrawn) EventType() string { return "FundsWithdrawn" }
