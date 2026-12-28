package usecases_test

import (
	"context"
	"errors"
	"testing"

	"github.com/ekiametis91/fintech-platform-kit/pkg/events"
	"github.com/ekiametis91/fintech-platform-kit/pkg/money"
	"github.com/ekiametis91/fintech-platform-kit/services/wallet-ledger/internal/adapters/outbound/memory"
	"github.com/ekiametis91/fintech-platform-kit/services/wallet-ledger/internal/application/ports"
	"github.com/ekiametis91/fintech-platform-kit/services/wallet-ledger/internal/application/usecases"
	"github.com/google/uuid"
)

func TestTransferMovesFundsBetweenWallets(t *testing.T) {
	wallets := memory.NewWalletRepository()
	ledger := memory.NewLedgerRepository()
	outbox := events.NewInMemoryOutbox()
	uc := usecases.NewTransferUseCase(wallets, ledger, outbox, memory.NewIdempotencyStore(), discardLogger())

	from := seedWallet(t, wallets, 1000)
	to := seedWallet(t, wallets, 0)

	err := uc.Execute(context.Background(), "transfer-1", from.ID, to.ID, money.FromCents(400, "BRL"))
	if err != nil {
		t.Fatalf("Execute: %v", err)
	}

	gotFrom, err := wallets.FindByID(context.Background(), from.ID)
	if err != nil {
		t.Fatalf("FindByID(from): %v", err)
	}
	gotTo, err := wallets.FindByID(context.Background(), to.ID)
	if err != nil {
		t.Fatalf("FindByID(to): %v", err)
	}

	if gotFrom.Balance.Cents() != 600 {
		t.Fatalf("from.Balance = %d, want 600", gotFrom.Balance.Cents())
	}
	if gotTo.Balance.Cents() != 400 {
		t.Fatalf("to.Balance = %d, want 400", gotTo.Balance.Cents())
	}
}

func TestTransferFailingDestinationCompensatesSourceDebit(t *testing.T) {
	wallets := memory.NewWalletRepository()
	ledger := memory.NewLedgerRepository()
	outbox := events.NewInMemoryOutbox()
	uc := usecases.NewTransferUseCase(wallets, ledger, outbox, memory.NewIdempotencyStore(), discardLogger())

	from := seedWallet(t, wallets, 1000)
	// toID is a random id that was never opened — crediting it fails
	// with ports.ErrWalletNotFound, so the saga must compensate the
	// debit that already happened on `from`.
	toID := uuid.New()

	err := uc.Execute(context.Background(), "transfer-1", from.ID, toID, money.FromCents(400, "BRL"))
	if !errors.Is(err, ports.ErrWalletNotFound) {
		t.Fatalf("Execute error = %v, want it to wrap ports.ErrWalletNotFound", err)
	}

	gotFrom, findErr := wallets.FindByID(context.Background(), from.ID)
	if findErr != nil {
		t.Fatalf("FindByID(from): %v", findErr)
	}
	if gotFrom.Balance.Cents() != 1000 {
		t.Fatalf("from.Balance after a compensated transfer = %d, want 1000 (fully reversed)", gotFrom.Balance.Cents())
	}

	entries, listErr := ledger.ListByWallet(context.Background(), from.ID)
	if listErr != nil {
		t.Fatalf("ListByWallet: %v", listErr)
	}
	if len(entries) != 2 {
		t.Fatalf("got %d ledger entries on the source wallet, want 2 (the debit, and its reversal) — a saga compensation must never edit or delete the original entry", len(entries))
	}
}

func TestTransferSameIdempotencyKeyIsANoopSecondTime(t *testing.T) {
	wallets := memory.NewWalletRepository()
	ledger := memory.NewLedgerRepository()
	outbox := events.NewInMemoryOutbox()
	uc := usecases.NewTransferUseCase(wallets, ledger, outbox, memory.NewIdempotencyStore(), discardLogger())

	from := seedWallet(t, wallets, 1000)
	to := seedWallet(t, wallets, 0)

	if err := uc.Execute(context.Background(), "transfer-1", from.ID, to.ID, money.FromCents(400, "BRL")); err != nil {
		t.Fatalf("first Execute: %v", err)
	}
	if err := uc.Execute(context.Background(), "transfer-1", from.ID, to.ID, money.FromCents(400, "BRL")); err != nil {
		t.Fatalf("second Execute: %v", err)
	}

	gotFrom, err := wallets.FindByID(context.Background(), from.ID)
	if err != nil {
		t.Fatalf("FindByID(from): %v", err)
	}
	if gotFrom.Balance.Cents() != 600 {
		t.Fatalf("from.Balance after a repeated transfer = %d, want 600 (not 200)", gotFrom.Balance.Cents())
	}
}
