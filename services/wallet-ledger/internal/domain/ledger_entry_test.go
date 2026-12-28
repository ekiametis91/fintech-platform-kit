package domain

import (
	"testing"

	"github.com/ekiametis91/fintech-platform-kit/pkg/money"
	"github.com/google/uuid"
)

func TestNewLedgerEntryRejectsNonPositiveAmounts(t *testing.T) {
	cases := []struct {
		name   string
		amount money.Money
	}{
		{"zero", money.FromCents(0, "BRL")},
		{"negative", money.FromCents(-50, "BRL")},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := NewLedgerEntry(uuid.New(), DirectionCredit, tc.amount, "ref-1", "test")
			if err == nil {
				t.Fatal("got nil error, want InvalidAmountError")
			}
		})
	}
}

func TestLedgerEntrySignedCents(t *testing.T) {
	walletID := uuid.New()

	credit, err := NewLedgerEntry(walletID, DirectionCredit, money.FromCents(1000, "BRL"), "ref-1", "deposit")
	if err != nil {
		t.Fatalf("NewLedgerEntry credit: %v", err)
	}
	if got := credit.SignedCents(); got != 1000 {
		t.Fatalf("credit SignedCents() = %d, want 1000", got)
	}

	debit, err := NewLedgerEntry(walletID, DirectionDebit, money.FromCents(1000, "BRL"), "ref-2", "withdrawal")
	if err != nil {
		t.Fatalf("NewLedgerEntry debit: %v", err)
	}
	if got := debit.SignedCents(); got != -1000 {
		t.Fatalf("debit SignedCents() = %d, want -1000", got)
	}
}
