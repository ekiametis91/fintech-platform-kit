package usecases_test

import (
	"context"
	"io"
	"log/slog"
	"testing"

	"github.com/ekiametis91/fintech-platform-kit/pkg/events"
	"github.com/ekiametis91/fintech-platform-kit/pkg/money"
	"github.com/ekiametis91/fintech-platform-kit/services/wallet-ledger/internal/adapters/outbound/memory"
	"github.com/ekiametis91/fintech-platform-kit/services/wallet-ledger/internal/application/usecases"
	"github.com/ekiametis91/fintech-platform-kit/services/wallet-ledger/internal/domain"
)

func discardLogger() *slog.Logger {
	return slog.New(slog.NewTextHandler(io.Discard, nil))
}

type depositFixture struct {
	wallets *memory.WalletRepository
	ledger  *memory.LedgerRepository
	outbox  *events.InMemoryOutbox
	uc      *usecases.DepositUseCase
}

func newDepositFixture() depositFixture {
	wallets := memory.NewWalletRepository()
	ledger := memory.NewLedgerRepository()
	outbox := events.NewInMemoryOutbox()
	idempotency := memory.NewIdempotencyStore()
	return depositFixture{
		wallets: wallets,
		ledger:  ledger,
		outbox:  outbox,
		uc:      usecases.NewDepositUseCase(wallets, ledger, outbox, idempotency, discardLogger()),
	}
}

func TestDepositCreditsWalletAndWritesLedgerAndOutbox(t *testing.T) {
	f := newDepositFixture()
	wallet := domain.NewWallet("owner-1", "BRL")
	if err := f.wallets.Save(context.Background(), nil, wallet); err != nil {
		t.Fatalf("seed wallet: %v", err)
	}

	got, err := f.uc.Execute(context.Background(), "key-1", wallet.ID, money.FromCents(1000, "BRL"))
	if err != nil {
		t.Fatalf("Execute: %v", err)
	}
	if got.Balance.Cents() != 1000 {
		t.Fatalf("Balance = %d, want 1000", got.Balance.Cents())
	}

	entries, err := f.ledger.ListByWallet(context.Background(), wallet.ID)
	if err != nil {
		t.Fatalf("ListByWallet: %v", err)
	}
	if len(entries) != 1 || entries[0].Direction != domain.DirectionCredit || entries[0].Amount.Cents() != 1000 {
		t.Fatalf("got ledger entries %+v, want one 1000-cent credit", entries)
	}

	pending, err := f.outbox.FetchUnpublished(context.Background(), 0)
	if err != nil {
		t.Fatalf("FetchUnpublished: %v", err)
	}
	if len(pending) != 1 || pending[0].Type != "FundsDeposited" {
		t.Fatalf("got outbox events %+v, want one FundsDeposited", pending)
	}
}

func TestDepositSameIdempotencyKeyIsANoopSecondTime(t *testing.T) {
	f := newDepositFixture()
	wallet := domain.NewWallet("owner-1", "BRL")
	if err := f.wallets.Save(context.Background(), nil, wallet); err != nil {
		t.Fatalf("seed wallet: %v", err)
	}

	if _, err := f.uc.Execute(context.Background(), "key-1", wallet.ID, money.FromCents(1000, "BRL")); err != nil {
		t.Fatalf("first Execute: %v", err)
	}
	got, err := f.uc.Execute(context.Background(), "key-1", wallet.ID, money.FromCents(1000, "BRL"))
	if err != nil {
		t.Fatalf("second Execute: %v", err)
	}

	if got.Balance.Cents() != 1000 {
		t.Fatalf("Balance after repeated deposit = %d, want 1000 (not 2000)", got.Balance.Cents())
	}

	entries, err := f.ledger.ListByWallet(context.Background(), wallet.ID)
	if err != nil {
		t.Fatalf("ListByWallet: %v", err)
	}
	if len(entries) != 1 {
		t.Fatalf("got %d ledger entries after a repeated idempotency key, want exactly 1", len(entries))
	}
}

func TestDepositRejectsZeroAmount(t *testing.T) {
	f := newDepositFixture()
	wallet := domain.NewWallet("owner-1", "BRL")
	if err := f.wallets.Save(context.Background(), nil, wallet); err != nil {
		t.Fatalf("seed wallet: %v", err)
	}

	_, err := f.uc.Execute(context.Background(), "key-1", wallet.ID, money.FromCents(0, "BRL"))
	if err == nil {
		t.Fatal("Execute with zero amount: got nil error, want InvalidAmountError")
	}
}
