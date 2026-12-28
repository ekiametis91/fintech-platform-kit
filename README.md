# fintech-platform-kit

A golden-path template for fintech-grade Go services: hexagonal
architecture, money as fixed-point decimal (never `float64`), the
transactional outbox/inbox pattern with a real relay and a real Kafka
adapter, retries with full-jitter backoff, circuit breakers, Redis
distributed locks with an ownership token, short-lived JWTs with
refresh-token rotation that detects reuse, a standardized
business-error-vs-internal-error HTTP contract, optimistic-concurrency
and saga patterns, and a CQRS read side.

It exists to be forked, not installed: fork it, delete whichever
example service's domain doesn't fit, build your own, keep the
`pkg/*` libraries you still need and delete the rest — see "Keeping
only what you need" below.

## Two example services, two different problems

- **`services/example-orders`** demonstrates the hexagonal golden path
  end to end for the simplest case: one aggregate, one external
  dependency (a payment gateway) guarded by retry + circuit breaker +
  an idempotency lock, one Postgres-backed repository, one outbox
  relay.
- **`services/wallet-ledger`** exists specifically to demonstrate the
  patterns example-orders doesn't need: optimistic concurrency instead
  of a lock, database-level idempotency instead of a lock, an
  append-only ledger as the source of truth with a cached balance
  reconciled against it, a saga with real compensation, and a CQRS
  read side. See ADRs 0006–0009 and `services/wallet-ledger/README.md`.
- The two are also **not just side by side** — a checkout can be paid
  from a wallet-ledger balance instead of a card, settled
  asynchronously through a Kafka choreography between them, with
  neither service calling the other directly. See ADR 0011.

## Why this exists

Every one of the primitives here exists because of a specific, common
failure mode in money-handling services:

| Primitive | Failure it prevents |
|---|---|
| `pkg/money` | `float64` rounding errors that silently lose or invent money |
| `pkg/events` (outbox/inbox) | a business write and its event disagreeing after a crash, or a redelivered event being double-applied |
| `pkg/resilience` | a transient failure in one dependency cascading into an outage, or a thundering herd of retries after it recovers |
| `pkg/concurrency` (redislock) | two processes racing to do the same side-effecting work, or a crashed holder locking a resource forever |
| `pkg/auth` | a stolen refresh token going unnoticed, or an access token that never expires |
| `pkg/observability` | an incident with no trace, no metric, and a log line with no request to correlate it to |
| `pkg/saga` | a multi-step operation failing halfway and leaving state no one ever cleans up |
| `pkg/apierrors` | an API response leaking an internal error's detail (a SQL error, a stack trace) to a caller, or two endpoints spelling the same error differently |
| `pkg/broker/kafka` | a service hand-rolling its own Kafka wiring, differently, every time one is added |

See `docs/adr/` for the reasoning behind each one.

## Layout

```
pkg/
  money/            Money as shopspring/decimal, never float64. ADR 0002.
  observability/    slog + OTel tracing + RED metrics helper.
  resilience/       Retry (exponential backoff, full jitter) + circuit breaker.
  concurrency/
    redislock/       Redis distributed lock: TTL + ownership token, Lua-atomic release/extend.
  events/           Outbox/inbox ports + an in-memory reference implementation
                     (InMemoryBroker, InMemoryOutbox, InMemoryInbox). ADR 0003.
  auth/             Short-lived JWT + refresh-token rotation with reuse detection.
  saga/             Ordered steps with compensation, run in reverse on failure. ADR 0009.
  apierrors/        One Kind→HTTP-status catalog, one static-message rule for
                     internal errors, one JSON error shape. See "Errors and
                     HTTP responses" below.
  broker/kafka/      The one package that imports segmentio/kafka-go — a
                     Producer/Consumer pair implementing pkg/events'
                     Publisher/Subscriber. Its own go.work module, its own
                     README on removing it.

services/
  example-orders/   Golden-path demonstration service. Fictional domain,
                     on purpose. ADR 0001.
  wallet-ledger/     Second demonstration service: optimistic concurrency,
                     DB-level idempotency, saga compensation, CQRS. See its
                     own README.

proto/              ConnectRPC contract source (.proto), generated Go
                     code committed straight into each service's own
                     module — never a shared one. ADR 0010. See its
                     own README.

infra/terraform/    Cloud-agnostic-named modules, AWS as the reference
                     implementation (OpenSearch for search-index, the kit's
                     one opt-in module); a sandbox and a prod environment
                     wiring them together. terraform validate-clean,
                     never applied by this repo. See its own README.

docker-compose.yml       The golden path: both services, each with its own
                         Postgres, plus Redis. No Kafka, no Elasticsearch.
docker-compose.cqrs.yml  Adds Kafka + Elasticsearch + wallet-ledger's
                         projector + the two settlement-consumer
                         processes behind ADR 0011's cross-service
                         checkout, on top of the file above.

web/                pnpm + Turborepo monorepo: apps/bff (Apollo Server
                     over ConnectRPC, ADR 0012), apps/web (the React
                     frontend), packages/graphql-schema (the one
                     schema.graphql both depend on). ADR 0013.

.github/workflows/  CI: lint, test, build, security scan.
docs/adr/           Why each decision was made, including the one you'll
                     disagree with.
```

