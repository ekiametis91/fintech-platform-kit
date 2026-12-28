# ADR 0012: BFF package layout — schema-first contract, DataLoader over ConnectRPC

## Status

Accepted.

## Context

ADR 0010 already decided GraphQL at the Frontend↔BFF edge and
ConnectRPC underneath it, and deferred the BFF's own internal design
to "its own README once it exists." Two things forced a concrete
answer before any resolver was written:

- **The frontend and the BFF needed to stop blocking each other.**
  A GraphQL server with no schema until someone writes resolvers means
  the frontend has nothing to build against until the BFF is "done,"
  which defeats the point of having two independently-movable pieces
  behind one contract.
- **Neither example-orders nor wallet-ledger exposes a batch read.**
  `GetOrder` and the wallet reads are one-id-in, one-result-out. A
  screen that needs several orders at once (an order-history list)
  either waits on N sequential ConnectRPC calls per GraphQL request,
  or the BFF does something about it.

## Decision

**The GraphQL SDL file is the contract, committed before any resolver.**
`web/packages/graphql-schema/schema.graphql` is a workspace package on
its own, imported by both `apps/bff` (as the server's `typeDefs`) and
`apps/web` (as the input to `graphql-codegen`). It is hand-written to
match exactly what `orders.v1`/`wallet.v1` actually return — not an
idealized shape invented for the demo. Three places this mattered in
practice:

- `orders.v1.Order` carries no line items in the response (only the
  request does), so GraphQL's `Order` type has none either.
- `wallet.v1.TransferResponse` is empty; `Mutation.transfer` returns a
  plain `Boolean`, and a screen wanting the post-transfer balances
  re-reads `walletStatement`, same as any other caller would have to.
- `wallet.v1.Transaction` has no timestamp field on the wire; the
  GraphQL `Transaction` type doesn't invent one.

**DataLoader batches by calling the single-item RPC N times in
parallel, not by finding a batch endpoint that doesn't exist.**
`Query.orders(ids: [ID!]!)` is resolved through one `DataLoader`
instance per request whose batch function is
`Promise.all(ids.map(id => ordersClient.getOrder({ id })))`. This is
the ordinary, well-documented shape of a DataLoader batch function
when the backend has no bulk API: the win is per-request
de-duplication (the same id requested twice in one query is fetched
once) and concurrent dispatch (N calls in flight together, not N
sequential `await`s in a loop) — not a single wire call. A kit that
only ever showed DataLoader batching against a backend that already
had a bulk endpoint would be demonstrating the easy case; this is the
common one.

**TypeScript codegen is `protoc-gen-es` v2 alone — no separate Connect
plugin.** Connect-ES v2 generates a `GenService` descriptor straight
from `protoc-gen-es`, and `@connectrpc/connect`'s
`createClient(ServiceType, transport)` builds a typed client from
that descriptor directly; the separate `protoc-gen-connect-es` plugin
only exists for the v1 line and pins `@connectrpc/connect@1.x`, so it
has no role once the runtime is on `@connectrpc/connect@2.x`.
`proto/buf.gen.ts.yaml` runs one plugin, not two.

**One ConnectRPC client per service, built fresh per request, scoped
to the GraphQL context** — `apps/bff/src/context.ts` constructs
`ordersClient`/`walletClient` (via `@connectrpc/connect-node`'s
Node HTTP/2 transport) and the two `DataLoader`s, and hands them to
every resolver through Apollo Server's per-request `context` function.
No module-level singleton client, so a test can swap in a stub
transport without reaching into global state.

**Resolvers are a thin translation layer, same rule as every Go
adapter in this kit.** A resolver converts a GraphQL input to a
ConnectRPC request, calls the client (or loader), and maps the
response back — no business logic, no validation beyond what the
generated TypeScript types already enforce. Anything a use case would
need to decide lives in the Go service, not here.

## Consequences

- The frontend can run `graphql-codegen` and build every screen
  against mocked resolvers the moment `schema.graphql` is committed —
  it never has to wait for `apps/bff` to have a single working
  resolver, which is the whole point of doing the schema first (see
  the repo root README's section on building the BFF and the frontend
  in decoupled sequence).
- Changing what a screen can ask for is a schema diff plus a resolver
  diff, reviewed together; changing what a service can do is a
  `.proto` diff in `proto/`, regenerated into both the Go service and
  the BFF's TypeScript client by the same `buf generate` step ADR 0010
  already established — one source of truth either way, never a
  second hand-maintained copy of a message shape.
- A batch RPC added to either service later (say, a real
  `ListOrders`) is a drop-in replacement for one `DataLoader`'s batch
  function, with no change to the GraphQL schema or to any resolver
  that calls it — the N-parallel-calls version and the one-bulk-call
  version satisfy the exact same `DataLoader` interface.
