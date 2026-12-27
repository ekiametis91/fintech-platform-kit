# go-fintech-saas-kit

A golden-path template for fintech-grade Go services: hexagonal
architecture, money as fixed-point decimal (never `float64`), the
transactional outbox/inbox pattern, retries with full-jitter backoff,
circuit breakers, Redis distributed locks with an ownership token, and
short-lived JWTs with refresh-token rotation that detects reuse.

It exists to be forked, not installed: fork it, delete
`services/example-orders`'s fictional domain, build your own, keep the
`pkg/*` libraries.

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

See `docs/adr/` for the reasoning behind each one.

## Layout

```
pkg/
  money/            Money as shopspring/decimal, never float64. ADR 0002.
  observability/    slog + OTel tracing + RED metrics helper.
  resilience/       Retry (exponential backoff, full jitter) + circuit breaker.
  concurrency/
    redislock/       Redis distributed lock: TTL + ownership token, Lua-atomic release/extend.
  events/           Outbox/inbox ports + an in-memory reference implementation. ADR 0003.
  auth/             Short-lived JWT + refresh-token rotation with reuse detection.

services/
  example-orders/   The one demonstration service, wiring every pkg/* above
                     into a hexagonal layout. Fictional domain, on purpose. ADR 0001.

infra/terraform/    Cloud-agnostic-named modules, AWS as the reference
                     implementation; a sandbox and a prod environment
                     wiring them together. terraform validate-clean,
                     never applied by this repo. See its own README.

.github/workflows/  CI: lint, test, build, security scan.
docs/adr/           Why each decision was made, including the one you'll
                     disagree with.
```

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

## Running the example service

```sh
# a Redis instance is the only runtime dependency (the idempotency lock)
docker run -d --rm -p 6379:6379 redis:7-alpine

cd services/example-orders
JWT_SECRET=dev-secret-at-least-32-bytes-long go run ./cmd/api
```

Then, in another terminal, mint yourself a token the same way the
service's own tests do (there's no `/login` route in this demo — a
real platform repo would add one, backed by `pkg/auth`), or run the
service's test suite instead, which exercises the whole HTTP path
end to end without any of that setup:

```sh
GOWORK=off go test ./...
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

## Architecture Decision Records

- [0001 — Hexagonal architecture, one direction of dependency](docs/adr/0001-hexagonal-architecture.md)
- [0002 — Money is a fixed-point decimal type, never float64](docs/adr/0002-money-as-decimal.md)
- [0003 — Transactional outbox and inbox instead of dual writes](docs/adr/0003-outbox-inbox-pattern.md)
- [0004 — Single-cluster ECS on EC2 as the default, Fargate/EKS as a documented scale-up path](docs/adr/0004-compute-strategy.md)
- [0005 — A public golden-path kit, and a private platform repo that consumes it](docs/adr/0005-dual-repo-strategy.md)

## What's deliberately not here

- A Postgres adapter for `services/example-orders`. The ports
  (`OrderRepository`, `PaymentGateway`) are designed for one; writing
  it (pgx + sqlc, a migration under `services/example-orders/migrations`)
  is the natural first exercise for a fork of this kit, and is left
  unimplemented rather than shipped half-tested.
- A production-grade outbox relay process. `pkg/events` defines the
  port and an in-memory reference implementation; the background
  worker that actually polls and publishes is specific enough to a
  real broker (SQS, Kafka, NATS) that this kit doesn't pick one for
  you.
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
