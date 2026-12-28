// Package reconcile is the job that checks this service's one
// invariant that spans two tables: every wallet's cached Balance
// column must equal the signed sum of its own ledger_entries rows.
// The ledger is the source of truth (ADR 0007); the wallet's Balance
// is a read-optimization over it, kept in sync by every
// Deposit/Withdraw/Transfer leg writing both in one transaction — but
// "kept in sync by careful code" is exactly the kind of invariant
// worth checking independently, on a schedule, rather than trusting
// forever.
package reconcile

import (
	"context"
	"fmt"
	"log/slog"

	"github.com/ekiametis91/fintech-platform-kit/services/wallet-ledger/internal/application/ports"
	"github.com/google/uuid"
)

// Discrepancy is one wallet whose cached Balance does not match its
// ledger's sum.
type Discrepancy struct {
	WalletID      uuid.UUID
	CachedCents   int64
	LedgerSumCent int64
}

// Reconciler compares every wallet's cached Balance against
// LedgerRepository.SumByWallet.
type Reconciler struct {
	wallets ports.WalletRepository
	ledger  ports.LedgerRepository
	logger  *slog.Logger
}

// New builds a Reconciler.
func New(wallets ports.WalletRepository, ledger ports.LedgerRepository, logger *slog.Logger) *Reconciler {
	return &Reconciler{wallets: wallets, ledger: ledger, logger: logger}
}

// Run checks every wallet and returns every Discrepancy found. It
// never writes anything — reconciliation here is detection, not
// silent self-healing: a mismatch means either a bug or an
// interrupted operation worth a human looking at, not something to
// paper over by quietly overwriting one column with the other.
func (r *Reconciler) Run(ctx context.Context) ([]Discrepancy, error) {
	wallets, err := r.wallets.ListAll(ctx)
	if err != nil {
		return nil, fmt.Errorf("reconcile: list wallets: %w", err)
	}

	var discrepancies []Discrepancy
	for _, wallet := range wallets {
		sum, err := r.ledger.SumByWallet(ctx, wallet.ID, wallet.Balance.Currency())
		if err != nil {
			return nil, fmt.Errorf("reconcile: sum ledger for wallet %s: %w", wallet.ID, err)
		}

		cmp, err := sum.Cmp(wallet.Balance)
		if err != nil {
			return nil, fmt.Errorf("reconcile: compare wallet %s: %w", wallet.ID, err)
		}
		if cmp == 0 {
			continue
		}

		d := Discrepancy{WalletID: wallet.ID, CachedCents: wallet.Balance.Cents(), LedgerSumCent: sum.Cents()}
		r.logger.ErrorContext(ctx, "balance mismatch between wallet cache and ledger",
			"wallet_id", wallet.ID, "cached_cents", d.CachedCents, "ledger_sum_cents", d.LedgerSumCent)
		discrepancies = append(discrepancies, d)
	}
	return discrepancies, nil
}
