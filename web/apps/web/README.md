# Frontend — React + TypeScript, built against the schema, not a running BFF

Three screens over Apollo Client: create an order, look up several
orders' status in one batched request, and operate a wallet (open,
deposit, withdraw, transfer, and the strongly-consistent-statement vs.
eventually-consistent-transactions split from ADR 0008). See ADR 0012
for why the schema came first and ADR 0013 for how this app builds
independently of `apps/bff`.

## Running it

```sh
pnpm install   # once, from web/
pnpm --filter @fintech-kit/web dev
```

Opens on `http://localhost:5173` with mocks on by default (`src/mocks/handlers.ts`,
via MSW) — every screen works with no other service running. Point it
at a real BFF instead:

```sh
VITE_USE_MOCKS=false VITE_BFF_URL=http://localhost:4000 pnpm --filter @fintech-kit/web dev
```

## Regenerating typed hooks

```sh
pnpm --filter @fintech-kit/web codegen
```

Reads `../../packages/graphql-schema/schema.graphql` and every
`.graphql` file under `src/graphql/`, no server needed — writes
`src/generated/graphql.tsx` (committed, same rule as every other
generated-code tree in this kit).

## Layout

```
src/
  graphql/        *.graphql operation documents — the only files a screen's data needs touches
  generated/      graphql-codegen output: typed hooks, one per operation
  mocks/          MSW handlers implementing the schema against an in-memory model (ADR 0013)
  pages/          the three screens
  apollo-client.ts, main.tsx, App.tsx
```

## What's deliberately not here

- **A design system or styling library.** Inline styles only — this
  kit's point is the data layer (GraphQL contract, DataLoader
  batching, CQRS-vs-ledger reads), not a production UI.
- **Any direct import of `apps/bff`'s code.** The schema package is
  the only thing shared; see ADR 0013.
