package domain

import (
	"errors"
	"testing"

	"github.com/ekiametis91/fintech-platform-kit/pkg/money"
)

func TestNewWalletStartsAtZeroAndRecordsWalletOpened(t *testing.T) {
	w := NewWallet("owner-1", "BRL")

	if !w.Balance.IsZero() {
		t.Fatalf("Balance = %s, want zero", w.Balance)
	}
	if w.Version != 0 {
		t.Fatalf("Version = %d, want 0", w.Version)
	}

	events := w.Events()
	if len(events) != 1 || events[0].EventType() != "WalletOpened" {
		t.Fatalf("got %v, want exactly one WalletOpened", events)
	}
}

func TestWalletDepositAndWithdraw(t *testing.T) {
	cases := []struct {
		name        string
		do          func(w *Wallet) error
		wantErr     error
		wantBalance int64
		wantVersion int64
		wantEvent   string
	}{
		{
			name:        "deposit increases balance and bumps version",
			do:          func(w *Wallet) error { return w.Deposit(money.FromCents(1000, "BRL"), "ref-1") },
			wantBalance: 1000,
			wantVersion: 1,
			wantEvent:   "FundsDeposited",
		},
		{
			name: "withdraw within balance decreases balance and bumps version",
			do: func(w *Wallet) error {
				if err := w.Deposit(money.FromCents(1000, "BRL"), "ref-1"); err != nil {
					return err
				}
				return w.Withdraw(money.FromCents(400, "BRL"), "ref-2")
			},
			wantBalance: 600,
			wantVersion: 2,
			wantEvent:   "FundsWithdrawn",
		},
		{
			name:    "withdraw beyond balance is rejected and changes nothing",
			do:      func(w *Wallet) error { return w.Withdraw(money.FromCents(1, "BRL"), "ref-1") },
			wantErr: &InsufficientFundsError{},
		},
		{
			name:    "deposit of zero is rejected",
			do:      func(w *Wallet) error { return w.Deposit(money.FromCents(0, "BRL"), "ref-1") },
			wantErr: &InvalidAmountError{},
		},
		{
			name:    "withdraw of a negative amount is rejected",
			do:      func(w *Wallet) error { return w.Withdraw(money.FromCents(-100, "BRL"), "ref-1") },
			wantErr: &InvalidAmountError{},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			w := NewWallet("owner-1", "BRL")
			err := tc.do(w)

			if tc.wantErr != nil {
				if err == nil {
					t.Fatalf("got nil error, want %T", tc.wantErr)
				}
				switch tc.wantErr.(type) {
				case *InsufficientFundsError:
					var target *InsufficientFundsError
					if !errors.As(err, &target) {
						t.Fatalf("got %v, want *InsufficientFundsError", err)
					}
				case *InvalidAmountError:
					var target *InvalidAmountError
					if !errors.As(err, &target) {
						t.Fatalf("got %v, want *InvalidAmountError", err)
					}
				}
				return
			}

			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if w.Balance.Cents() != tc.wantBalance {
				t.Fatalf("Balance = %d, want %d", w.Balance.Cents(), tc.wantBalance)
			}
			if w.Version != tc.wantVersion {
				t.Fatalf("Version = %d, want %d", w.Version, tc.wantVersion)
			}

			events := w.Events()
			last := events[len(events)-1]
			if last.EventType() != tc.wantEvent {
				t.Fatalf("last event = %s, want %s", last.EventType(), tc.wantEvent)
			}
		})
	}
}

func TestInsufficientFundsErrorCarriesAvailableAndRequested(t *testing.T) {
	w := NewWallet("owner-1", "BRL")
	if err := w.Deposit(money.FromCents(500, "BRL"), "ref-1"); err != nil {
		t.Fatalf("Deposit: %v", err)
	}

	err := w.Withdraw(money.FromCents(900, "BRL"), "ref-2")
	var insufficient *InsufficientFundsError
	if !errors.As(err, &insufficient) {
		t.Fatalf("got %v, want *InsufficientFundsError", err)
	}
	if insufficient.Available.Cents() != 500 || insufficient.Requested.Cents() != 900 {
		t.Fatalf("got Available=%d Requested=%d, want 500/900", insufficient.Available.Cents(), insufficient.Requested.Cents())
	}
}

func TestClearEventsThenFurtherChangesStillRecord(t *testing.T) {
	w := NewWallet("owner-1", "BRL")
	w.ClearEvents()
	if len(w.Events()) != 0 {
		t.Fatal("ClearEvents did not empty the event list")
	}

	if err := w.Deposit(money.FromCents(100, "BRL"), "ref-1"); err != nil {
		t.Fatalf("Deposit: %v", err)
	}
	events := w.Events()
	if len(events) != 1 || events[0].EventType() != "FundsDeposited" {
		t.Fatalf("got %v, want exactly one FundsDeposited", events)
	}
}
