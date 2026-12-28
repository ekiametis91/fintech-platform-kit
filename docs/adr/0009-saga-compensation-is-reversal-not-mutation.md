# ADR 0009: Saga compensation on an append-only ledger means appending a reversal, never mutating or deleting

## Status

Accepted.

## Context

`wallet-ledger`'s `TransferUseCase` runs as a two-step `pkg/saga`:
debit the source wallet, then credit the destination. If the credit
step fails (the destination wallet doesn't exist, a transient error,
anything), the saga must compensate the already-applied debit. On a
mutable-balance model, "compensate" could mean "add the amount back to
the cached balance" — fast, and seemingly correct. But
`ledger_entries` is this service's source of truth (see the root
README's architecture section and ADR 0008), and an append-only log
cannot be corrected by rewriting or deleting an entry without ceasing
to be append-only, and without destroying the audit trail a ledger
exists to provide in the first place.

## Decision

Compensating a ledger-affecting step is always **appending a new,
opposite-direction entry that references the original** — never
updating or deleting the original entry, and never touching the
cached balance directly. Concretely, `TransferUseCase`'s
`"debit-source"` step's `Compensate` function calls the same
`Deposit` path a normal deposit would use, crediting the source wallet
for the same amount, with a `reference_id` that ties it back to the
failed transfer (`"<transfer-key>:debit"` debited,
`"<transfer-key>:credit"` never applied because that step never
succeeded). The cached `wallets.balance_cents` ends up correct because
it is derived the same way every other write derives it — by applying
one more entry through the normal `Wallet.Deposit`/`Withdraw` domain
methods — not because compensation special-cases the balance.

## Consequences

- A wallet's full history is always reconstructable and auditable: a
  failed transfer leaves two entries (the debit and its reversal), not
  zero and not one silently edited — `GET /wallets/{id}/statement`
  shows both, by design, rather than hiding the fact that a transfer
  was attempted and rolled back.
- Compensation reuses the exact same domain invariants a normal
  operation does (no negative balance, version-checked optimistic
  save) — there is no separate, less-checked "compensation path" that
  could itself corrupt state.
- This is strictly more expensive than a mutable-balance compensation
  would be (one more row, one more version bump) — an acceptable and
  deliberate cost, since the alternative is a ledger that cannot
  actually answer "what happened to this money," which defeats the
  reason a ledger-backed service exists.
- Any new saga added to this service (or to a project built on it)
  that touches the ledger must follow the same rule: a compensating
  step is a new entry, not a correction to an old one. A compensating
  step that is not itself ledger-shaped (e.g., releasing a held fraud
  check, calling an external API) has no such constraint — this ADR
  applies specifically to anything that touches `ledger_entries`.
