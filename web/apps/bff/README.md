# BFF — GraphQL at the edge, ConnectRPC underneath

The one thing the frontend ever calls. Node.js/TypeScript, Apollo
Server, resolvers over `@connectrpc/connect-node` clients generated
straight from `proto/orders/v1` and `proto/wallet/v1` (ADR 0010). See
ADR 0012 for why the schema is written before any resolver, and why
`Query.orders` batches through a `DataLoader` even though neither
service exposes a bulk read.

## Layout

```
src/
  gen/           generated TS message types + service descriptors (`make proto-ts`, committed)
  connect/       one createClient() per service, thin wrappers around the generated descriptor
  loaders/       DataLoader instances — batching/de-duplication for the GraphQL layer
  resolvers/     Query/Mutation resolvers + the Go-string-enum → GraphQL-enum mappers
  context.ts     per-request context: both clients + the order loader
  server.ts      Apollo Server entrypoint
```

The schema itself lives one level up, in
`../../packages/graphql-schema/schema.graphql` — a separate workspace
package so `apps/web` can depend on the exact same file for codegen
without depending on the BFF.

## Running it

Needs example-orders and wallet-ledger's APIs reachable — the
easiest way is the repo root's golden path:

```sh
docker compose up -d example-orders-api wallet-ledger-api
pnpm --filter @fintech-kit/bff dev
```

Defaults to the compose stack's host-exposed ports (`ORDERS_SERVICE_URL`
`http://localhost:28380`, `WALLET_SERVICE_URL` `http://localhost:28381`);
override either env var to point at something else.

## Regenerating the ConnectRPC client

A `.proto` change in `proto/orders/v1` or `proto/wallet/v1` needs:

```sh
make proto-ts   # from the repo root; needs `pnpm install` in web/ first
```

CI's `proto` job fails if this produces a diff against what's
committed — the same rule ADR 0010 already enforces for the Go side.

## What's deliberately not here

- **No REST fallback.** The BFF only ever speaks ConnectRPC to either
  service — see ADR 0010's last bullet on why that's intentional.
- **No persistent client-side cache inside the BFF itself.** The
  `DataLoader` instances are per-request; nothing here is a
  second source of truth for order or wallet state.
