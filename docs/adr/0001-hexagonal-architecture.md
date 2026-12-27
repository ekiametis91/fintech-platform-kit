# ADR 0001: Hexagonal architecture, one direction of dependency

## Status

Accepted.

## Context

A service that starts simple tends to grow its HTTP handlers, SQL
queries and business rules into the same functions. That is cheap at
first and expensive forever after: a rule can't be unit-tested without
a real database, swapping Postgres for anything else means rewriting
the business logic that happens to live next to the queries, and a
second delivery mechanism (a queue consumer, a gRPC endpoint) means
copy-pasting the rule again.

## Decision

Every service in this kit is laid out in four layers, and the
dependency arrow points one way only:

```
adapters (inbound: http, grpc, queue consumer)
    -> application (use cases)
        -> domain (entities, invariants)
    <- adapters (outbound: postgres, redis, a payment gateway's SDK)
       (via ports defined in application/ports)
```

- `domain` knows nothing outside itself. No framework import, no SQL,
  no HTTP status code.
- `application/ports` declares interfaces: what a use case needs from
  the outside world (`OrderRepository`, `PaymentGateway`). It imports
  `domain`, nothing else.
- `application/usecases` implements the actual business flows,
  depending only on `domain` and `application/ports` — never on a
  concrete adapter, not even the in-memory one the demo wires by
  default.
- `adapters/inbound/*` and `adapters/outbound/*` are the only places
  allowed to import a framework, a driver, or an SDK. An inbound
  adapter calls a use case; an outbound adapter implements a port.

The one rule that makes this enforceable in review, not just in
intent: **an adapter package may import `ports` and `domain`; nothing
in `domain` or `application` may import an adapter package.** If a use
case ever needs to import `adapters/outbound/postgres`, the port is
missing a method, not the import path.

## Consequences

- A use case's tests run against the in-memory adapters, with no
  database, no network — see `services/example-orders`'s own test
  suite.
- Swapping an adapter (an in-memory `OrderRepository` for a Postgres
  one) never touches `domain` or `application`.
- The cost: more files, more interfaces, than a single `handlers.go`
  would need for a trivial CRUD service. This kit is deliberately
  aimed at services where that cost pays for itself — ones with real
  business rules and more than one way in or out.
