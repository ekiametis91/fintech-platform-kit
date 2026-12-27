// Package money provides a fixed-point monetary type for fintech-grade
// arithmetic. It deliberately forbids float64: every amount is backed by
// shopspring/decimal, and every operation that could silently mix
// currencies returns an error instead of a wrong number.
package money

import (
	"errors"
	"fmt"

	"github.com/shopspring/decimal"
)

// Currency is an ISO 4217 code. It is a string, not an enum, so new
// currencies never require a code change here — only in the caller that
// knows which ones it accepts.
type Currency string

// ErrCurrencyMismatch is returned by any operation between two Money
// values of different currencies. Never resolved by silent conversion:
// conversion needs an explicit, timestamped rate, which is the caller's
// decision, not this package's.
var ErrCurrencyMismatch = errors.New("money: currency mismatch")

// Money is an immutable amount in a given currency. The zero value is not
// meaningful — always construct through New, FromCents or FromString.
type Money struct {
	amount   decimal.Decimal
	currency Currency
}

// New builds a Money from a decimal amount, e.g. decimal.NewFromFloat is
// fine at the input boundary (parsing a human-entered value) but every
// computation from then on stays in decimal space.
func New(amount decimal.Decimal, currency Currency) Money {
	return Money{amount: amount, currency: currency}
}

// FromCents builds a Money from an integer number of minor units (cents),
// the representation a payment gateway or a ledger row usually carries.
func FromCents(cents int64, currency Currency) Money {
	return Money{amount: decimal.New(cents, -2), currency: currency}
}

// FromString parses a decimal string ("19.90"), rejecting anything that
// is not a valid decimal instead of guessing.
func FromString(s string, currency Currency) (Money, error) {
	d, err := decimal.NewFromString(s)
	if err != nil {
		return Money{}, fmt.Errorf("money: invalid amount %q: %w", s, err)
	}
	return Money{amount: d, currency: currency}, nil
}

// Cents returns the amount rounded to the nearest minor unit. Rounding is
// explicit and only happens here, at the boundary to an integer-cents
// system (a gateway call, a ledger column) — never implicitly mid-chain.
func (m Money) Cents() int64 {
	return m.amount.Shift(2).Round(0).IntPart()
}

// Currency returns the ISO 4217 code this amount is denominated in.
func (m Money) Currency() Currency {
	return m.currency
}

// Decimal returns the underlying decimal value, for callers that need to
// hand it to another decimal-aware system (a report, a chart).
func (m Money) Decimal() decimal.Decimal {
	return m.amount
}

// Add returns m+other. ErrCurrencyMismatch if the currencies differ.
func (m Money) Add(other Money) (Money, error) {
	if m.currency != other.currency {
		return Money{}, fmt.Errorf("%w: %s vs %s", ErrCurrencyMismatch, m.currency, other.currency)
	}
	return Money{amount: m.amount.Add(other.amount), currency: m.currency}, nil
}

// Sub returns m-other. ErrCurrencyMismatch if the currencies differ.
func (m Money) Sub(other Money) (Money, error) {
	if m.currency != other.currency {
		return Money{}, fmt.Errorf("%w: %s vs %s", ErrCurrencyMismatch, m.currency, other.currency)
	}
	return Money{amount: m.amount.Sub(other.amount), currency: m.currency}, nil
}

// MulFraction scales the amount by a dimensionless factor (a percentage, a
// split ratio) — never by another Money, which would change the unit.
func (m Money) MulFraction(factor decimal.Decimal) Money {
	return Money{amount: m.amount.Mul(factor), currency: m.currency}
}

// IsZero reports whether the amount is exactly zero.
func (m Money) IsZero() bool {
	return m.amount.IsZero()
}

// IsNegative reports whether the amount is less than zero.
func (m Money) IsNegative() bool {
	return m.amount.IsNegative()
}

// Cmp compares m against other: -1, 0 or 1. ErrCurrencyMismatch if the
// currencies differ — there is no meaningful order between them.
func (m Money) Cmp(other Money) (int, error) {
	if m.currency != other.currency {
		return 0, fmt.Errorf("%w: %s vs %s", ErrCurrencyMismatch, m.currency, other.currency)
	}
	return m.amount.Cmp(other.amount), nil
}

// String renders "19.90 BRL" — for logs and error messages, never for a
// receipt or an invoice, which should format per locale instead.
func (m Money) String() string {
	return fmt.Sprintf("%s %s", m.amount.StringFixed(2), m.currency)
}