## Keeping only what you need

Every piece past the original golden path (Kafka, the saga, CQRS, the
second example service) was built to be deleted independently, not
just added — see ADR 0006. The short version: each one lives in its
own Go module or clearly-bounded subpackage, a service depends on it
through an interface it already owned, and a committed, dependency-free
fallback (an in-memory adapter, a logging publisher) is what a service
actually runs with until an environment variable says otherwise — so
removing a piece is deleting its directory and swapping one wiring
line for the fallback that was already there, never a refactor. Every
removable piece documents exactly what to delete in its own README's
"Removing this" section:

- No Kafka at all → `pkg/broker/kafka/README.md`.
- No CQRS/Elasticsearch → `services/wallet-ledger/internal/adapters/outbound/elasticsearch/README.md`.
- No saga/transfers, no second example service at all → `services/wallet-ledger/README.md`.
- No ConnectRPC, REST only → `proto/README.md`.
- No managed search cluster in a given environment → leave `var.enable_search_index` at its default `false` (nothing to delete; it was never provisioned).
- No cross-service checkout choreography, keep everything else (Kafka, CQRS, the second service) → ADR 0011's own "Removing this" section.
- No frontend/BFF at all, Go services only → delete `web/`; nothing in `services/` or `pkg/` imports from it.

## Architecture (`services/example-orders`)

```mermaid
flowchart LR
    subgraph inbound["adapters/inbound/http"]
        H[Handler]
    end
    subgraph app["application"]
        UC[CreateOrderUseCase]
        P1[["ports.OrderRepository"]]
        P2[["ports.PaymentGateway"]]
    end
    subgraph domain["domain"]
        O[Order aggregate]
    end
    subgraph outbound["adapters/outbound"]
        R[(memory.OrderRepository)]
        G[memory.FakePaymentGateway]
    end
    subgraph cross["pkg/* used by the use case"]
        LOCK[concurrency/redislock]
        RETRY[resilience.Do]
        OUTBOX[events.OutboxWriter]
        MET[observability.RedMetrics]
    end

    H -->|auth.Middleware| UC
    UC --> O
    UC -.depends on.-> P1
    UC -.depends on.-> P2
    P1 -.implemented by.-> R
    P2 -.implemented by.-> G
    UC --> LOCK
    UC --> RETRY
    UC --> OUTBOX
    UC --> MET
```

The dependency arrow only ever points from an adapter toward
`application`/`domain`, never back — ADR 0001 is the rule this diagram
is a picture of.

This diagram is the request that pays through `PaymentGateway`
(`wallet_id` empty) — the only path that existed before ADR 0011.
Setting `wallet_id` instead skips `P2`/`G` entirely: the order saves
`Pending`, and a separate process, `internal/settlement`, confirms or
fails it later, off the back of an event wallet-ledger publishes. See
ADR 0011 for that whole flow — it is deliberately not on this diagram,
since nothing in it is reachable from `CreateOrderUseCase.Execute`'s
own call stack; it is a different process entirely, connected only by
a Kafka topic.

### Architecture (`services/wallet-ledger`)

```mermaid
flowchart LR
    subgraph inbound["adapters/inbound/http"]
        H[Handler]
    end
    subgraph app["application/usecases"]
        DEP[DepositUseCase]
        WD[WithdrawUseCase]
        TR[TransferUseCase via pkg/saga]
    end
    subgraph domain["domain"]
        W[Wallet aggregate]
        L[LedgerEntry]
    end
    subgraph write["Postgres (write model)"]
        WT[(wallets)]
        LT[(ledger_entries)]
        OB[(outbox_events)]
    end
    subgraph async["relay → broker → projector"]
        RL[cmd/relay]
        KFK[(Kafka topic)]
        PRJ[internal/projector]
    end
    subgraph read["Elasticsearch (read model)"]
        ES[(wallet-ledger-transactions)]
    end

    H --> DEP & WD & TR
    DEP & WD & TR --> W
    DEP & WD & TR --> L
    W -->|optimistic lock: version| WT
    L --> LT
    DEP & WD & TR -->|same transaction| OB
    OB --> RL --> KFK --> PRJ --> ES
    H -->|GET statement, strongly consistent| LT
    H -->|GET transactions, eventually consistent| ES
```

