# ADR 0007: Optimistic concurrency for wallet-ledger, a distributed lock for example-orders — and a unique constraint instead of either for idempotency

## Status

Accepted.

## Context

Two services in this kit each need to stop the same logical operation
from corrupting state under concurrent requests, but for different
reasons, and the obvious "just use a lock everywhere" answer is wrong
for at least one of them:

- `example-orders`' idempotency guard (don't double-create an order
  for the same `idempotency_key`) needs to coordinate across
  concurrent requests that might hit *different* API instances at
  *nearly* the same moment, before either has written anything to a
  database it could compare against.
- `wallet-ledger`'s balance update (don't let two concurrent deposits
  to the same wallet silently clobber each other's write) needs to
  coordinate writes to a single row that both requests are going to
  read, modify, and save back, where a conflict is rare in practice
  (wallets are usually touched by one request at a time) but must be
  caught with certainty on the rare occasion two requests do collide.

A single policy for both would either hold a distributed lock for
every wallet write (wasted latency and an operational dependency on
Redis being up, for a conflict that is normally rare) or try to
idempotency-guard with a version column (nothing to compare a version
against before the first write exists).

## Decision

Three different mechanisms, picked per actual access pattern, not one
mechanism applied everywhere:

- **wallet-ledger uses optimistic concurrency** (a `version` column,
  `UPDATE ... WHERE version = $expected`). A losing writer gets
  `*ports.OptimisticLockError` back immediately and the use case layer
  (`internal/application/usecases/common.go`'s `applyChange`) reloads
  and retries the whole transaction, up to a fixed budget. This fits
  because: the conflict window is short (one HTTP request's worth of
  work), a genuine conflict is rare, and the cost of a lock held for
  that whole window — across every wallet write, even the 99.9% that
  never collide — is strictly worse than occasionally retrying the
  small fraction that do.
- **example-orders uses a pessimistic, distributed lock** (`redislock`,
  scoped to the idempotency key) for the one operation that
  genuinely cannot proceed without exclusivity: there is no row yet to
  version, so there is nothing optimistic concurrency could compare
  against. The lock is held only around the "check, then create" window,
  not the whole request.
- **Neither service uses a lock for idempotency once a row exists to
  anchor it.** wallet-ledger's `idempotency_keys` table has a
  `(operation, key)` primary key; reserving a key is one `INSERT` in
  the same transaction as the write it guards, and a duplicate request
  simply fails that insert with a unique-constraint violation — no
  lock acquisition, no lock-release-on-crash concern, because the
  database's own constraint *is* the exclusivity mechanism. This is
  strictly better than a lock wherever it's available (a row to
  conflict on, in the same transaction as the write), which is why
  wallet-ledger's deposit/withdraw/transfer paths all use it instead of
  reaching for Redis the way example-orders does.

## Consequences

- A reader comparing the two services side by side sees three
  legitimate answers to "how do I stop a race here," chosen for the
  actual shape of each race, rather than one hammer applied to every
  nail — which is the point: copying whichever pattern looks most
  familiar without checking it fits is the mistake this ADR exists to
  head off.
- wallet-ledger has no Redis dependency at all; example-orders' use of
  Redis is scoped to exactly the one case (idempotency before a row
  exists) where a constraint can't substitute for a lock.
- The retry budget in `applyChange` is finite
  (`maxOptimisticLockRetries`) — a wallet under truly sustained
  concurrent write pressure from many callers will eventually surface
  the conflict as an error rather than retry forever; this is
  deliberate, not an oversight, since a genuinely hot wallet is a
  modeling problem (consider per-shard sub-ledgers), not something a
  bigger retry budget fixes.
