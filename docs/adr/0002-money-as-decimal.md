# ADR 0002: Money is a fixed-point decimal type, never float64

## Status

Accepted.

## Context

`float64` cannot represent most decimal fractions exactly: `0.1 + 0.2`
is `0.30000000000000004`, not `0.3`. In a UI that rounding error is
invisible. In a ledger it is a bug report, a reconciliation
discrepancy, or — compounded over enough transactions — a real amount
of missing money. This is not a hypothetical: it is the single most
common root cause of "the numbers don't add up" tickets in systems
that touch money.

## Decision

`pkg/money.Money` is the only representation of a monetary amount
anywhere in this kit, backed by `shopspring/decimal` (arbitrary-precision
fixed-point), never `float64`:

- Construction is explicit: `New` from a `decimal.Decimal`, `FromCents`
  from an integer minor-unit count (what a gateway or a ledger row
  usually carries), `FromString` from a human-entered value. There is
  no implicit construction from a Go numeric literal that could hide a
  `float64` underneath.
- Every currency-sensitive operation (`Add`, `Sub`, `Cmp`) returns
  `ErrCurrencyMismatch` instead of silently computing a wrong number
  when the two operands are denominated differently. Currency
  conversion needs an explicit, timestamped exchange rate — a decision
  for the caller, never one this type makes for you.
- `Cents()` rounds to the nearest minor unit, and only exists at the
  boundary to an integer-cents system (a gateway call, a database
  column). Rounding never happens implicitly mid-computation.
- `Money`'s fields are unexported. There is no way to read or set the
  underlying `decimal.Decimal` except through `Decimal()` (an explicit,
  read-only escape hatch for a caller that itself needs decimal math —
  a report, a chart).

## Consequences

- Every arithmetic error becomes a handled `error` return instead of a
  silent wrong number three services downstream.
- A linter rule (or a `go vet` custom check, left as an exercise for a
  fork of this kit) can flag any `float64` field named `*amount*`,
  `*price*`, `*total*` or similar, and point straight at this ADR.
- The cost: every money-touching function signature carries an `error`
  return it wouldn't need with a bare `float64`. That friction is the
  point — it's the same friction a human accountant would insist on.
