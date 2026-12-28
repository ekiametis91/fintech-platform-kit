# wallet-ledger

A double-entry wallet/ledger service — this kit's second example
service, alongside `services/example-orders`. Where example-orders
demonstrates the hexagonal golden path end to end, wallet-ledger
exists specifically to demonstrate the patterns that service doesn't
need: optimistic concurrency, database-level idempotency, an
append-only ledger as the source of truth with a cached balance
reconciled against it, a saga with real compensation, and a CQRS read
side. See the root README's architecture section and ADRs 0006–0009
for how these contrast with example-orders' own choices.

## Golden path

```
POST /wallets                       → open a wallet (zero balance)
POST /wallets/{id}/deposits         → credit it
POST /wallets/{id}/withdrawals      → debit it (fraud-checked first)
POST /transfers                     → move funds between two wallets
GET  /wallets/{id}/statement        → the ledger, straight from the source of truth
GET  /wallets/{id}/transactions     → the CQRS projection (eventually consistent)
```

Every write carries an `idempotency_key`; retrying the same request
with the same key is a no-op, not a second operation.

The exact same six operations are also reachable over ConnectRPC
(`WalletService` in `proto/wallet/v1/wallet.proto`), mounted on the
same `cmd/api` port alongside these REST routes — see
`internal/adapters/inbound/connect` and ADR 0010. REST stays the
directly-curlable path; ConnectRPC is what a BFF or another service
calls.

## Source of truth vs. cache

`ledger_entries` is append-only and is the source of truth. `wallets.balance_cents`
is a cache kept in sync by the same transaction that appends an entry.
`internal/reconcile` (run via `cmd/reconcile`, meant for a cron
schedule) independently sums every wallet's entries and compares the
result against the cache, reporting — never silently
correcting — any mismatch.

## Concurrency: optimistic, not pessimistic

Every `Wallet` carries a `Version`. A save is a compare-and-swap
(`UPDATE ... WHERE version = $old`); losing the race returns
`*ports.OptimisticLockError`, and the use case layer
(`internal/application/usecases/common.go`) reloads and retries, up to
a fixed budget. Contrast with example-orders, which holds a Redis lock
for its idempotency key instead — see ADR 0007 for when each fits.

## Idempotency: a unique constraint, not a lock

`idempotency_keys` has a `(operation, key)` primary key. Reserving a
key is one `INSERT`, in the same transaction as the wallet/ledger
write it guards — a duplicate request fails the insert, not a
distributed lock call. See ADR 0007.

## Saga: Transfer, via pkg/saga

`TransferUseCase` debits the source wallet, then credits the
destination, as two `pkg/saga` steps. If the credit fails, the saga
compensates the debit — and on this append-only ledger, compensating
means appending a new, reversing entry, never touching the original
(ADR 0009).

## CQRS: Elasticsearch read side

`internal/projector` consumes the same domain events the outbox relay
publishes and indexes them into Elasticsearch
(`internal/adapters/outbound/elasticsearch`), deduped through an
inbox table. `GET /wallets/{id}/transactions` reads this projection —
eventually consistent, and explicitly documented as such. `GET
/wallets/{id}/statement` reads the ledger directly, for anything that
needs the authoritative, just-written state. See ADR 0008, and that
adapter's own README for the MongoDB alternative and how to remove
CQRS entirely.

## Settling example-orders' wallet-paid checkouts

`internal/settlement` consumes `example-orders.events`: an
`OrderCreated` with `wallet_id` set is a withdrawal request, handled
through the exact same `WithdrawUseCase` the HTTP/ConnectRPC handlers
call. The outcome — paid, or one of a few expected rejections
(insufficient funds, fraud check denied, …) — is reported back as
`OrderPaymentSettled` on this service's own outbox, for
example-orders' mirroring consumer to confirm or fail the order. This
is choreography, not a call: wallet-ledger never calls example-orders,
and nothing in `WithdrawUseCase` knows this consumer exists. See ADR
0011.

## Fault tolerance: retry + circuit breaker

`WithdrawUseCase` calls an external `ports.FraudCheck` before debiting
— wrapped in `resilience.Do` (retry with backoff) inside a
`resilience.Breaker` (so a reliably-failing fraud service fails fast
instead of being hammered), the same two-primitive pattern
example-orders uses for its payment gateway.

## Running it

```
go run ./cmd/api        # HTTP server, port 8081
go run ./cmd/relay      # outbox relay — reads outbox_events, publishes them
go run ./cmd/reconcile  # one-shot reconciliation, meant for cron
go run ./cmd/projector  # CQRS projector (needs Kafka + Elasticsearch + Postgres)
go run ./cmd/settlement-consumer  # ADR 0011 choreography (needs Kafka + Postgres)
```

With no `DATABASE_URL`, `cmd/api` uses every in-memory adapter — no
dependency needed at all. Without `cmd/relay` running, domain events
never leave the `outbox_events` table — `cmd/api` alone is enough for
the golden path's own request/response behavior, but the CQRS read
side stays empty until the relay runs. See the root README's Docker
Compose section for the full stack, including `docker-compose.cqrs.yml`,
which brings up Kafka and Elasticsearch and switches both this
service's relay and its api onto them.

## Removing pieces of this service

- **No CQRS at all**: see `internal/adapters/outbound/elasticsearch/README.md`.
- **No Kafka**: swap `pkg/broker/kafka` for `events.NewInMemoryBroker()`
  or another `events.Publisher`/`events.Subscriber` in `cmd/relay`'s
  `newPublisher` — see `pkg/broker/kafka/README.md`.
- **No saga/transfers**: delete `TransferUseCase`, its route, and the
  `pkg/saga` dependency from `go.mod`.
- **No cross-service checkout choreography, keep everything else**: ADR 0011's own "Removing this" section.
- **The whole service**: delete this directory, drop it from the root
  `go.work`'s `use` block and the Makefile's `MODULES` list, and remove
  its block from `docker-compose.yml`.