The two `GET` arrows at the bottom are the point of ADR 0008: one read
goes straight to the source of truth, the other to a projection that
can lag behind it — by design, and visibly so in the diagram.

## Errors and HTTP responses

Every HTTP handler in both services maps its use case's errors through
`pkg/apierrors` instead of writing a response body by hand. The rule
it encodes, per ADR-adjacent convention (mirrored from this kit's own
production sibling's error-catalog rule): a **business-rule error**
(insufficient funds, an invalid state transition, a not-found resource)
gets a stable `Kind` (`validation`, `not_found`, `conflict`,
`unauthorized`, `forbidden`) and a static machine-readable `Code`
(`"INSUFFICIENT_FUNDS"`, `"ORDER_NOT_FOUND"`) a caller can branch on; an
**internal error** (anything else — a database error, a bug) always
collapses to one fixed `Kind: internal`, one fixed generic message, and
never serializes the underlying cause, however much detail it carries
for the server's own logs. Both shapes serialize identically:

```json
{"error": {"code": "INSUFFICIENT_FUNDS", "message": "wallet does not have enough funds for this operation"}}
```

A handler never decides the HTTP status itself — `Kind` maps to one,
once, in `pkg/apierrors` — so two endpoints can never disagree about
whether "not found" is a 404 or a 400.

## Running it

```sh
docker compose up --build
```

brings up the full golden path: both services, each with its own
Postgres, Redis, and both services' outbox relays — no Kafka, no
Elasticsearch, both relays publishing by logging only. Add the CQRS
stack on top:

```sh
docker compose -f docker-compose.yml -f docker-compose.cqrs.yml up --build
```

which brings up Kafka, Elasticsearch, `wallet-ledger`'s projector, and
the two `settlement-consumer` processes that settle a wallet-paid
checkout asynchronously (ADR 0011) — and switches both relays and
`wallet-ledger`'s api onto Kafka/Elasticsearch instead of their
fallbacks. Either way: `example-orders` on `:28380`, `wallet-ledger`
on `:28381`. A wallet-paid order (`POST /orders` with `wallet_id` set
to an already-open wallet's id) comes back `"status":"pending"`
immediately and settles to `"confirmed"` or `"failed"` within a second
or two — `GET /orders/{id}` again to see it land; this only happens
with the CQRS compose file up, since there is no in-memory fallback
for a Kafka consumer. Minting a request's JWT needs
`pkg/auth.TokenIssuer` with the same `JWT_SECRET` and the right
`issuer` string (`"example-orders"` or `"wallet-ledger"` — see each
service's `cmd/api/main.go`); each service's own `_test.go` files are
the easiest reference for doing this without writing a throwaway
script.

`wallet-ledger-reconcile` and `example-orders-reconcile` are both
one-shot jobs, not long-running containers — run them on demand:

```sh
docker compose run --rm wallet-ledger-reconcile
docker compose -f docker-compose.yml -f docker-compose.cqrs.yml run --rm example-orders-reconcile
```

The two do different things: `wallet-ledger-reconcile` checks one
service's own internal invariant (cached balance vs. the ledger's own
sum); `example-orders-reconcile` is ADR 0011's cross-service sweep —
it calls `wallet-ledger-api` directly, so it needs only that service
up, not Kafka.

Running a service directly, without Compose, needs only the one
environment variable each binary's own `main.go` checks first
(`DATABASE_URL`, `JWT_SECRET`, …) — unset, every adapter falls back to
an in-memory/logging default, which is also exactly what each
service's own test suite runs against:

```sh
cd services/example-orders && GOWORK=off go test ./...
cd services/wallet-ledger && GOWORK=off go test ./...
```

## Developing across every module at once

```sh
go build ./...   # from the repo root — go.work makes this one multi-module workspace
go test ./...
```

If your Go toolchain's workspace mode ever fails to resolve a sibling
`pkg/*` module (it did, once, on the toolchain this kit was first built
with — see `services/example-orders/go.mod`'s `replace` block), every
module also builds and tests correctly in isolation with
`GOWORK=off`, exactly as CI runs it:

```sh
cd pkg/money && GOWORK=off go test ./...
cd services/example-orders && GOWORK=off go test ./...
```

## Frontend and BFF (`web/`)

```sh
cd web && pnpm install
pnpm --filter @fintech-kit/bff dev    # Apollo Server on :4000, needs both Go APIs up
pnpm --filter @fintech-kit/web dev    # Vite on :5173, mocked by default — no BFF needed
```

`web/` is its own pnpm + Turborepo monorepo, separate from the Go
`go.work` above: `apps/bff` (Node/TypeScript, Apollo Server, resolvers
over `@connectrpc/connect-node` clients generated straight from
`proto/`), `apps/web` (the React frontend), and
`packages/graphql-schema` (`schema.graphql` — the one contract both
depend on). The schema was written and committed before either app had
a single resolver or screen, specifically so they could be built in
decoupled sequence: `apps/bff`'s resolvers against the real Go
services, `apps/web`'s screens against an MSW mock implementing the
same schema — see ADR 0012 and ADR 0013 for why, and each app's own
README for how to run it. `make proto-ts` regenerates the BFF's
TypeScript client after a `.proto` change, the same way `make proto-go`
does for the Go side.

## "It builds and the tests pass" is not "the distributed system works"

Every unit test in this kit — including the ones for Kafka-consuming
code — runs against `events.InMemoryBroker`/`events.InMemoryInbox`:
fast, deterministic, and blind to anything that only happens with a
real broker. ADR 0011's cross-service choreography shipped with every
test green and still didn't work the first time it ran against a real
`docker compose up`: a consumer group that joins a topic before that
topic has ever had a message gets assigned zero partitions by
`segmentio/kafka-go`, and — without `WatchPartitionChanges: true`,
which `pkg/broker/kafka.Consumer` didn't set — never notices once the
topic exists and starts getting messages. No error, no log line, the
order just sits `Pending` forever. Finding it took placing a real
order against the real Compose stack and watching nothing happen,
not reading any test output.

The lesson this kit draws from that, concretely: after a change that
touches `pkg/broker/kafka`, an outbox relay, or anything consuming a
topic for the first time, bring up `docker compose -f docker-compose.yml
-f docker-compose.cqrs.yml up --build` from a clean `down -v` and drive
the real flow through curl before calling it done — `go test ./...`
passing is necessary, never sufficient, for anything that crosses a
process boundary this kit's in-memory fakes can't reproduce.

## Architecture Decision Records

- [0001 — Hexagonal architecture, one direction of dependency](docs/adr/0001-hexagonal-architecture.md)
- [0002 — Money is a fixed-point decimal type, never float64](docs/adr/0002-money-as-decimal.md)
- [0003 — Transactional outbox and inbox instead of dual writes](docs/adr/0003-outbox-inbox-pattern.md)
- [0004 — Single-cluster ECS on EC2 as the default, Fargate/EKS as a documented scale-up path](docs/adr/0004-compute-strategy.md)
- [0005 — A public golden-path kit, and a private platform repo that consumes it](docs/adr/0005-dual-repo-strategy.md)
- [0006 — Every optional piece ships on by default, and is removable by construction](docs/adr/0006-removability-by-construction.md)
- [0007 — Optimistic concurrency, a distributed lock, or a unique constraint — picked per access pattern](docs/adr/0007-optimistic-vs-pessimistic-concurrency.md)
- [0008 — A separate, eventually-consistent read model for wallet-ledger's transaction search](docs/adr/0008-cqrs-read-model-elasticsearch.md)
- [0009 — Saga compensation on an append-only ledger is a reversal, never a mutation](docs/adr/0009-saga-compensation-is-reversal-not-mutation.md)
- [0010 — Protobuf + ConnectRPC as the internal synchronous transport, alongside REST — and a BFF speaking GraphQL at the edge](docs/adr/0010-connectrpc-protobuf-internal-sync.md)
- [0011 — A cross-service checkout — wallet-paid orders, settled asynchronously via Kafka choreography](docs/adr/0011-cross-service-checkout-choreography.md)
- [0012 — BFF package layout — schema-first contract, DataLoader over ConnectRPC](docs/adr/0012-bff-schema-first-dataloader.md)
- [0013 — One pnpm + Turborepo monorepo for web/, mocked against the schema until the BFF is real](docs/adr/0013-frontend-monorepo-schema-mocking.md)

## What's deliberately not here

- A single, shared Postgres instance across both services. Each
  service gets its own database, even in `docker-compose.yml` — a
  shared instance could still make sense for a small team's real
  deployment, but this kit keeps the boundary explicit so copying one
  service out never means first untangling it from the other's schema.
- A `/login` route. Both services' own `_test.go` files mint a token
  directly via `pkg/auth.TokenIssuer` rather than going through HTTP —
  a real platform repo would add a real login/registration flow backed
  by the same package.
- `terraform apply`. The modules and environments under
  `infra/terraform` are designed and `terraform validate`-clean (CI
  checks this on every PR), never applied by this repo or its CI — see
  ADR 0004 and `infra/terraform/README.md` for why, and for what
  applying any of it for real needs: a VPC (this kit brings none), a
  `core-global` bootstrap run once by hand, and real
  `backend.hcl`/`terraform.tfvars` filled in from each environment's
  own `.example` file.
- A network (VPC/subnet) module. Every environment takes `vpc_id` and
  `subnet_ids` as plain input variables — bring your own VPC, managed
  however the rest of your AWS account already manages one.

## License

MIT — see [LICENSE](LICENSE).
