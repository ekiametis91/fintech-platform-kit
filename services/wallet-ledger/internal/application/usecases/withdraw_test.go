package usecases_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/ekiametis91/fintech-platform-kit/pkg/events"
	"github.com/ekiametis91/fintech-platform-kit/pkg/money"
	"github.com/ekiametis91/fintech-platform-kit/pkg/resilience"
	"github.com/ekiametis91/fintech-platform-kit/services/wallet-ledger/internal/adapters/outbound/memory"
	"github.com/ekiametis91/fintech-platform-kit/services/wallet-ledger/internal/application/usecases"
	"github.com/ekiametis91/fintech-platform-kit/services/wallet-ledger/internal/domain"
)

// fastRetry is a RetryConfig with no real backoff — every use-case
// test that goes through resilience.Do uses this instead of
// resilience.DefaultRetryConfig, so a test exercising "fails twice,
// then succeeds" takes microseconds, not seconds.
var fastRetry = resilience.RetryConfig{MaxAttempts: 4, BaseDelay: time.Microsecond, MaxDelay: time.Microsecond}

func newBreaker() *resilience.Breaker[bool] {
	return resilience.NewBreaker[bool](resilience.BreakerConfig{
		Name:                      "test-fraud-check",
		MaxRequestsHalfOpen:       1,
		OpenTimeout:               time.Minute,
		TripOnConsecutiveFailures: 10,
	})
}

type withdrawFixture struct {
	wallets *memory.WalletRepository
	ledger  *memory.LedgerRepository
	outbox  *events.InMemoryOutbox
}

func newWithdrawUseCase(f withdrawFixture, fraud *memory.FraudCheck) *usecases.WithdrawUseCase {
	return usecases.NewWithdrawUseCase(f.wallets, f.ledger, f.outbox, memory.NewIdempotencyStore(), fraud, newBreaker(), fastRetry, discardLogger())
}

// seedWallet opens a wallet (an insert, Version 0) and, if
// balanceCents > 0, funds it with a second, separate Save (an update,
// Version 1) — the same two real steps OpenWalletUseCase then
// DepositUseCase would perform, so these fixtures exercise
// WalletRepository.Save's insert-then-update contract exactly as
// production code does, instead of building an already-funded Wallet
// in one Go literal and handing it to Save as if it were new.
func seedWallet(t *testing.T, wallets *memory.WalletRepository, balanceCents int64) *domain.Wallet {
	t.Helper()
	wallet := domain.NewWallet("owner-1", "BRL")
	if err := wallets.Save(context.Background(), nil, wallet); err != nil {
		t.Fatalf("seed wallet (open): %v", err)
	}

	if balanceCents > 0 {
		if err := wallet.Deposit(money.FromCents(balanceCents, "BRL"), "seed"); err != nil {
			t.Fatalf("seed deposit: %v", err)
		}
		if err := wallets.Save(context.Background(), nil, wallet); err != nil {
			t.Fatalf("seed wallet (fund): %v", err)
		}
	}
	return wallet
}

func TestWithdrawDebitsWalletWhenApproved(t *testing.T) {
	f := withdrawFixture{wallets: memory.NewWalletRepository(), ledger: memory.NewLedgerRepository(), outbox: events.NewInMemoryOutbox()}
	wallet := seedWallet(t, f.wallets, 1000)
	uc := newWithdrawUseCase(f, memory.NewFraudCheck(0))

	got, err := uc.Execute(context.Background(), "key-1", wallet.ID, money.FromCents(400, "BRL"))
	if err != nil {
		t.Fatalf("Execute: %v", err)
	}
	if got.Balance.Cents() != 600 {
		t.Fatalf("Balance = %d, want 600", got.Balance.Cents())
	}
}

func TestWithdrawRejectsInsufficientFunds(t *testing.T) {
	f := withdrawFixture{wallets: memory.NewWalletRepository(), ledger: memory.NewLedgerRepository(), outbox: events.NewInMemoryOutbox()}
	wallet := seedWallet(t, f.wallets, 100)
	uc := newWithdrawUseCase(f, memory.NewFraudCheck(0))

	_, err := uc.Execute(context.Background(), "key-1", wallet.ID, money.FromCents(500, "BRL"))

	var insufficient *domain.InsufficientFundsError
	if !errors.As(err, &insufficient) {
		t.Fatalf("Execute error = %v, want *domain.InsufficientFundsError", err)
	}
}

func TestWithdrawRetriesTransientFraudCheckFailures(t *testing.T) {
	f := withdrawFixture{wallets: memory.NewWalletRepository(), ledger: memory.NewLedgerRepository(), outbox: events.NewInMemoryOutbox()}
	wallet := seedWallet(t, f.wallets, 1000)
	// Fails twice, then approves — within fastRetry's MaxAttempts=4
	// budget, so Execute should still succeed.
	uc := newWithdrawUseCase(f, memory.NewFraudCheck(2))

	got, err := uc.Execute(context.Background(), "key-1", wallet.ID, money.FromCents(100, "BRL"))
	if err != nil {
		t.Fatalf("Execute: %v", err)
	}
	if got.Balance.Cents() != 900 {
		t.Fatalf("Balance = %d, want 900", got.Balance.Cents())
	}
}

func TestWithdrawSameIdempotencyKeyIsANoopSecondTime(t *testing.T) {
	f := withdrawFixture{wallets: memory.NewWalletRepository(), ledger: memory.NewLedgerRepository(), outbox: events.NewInMemoryOutbox()}
	wallet := seedWallet(t, f.wallets, 1000)
	idempotency := memory.NewIdempotencyStore()
	uc := usecases.NewWithdrawUseCase(f.wallets, f.ledger, f.outbox, idempotency, memory.NewFraudCheck(0), newBreaker(), fastRetry, discardLogger())

	if _, err := uc.Execute(context.Background(), "key-1", wallet.ID, money.FromCents(300, "BRL")); err != nil {
		t.Fatalf("first Execute: %v", err)
	}
	got, err := uc.Execute(context.Background(), "key-1", wallet.ID, money.FromCents(300, "BRL"))
	if err != nil {
		t.Fatalf("second Execute: %v", err)
	}
	if got.Balance.Cents() != 700 {
		t.Fatalf("Balance after repeated withdraw = %d, want 700 (not 400)", got.Balance.Cents())
	}
}
