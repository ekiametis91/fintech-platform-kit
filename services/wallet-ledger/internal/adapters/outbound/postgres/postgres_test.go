package postgres_test

import (
	"context"
	"errors"
	"os"
	"testing"

	"github.com/ekiametis91/fintech-platform-kit/pkg/money"
	"github.com/ekiametis91/fintech-platform-kit/services/wallet-ledger/internal/adapters/outbound/postgres"
	"github.com/ekiametis91/fintech-platform-kit/services/wallet-ledger/internal/application/ports"
	"github.com/ekiametis91/fintech-platform-kit/services/wallet-ledger/internal/domain"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Real integration tests against a real Postgres, same opt-in
// convention as example-orders' postgres_test.go: they only run when
// TEST_DATABASE_URL is set.
func testPool(t *testing.T) *pgxpool.Pool {
	t.Helper()
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("TEST_DATABASE_URL not set; skipping Postgres integration test")
	}

	pool, err := pgxpool.New(context.Background(), dsn)
	if err != nil {
		t.Fatalf("connect: %v", err)
	}
	t.Cleanup(pool.Close)

	if _, err := pool.Exec(context.Background(), `TRUNCATE wallets, ledger_entries, idempotency_keys, outbox_events, inbox_processed`); err != nil {
		t.Fatalf("reset tables: %v", err)
	}
	return pool
}

func TestWalletRepositorySaveInsertThenUpdate(t *testing.T) {
	pool := testPool(t)
	repo := postgres.NewWalletRepository(pool)

	wallet := domain.NewWallet("owner-1", "BRL")
	if err := inTx(t, pool, func(tx any) error { return repo.Save(context.Background(), tx, wallet) }); err != nil {
		t.Fatalf("insert: %v", err)
	}

	if err := wallet.Deposit(money.FromCents(1000, "BRL"), "ref-1"); err != nil {
		t.Fatalf("Deposit: %v", err)
	}
	if err := inTx(t, pool, func(tx any) error { return repo.Save(context.Background(), tx, wallet) }); err != nil {
		t.Fatalf("update: %v", err)
	}

	found, err := repo.FindByID(context.Background(), wallet.ID)
	if err != nil {
		t.Fatalf("FindByID: %v", err)
	}
	if found.Balance.Cents() != 1000 || found.Version != 1 {
		t.Fatalf("got Balance=%d Version=%d, want 1000/1", found.Balance.Cents(), found.Version)
	}
}

func TestWalletRepositoryFindByIDNotFound(t *testing.T) {
	pool := testPool(t)
	repo := postgres.NewWalletRepository(pool)

	_, err := repo.FindByID(context.Background(), uuid.New())
	if !errors.Is(err, ports.ErrWalletNotFound) {
		t.Fatalf("got %v, want ports.ErrWalletNotFound", err)
	}
}

func TestWalletRepositorySaveDetectsOptimisticLockConflict(t *testing.T) {
	pool := testPool(t)
	repo := postgres.NewWalletRepository(pool)

	wallet := domain.NewWallet("owner-1", "BRL")
	if err := inTx(t, pool, func(tx any) error { return repo.Save(context.Background(), tx, wallet) }); err != nil {
		t.Fatalf("insert: %v", err)
	}

	// Two independent in-process copies both loaded at Version 0,
	// Version 1 after their own Deposit — simulating two concurrent
	// requests that both read the wallet before either wrote back.
	copyA, err := repo.FindByID(context.Background(), wallet.ID)
	if err != nil {
		t.Fatalf("FindByID (A): %v", err)
	}
	copyB, err := repo.FindByID(context.Background(), wallet.ID)
	if err != nil {
		t.Fatalf("FindByID (B): %v", err)
	}

	if err := copyA.Deposit(money.FromCents(100, "BRL"), "ref-a"); err != nil {
		t.Fatalf("Deposit (A): %v", err)
	}
	if err := copyB.Deposit(money.FromCents(200, "BRL"), "ref-b"); err != nil {
		t.Fatalf("Deposit (B): %v", err)
	}

	if err := inTx(t, pool, func(tx any) error { return repo.Save(context.Background(), tx, copyA) }); err != nil {
		t.Fatalf("Save (A, should win): %v", err)
	}

	err = inTx(t, pool, func(tx any) error { return repo.Save(context.Background(), tx, copyB) })
	var lockErr *ports.OptimisticLockError
	if !errors.As(err, &lockErr) {
		t.Fatalf("Save (B, should lose) error = %v, want *ports.OptimisticLockError", err)
	}
	if lockErr.WalletID != wallet.ID || lockErr.Expected != 0 || lockErr.Actual != 1 {
		t.Fatalf("got %+v, want WalletID=%s Expected=0 Actual=1", lockErr, wallet.ID)
	}
}

