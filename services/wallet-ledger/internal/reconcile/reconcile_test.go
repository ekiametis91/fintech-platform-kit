package reconcile_test

import (
	"context"
	"io"
	"log/slog"
	"testing"

	"github.com/ekiametis91/fintech-platform-kit/pkg/money"
	"github.com/ekiametis91/fintech-platform-kit/services/wallet-ledger/internal/adapters/outbound/memory"
	"github.com/ekiametis91/fintech-platform-kit/services/wallet-ledger/internal/domain"
	"github.com/ekiametis91/fintech-platform-kit/services/wallet-ledger/internal/reconcile"
)

func discardLogger() *slog.Logger {
	return slog.New(slog.NewTextHandler(io.Discard, nil))
}

func TestReconcilerFindsNothingWhenBalanceMatchesLedger(t *testing.T) {
	wallets := memory.NewWalletRepository()
	ledger := memory.NewLedgerRepository()

	wallet := domain.NewWallet("owner-1", "BRL")
	if err := wallets.Save(context.Background(), nil, wallet); err != nil {
		t.Fatalf("open wallet: %v", err)
	}
	if err := wallet.Deposit(money.FromCents(1000, "BRL"), "ref-1"); err != nil {
		t.Fatalf("Deposit: %v", err)
	}
	if err := wallets.Save(context.Background(), nil, wallet); err != nil {
		t.Fatalf("fund wallet: %v", err)
	}
	entry, err := domain.NewLedgerEntry(wallet.ID, domain.DirectionCredit, money.FromCents(1000, "BRL"), "ref-1", "deposit")
	if err != nil {
		t.Fatalf("NewLedgerEntry: %v", err)
	}
	if err := ledger.Append(context.Background(), nil, entry); err != nil {
		t.Fatalf("Append: %v", err)
	}

	r := reconcile.New(wallets, ledger, discardLogger())
	discrepancies, err := r.Run(context.Background())
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if len(discrepancies) != 0 {
		t.Fatalf("got %d discrepancies, want 0: %+v", len(discrepancies), discrepancies)
	}
}

func TestReconcilerDetectsDriftBetweenCacheAndLedger(t *testing.T) {
	wallets := memory.NewWalletRepository()
	ledger := memory.NewLedgerRepository()

	wallet := domain.NewWallet("owner-1", "BRL")
	if err := wallets.Save(context.Background(), nil, wallet); err != nil {
		t.Fatalf("open wallet: %v", err)
	}
	if err := wallet.Deposit(money.FromCents(1000, "BRL"), "ref-1"); err != nil {
		t.Fatalf("Deposit: %v", err)
	}
	if err := wallets.Save(context.Background(), nil, wallet); err != nil {
		t.Fatalf("fund wallet: %v", err)
	}

	// Deliberately append a ledger entry without updating the
	// wallet's cached Balance — exactly the kind of drift a crash
	// between the two writes (if they ever ran outside one
	// transaction) would leave behind.
	entry, err := domain.NewLedgerEntry(wallet.ID, domain.DirectionCredit, money.FromCents(1000, "BRL"), "ref-1", "deposit")
	if err != nil {
		t.Fatalf("NewLedgerEntry: %v", err)
	}
	if err := ledger.Append(context.Background(), nil, entry); err != nil {
		t.Fatalf("Append entry 1: %v", err)
	}
	extra, err := domain.NewLedgerEntry(wallet.ID, domain.DirectionCredit, money.FromCents(500, "BRL"), "ref-2", "untracked deposit")
	if err != nil {
		t.Fatalf("NewLedgerEntry: %v", err)
	}
	if err := ledger.Append(context.Background(), nil, extra); err != nil {
		t.Fatalf("Append entry 2: %v", err)
	}

	r := reconcile.New(wallets, ledger, discardLogger())
	discrepancies, err := r.Run(context.Background())
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if len(discrepancies) != 1 {
		t.Fatalf("got %d discrepancies, want 1: %+v", len(discrepancies), discrepancies)
	}
	d := discrepancies[0]
	if d.WalletID != wallet.ID || d.CachedCents != 1000 || d.LedgerSumCent != 1500 {
		t.Fatalf("got %+v, want CachedCents=1000 LedgerSumCent=1500", d)
	}
}

func TestReconcilerHandlesMultipleWalletsIndependently(t *testing.T) {
	wallets := memory.NewWalletRepository()
	ledger := memory.NewLedgerRepository()

	clean := domain.NewWallet("owner-1", "BRL")
	if err := wallets.Save(context.Background(), nil, clean); err != nil {
		t.Fatalf("open clean wallet: %v", err)
	}

	drifted := domain.NewWallet("owner-2", "BRL")
	if err := wallets.Save(context.Background(), nil, drifted); err != nil {
		t.Fatalf("open drifted wallet: %v", err)
	}
	entry, err := domain.NewLedgerEntry(drifted.ID, domain.DirectionCredit, money.FromCents(200, "BRL"), "ref-1", "untracked")
	if err != nil {
		t.Fatalf("NewLedgerEntry: %v", err)
	}
	if err := ledger.Append(context.Background(), nil, entry); err != nil {
		t.Fatalf("Append: %v", err)
	}

	r := reconcile.New(wallets, ledger, discardLogger())
	discrepancies, err := r.Run(context.Background())
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if len(discrepancies) != 1 || discrepancies[0].WalletID != drifted.ID {
		t.Fatalf("got %+v, want exactly one discrepancy for the drifted wallet", discrepancies)
	}
}
