package ports

import (
	"context"

	"github.com/ekiametis91/fintech-platform-kit/pkg/money"
	"github.com/ekiametis91/fintech-platform-kit/services/wallet-ledger/internal/domain"
	"github.com/google/uuid"
)

// LedgerRepository appends to, and reads, the append-only ledger — the
// source of truth internal/reconcile checks every Wallet's cached
// Balance against.
type LedgerRepository interface {
	// Append writes entry. It never updates or deletes an existing row
	// — a correction is a new entry in the opposite Direction (see
	// domain.LedgerEntry's doc comment and ADR 0009).
	Append(ctx context.Context, tx any, entry *domain.LedgerEntry) error
	ListByWallet(ctx context.Context, walletID uuid.UUID) ([]domain.LedgerEntry, error)
	// SumByWallet returns the signed sum of every entry for walletID —
	// what the wallet's Balance should equal if the cache is correct.
	// A wallet with no entries yet returns a zero Money in currency.
	SumByWallet(ctx context.Context, walletID uuid.UUID, currency money.Currency) (money.Money, error)
}
