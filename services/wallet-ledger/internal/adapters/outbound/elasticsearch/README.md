# internal/adapters/outbound/elasticsearch

The reference implementation of `ports.TransactionSearchRepository` —
wallet-ledger's CQRS read side (ADR 0008). It talks to Elasticsearch's
plain REST API over `net/http`, on purpose: no official client
library, so there is nothing hidden behind a query builder and nothing
extra in `go.mod`.

Documents are indexed at a deterministic id (`view.EntryID`), which is
what makes `Index` idempotent — `internal/projector` relies on this
exactly as much as it relies on its own inbox table, since Kafka's
at-least-once delivery means the same domain event can be indexed more
than once.

## Why Elasticsearch, and the MongoDB alternative

Elasticsearch is the reference here because it is the more common
choice when the read side's actual job is full-text or faceted search
over transaction descriptions — not just "look up by wallet id", which
Postgres already does well on its own. If a project built on this kit
only ever needs exact-match filters (wallet, direction, reference),
MongoDB (or even a second Postgres read replica with its own
denormalized table) is a perfectly good swap, and arguably simpler to
operate. Swapping it:

1. Implement `ports.TransactionSearchRepository` against the new
   store — `Index` and `Search`, nothing else.
2. Wire the new type wherever `elasticsearch.NewClient` is wired today
   (`cmd/api/main.go`, `cmd/projector/main.go`).
3. Delete this directory, drop it from the Makefile/go.work if it ever
   became its own module (it is not — it lives inside the
   wallet-ledger module, since it has no dependents outside it).

## Removing this

If a project built on this kit has no need for a CQRS read side at
all:

1. Delete this directory and `internal/projector`.
2. Delete `SearchTransactionsUseCase`
   (`internal/application/usecases/search_transactions.go`) and its
   HTTP route.
3. Delete `ports.TransactionSearchRepository`
   (`internal/application/ports/transaction_search.go`).
4. Delete `docker-compose.cqrs.yml` and `cmd/projector`.

`GetStatementUseCase` and everything else in this service reads
`LedgerRepository` directly and never imports anything in this
package — removing CQRS removes a read path, not the service's
correctness.
