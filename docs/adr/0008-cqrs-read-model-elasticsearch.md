# ADR 0008: A separate, eventually-consistent read model for wallet-ledger's transaction search

## Status

Accepted.

## Context

wallet-ledger has two different kinds of read, with different
consistency and query needs: "what is this wallet's exact ledger,
right now" (`GET /wallets/{id}/statement`, needed right after a write
the same caller just made, and needs to be exactly right) and "search
across transactions by wallet/direction/reference" (`GET
/wallets/{id}/transactions`, a query shape Postgres can serve but that
grows awkward the moment it needs free-text or faceted search over
descriptions, and that does not need to reflect a write from the last
few hundred milliseconds). Serving both from the same write-side table
with the same query engine either over-fits the schema to the search
use case or under-serves it.

## Decision

Split them into a write model and a read model, connected only by the
events the write side already publishes through its outbox — never by
the read side querying the write side's tables directly:

- **Write model**: `wallets` + `ledger_entries` in Postgres, the
  source of truth, strongly consistent, read by `GetStatementUseCase`.
- **Read model**: Elasticsearch, populated by `internal/projector`,
  which subscribes to the same `FundsDeposited`/`FundsWithdrawn`
  events the outbox relay publishes, and indexes a denormalized
  `ports.TransactionView` per event. `SearchTransactionsUseCase` reads
  only this. It is explicitly, documentedly eventually consistent — a
  deposit's statement is correct the instant the write commits; its
  appearance in search lags by however long relay-publish +
  broker-deliver + projector-index takes, normally well under a
  second, but never guaranteed to be zero.
- **Elasticsearch is the reference implementation, not the only
  option.** It is a better fit than Postgres specifically when the
  read side's job is full-text/faceted search; a project whose search
  needs are exact-match filters only (wallet, direction, reference) is
  better served by MongoDB or even a second Postgres table, and
  swapping is one new `ports.TransactionSearchRepository`
  implementation — see that adapter's own README.
- **Idempotent indexing, not exactly-once delivery.** Kafka is
  at-least-once; `internal/projector` relies on two things to make
  redelivery harmless rather than trying to prevent it: an inbox table
  (`events.InboxStore`) that skips an event ID it has already
  processed, and the Elasticsearch adapter indexing at a deterministic
  document ID (the event's own ID) so even a double-index is a no-op
  overwrite, not a duplicate row.

## Consequences

- The write path (`cmd/api`, every use case) has zero dependency on
  Elasticsearch, Kafka, or the projector — `go build` and every use
  case test for wallet-ledger succeed with none of them present. CQRS
  is additive, not load-bearing.
- A caller that needs the search endpoint to reflect a write it just
  made (checking its own deposit immediately via search, rather than
  via statement) will sometimes see stale results — this is a real,
  user-facing consequence of the design, not just an implementation
  detail, and `GET /wallets/{id}/statement` exists specifically as the
  escape hatch for exactly that case.
- Losing Kafka, Elasticsearch, or the projector (a crash, a
  misconfiguration, deleting `docker-compose.cqrs.yml` entirely) never
  corrupts or blocks the write side — the read model simply falls
  behind or goes empty, which is the whole point of keeping it
  downstream of, and never authoritative over, the ledger.
- Rebuilding the read model from scratch (a schema change, a lost
  index) is always possible by replaying the event topic from the
  beginning against a fresh inbox and a fresh index — this is the
  payoff for never letting the read side's shape leak back into the
  write side's.
