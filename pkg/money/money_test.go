package money

import (
	"errors"
	"testing"

	"github.com/shopspring/decimal"
)

const BRL Currency = "BRL"
const USD Currency = "USD"

func TestFromCentsRoundTrip(t *testing.T) {
	m := FromCents(1990, BRL)
	if got := m.Cents(); got != 1990 {
		t.Fatalf("Cents() = %d, want 1990", got)
	}
	if got := m.String(); got != "19.90 BRL" {
		t.Fatalf("String() = %q, want %q", got, "19.90 BRL")
	}
}

func TestAddSameCurrency(t *testing.T) {
	a := FromCents(1000, BRL)
	b := FromCents(250, BRL)

	sum, err := a.Add(b)
	if err != nil {
		t.Fatalf("Add() error = %v", err)
	}
	if got := sum.Cents(); got != 1250 {
		t.Fatalf("sum.Cents() = %d, want 1250", got)
	}
}

func TestAddCurrencyMismatch(t *testing.T) {
	a := FromCents(1000, BRL)
	b := FromCents(1000, USD)

	_, err := a.Add(b)
	if !errors.Is(err, ErrCurrencyMismatch) {
		t.Fatalf("Add() error = %v, want ErrCurrencyMismatch", err)
	}
}

func TestSubCurrencyMismatch(t *testing.T) {
	a := FromCents(1000, BRL)
	b := FromCents(1000, USD)

	_, err := a.Sub(b)
	if !errors.Is(err, ErrCurrencyMismatch) {
		t.Fatalf("Sub() error = %v, want ErrCurrencyMismatch", err)
	}
}

func TestCmpCurrencyMismatch(t *testing.T) {
	a := FromCents(1000, BRL)
	b := FromCents(1000, USD)

	if _, err := a.Cmp(b); !errors.Is(err, ErrCurrencyMismatch) {
		t.Fatalf("Cmp() error = %v, want ErrCurrencyMismatch", err)
	}
}

func TestMulFraction(t *testing.T) {
	// 10% commission on R$ 100.00 must be exactly R$ 10.00 — this is the
	// whole point of decimal.Decimal over float64 (0.1 is not exact in
	// binary floating point, decimal arithmetic never has that problem).
	total := FromCents(10000, BRL)
	commission := total.MulFraction(decimal.NewFromFloat(0.10))

	if got := commission.Cents(); got != 1000 {
		t.Fatalf("commission.Cents() = %d, want 1000", got)
	}
}

func TestFromStringRejectsGarbage(t *testing.T) {
	if _, err := FromString("not-a-number", BRL); err == nil {
		t.Fatal("FromString() error = nil, want a parse error")
	}
}

func TestIsZeroAndIsNegative(t *testing.T) {
	zero := FromCents(0, BRL)
	if !zero.IsZero() {
		t.Fatal("IsZero() = false, want true")
	}

	negative := FromCents(-500, BRL)
	if !negative.IsNegative() {
		t.Fatal("IsNegative() = false, want true")
	}
	if zero.IsNegative() {
		t.Fatal("zero.IsNegative() = true, want false")
	}
}

func TestCentsRoundsHalfAwayFromZero(t *testing.T) {
	// 1.005 at 2 decimal places: decimal.Round uses half-away-from-zero,
	// documented here so a future refactor notices if that changes.
	m := New(decimal.RequireFromString("1.005"), BRL)
	if got := m.Cents(); got != 101 {
		t.Fatalf("Cents() = %d, want 101", got)
	}
}
