package ports

import (
	"context"
	"time"

	"github.com/google/uuid"
)

// TransactionView is one row of the CQRS read model — a denormalized,
// query-optimized shape, deliberately not domain.LedgerEntry: the read
// side is allowed to diverge from the write side's shape as its query
// needs grow (e.g. adding a free-text Description search field) without
// that change ever touching the domain or the write-side schema.
type TransactionView struct {
	// EntryID identifies one transaction in the read model. It is the
	// outbox event's own ID (see internal/projector), not
	// domain.LedgerEntry.ID — the domain records "a deposit happened"
	// as an event before the application layer ever constructs the
	// LedgerEntry row that event leads to, so the two never share one
	// generated ID. Using the event's ID here is what keeps
	// Elasticsearch's Index idempotent on redelivery (ADR 0008).
	EntryID     uuid.UUID
	WalletID    uuid.UUID
	OwnerID     string
	Direction   string
	AmountCents int64
	Currency    string
	ReferenceID string
	Description string
	OccurredAt  time.Time
}

// TransactionSearchFilter narrows Search. Zero-value fields are
// ignored — WalletID is normally required, the rest are optional
// refinements.
type TransactionSearchFilter struct {
	WalletID    uuid.UUID
	Direction   string
	ReferenceID string
	Limit       int
}

// TransactionSearchRepository is this service's CQRS read port: a
// store a projector keeps up to date, asynchronously, from the same
// domain events the write side recorded — see internal/projector and
// ADR 0008. It is eventually consistent by construction: Search can
// legitimately return stale or (briefly) missing results right after a
// Deposit/Withdraw commits, and no caller of this interface should
// assume otherwise. A caller that needs the current, authoritative
// balance reads LedgerRepository or Wallet.Balance instead — never
// this port.
type TransactionSearchRepository interface {
	Index(ctx context.Context, view TransactionView) error
	Search(ctx context.Context, filter TransactionSearchFilter) ([]TransactionView, error)
}