func TestLedgerRepositoryAppendAndSum(t *testing.T) {
	pool := testPool(t)
	wallets := postgres.NewWalletRepository(pool)
	ledger := postgres.NewLedgerRepository(pool)

	wallet := domain.NewWallet("owner-1", "BRL")
	if err := inTx(t, pool, func(tx any) error { return wallets.Save(context.Background(), tx, wallet) }); err != nil {
		t.Fatalf("insert wallet: %v", err)
	}

	credit, err := domain.NewLedgerEntry(wallet.ID, domain.DirectionCredit, money.FromCents(1000, "BRL"), "ref-1", "deposit")
	if err != nil {
		t.Fatalf("NewLedgerEntry credit: %v", err)
	}
	debit, err := domain.NewLedgerEntry(wallet.ID, domain.DirectionDebit, money.FromCents(400, "BRL"), "ref-2", "withdrawal")
	if err != nil {
		t.Fatalf("NewLedgerEntry debit: %v", err)
	}

	if err := inTx(t, pool, func(tx any) error { return ledger.Append(context.Background(), tx, credit) }); err != nil {
		t.Fatalf("Append credit: %v", err)
	}
	if err := inTx(t, pool, func(tx any) error { return ledger.Append(context.Background(), tx, debit) }); err != nil {
		t.Fatalf("Append debit: %v", err)
	}

	sum, err := ledger.SumByWallet(context.Background(), wallet.ID, "BRL")
	if err != nil {
		t.Fatalf("SumByWallet: %v", err)
	}
	if sum.Cents() != 600 {
		t.Fatalf("SumByWallet = %d, want 600", sum.Cents())
	}

	entries, err := ledger.ListByWallet(context.Background(), wallet.ID)
	if err != nil {
		t.Fatalf("ListByWallet: %v", err)
	}
	if len(entries) != 2 {
		t.Fatalf("got %d entries, want 2", len(entries))
	}
}

func TestIdempotencyStoreReserveRejectsDuplicateKey(t *testing.T) {
	pool := testPool(t)
	store := postgres.NewIdempotencyStore()

	if err := inTx(t, pool, func(tx any) error { return store.Reserve(context.Background(), tx, "deposit", "key-1") }); err != nil {
		t.Fatalf("first Reserve: %v", err)
	}

	err := inTx(t, pool, func(tx any) error { return store.Reserve(context.Background(), tx, "deposit", "key-1") })
	if !errors.Is(err, ports.ErrIdempotencyKeyInUse) {
		t.Fatalf("second Reserve error = %v, want ports.ErrIdempotencyKeyInUse", err)
	}
}

func TestIdempotencyStoreReserveAllowsSameKeyForDifferentOperations(t *testing.T) {
	pool := testPool(t)
	store := postgres.NewIdempotencyStore()

	if err := inTx(t, pool, func(tx any) error { return store.Reserve(context.Background(), tx, "deposit", "key-1") }); err != nil {
		t.Fatalf("Reserve(deposit): %v", err)
	}
	if err := inTx(t, pool, func(tx any) error { return store.Reserve(context.Background(), tx, "withdraw", "key-1") }); err != nil {
		t.Fatalf("Reserve(withdraw) with the same key: %v", err)
	}
}

func TestInboxAlreadyProcessedAndMarkProcessed(t *testing.T) {
	pool := testPool(t)
	inbox := postgres.NewInbox(pool)
	eventID := uuid.New()

	processed, err := inbox.AlreadyProcessed(context.Background(), nil, "projector", eventID)
	if err != nil {
		t.Fatalf("AlreadyProcessed (before): %v", err)
	}
	if processed {
		t.Fatal("AlreadyProcessed (before) = true, want false")
	}

	if err := inbox.MarkProcessed(context.Background(), nil, "projector", eventID); err != nil {
		t.Fatalf("MarkProcessed: %v", err)
	}

	processed, err = inbox.AlreadyProcessed(context.Background(), nil, "projector", eventID)
	if err != nil {
		t.Fatalf("AlreadyProcessed (after): %v", err)
	}
	if !processed {
		t.Fatal("AlreadyProcessed (after) = false, want true")
	}
}

// inTx opens a fresh transaction, runs fn with it, and commits before
// returning — so every call's effects are visible to the next plain
// pool query (FindByID, SumByWallet, ...) in the same test. These
// tests exercise single-statement adapter methods directly, not
// WithTransaction's own rollback behavior (example-orders'
// postgres_test.go already covers that shape; duplicating it here
// would test pgx, not this service).
func inTx(t *testing.T, pool *pgxpool.Pool, fn func(tx any) error) error {
	t.Helper()
	tx, err := pool.Begin(context.Background())
	if err != nil {
		t.Fatalf("begin tx: %v", err)
	}
	defer func() { _ = tx.Rollback(context.Background()) }()

	if err := fn(tx); err != nil {
		return err
	}
	return tx.Commit(context.Background())
}
