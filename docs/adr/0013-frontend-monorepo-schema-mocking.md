# ADR 0013: One pnpm + Turborepo monorepo for web/, mocked against the schema until the BFF is real

## Status

Accepted.

## Context

ADR 0012 put the GraphQL schema contract first so `apps/bff` and
`apps/web` could be built in decoupled sequence instead of the
frontend waiting on a real resolver. Two things that decision didn't
settle on its own:

- **Where does the frontend live, and how does it share tooling with
  the BFF?** Both are Node/TypeScript; a second, separate repo (or
  even a separate package manager setup) for the frontend would mean
  duplicating `tsconfig` conventions, CI wiring, and the one thing
  that actually has to be shared — `schema.graphql` itself.
- **What does "built against the schema, not a running BFF" actually
  run as, day to day?** A schema file alone doesn't serve HTTP
  responses; the frontend's dev server needs something answering
  `http://localhost:4000` that behaves like the eventual BFF.

## Decision

**`web/` is one pnpm workspace, driven by Turborepo** —
`apps/bff`, `apps/web`, and `packages/graphql-schema` (ADR 0012's
contract package) as its three workspace members, `web/tsconfig.base.json`
as the one shared compiler config every package extends. Not a second
git repo, not a second CI pipeline: one `pnpm install` at `web/`,
`pnpm --filter <name> <script>` to target one package, `turbo run
<task>` to run a task across every package that defines it, with
dependency-aware caching (a `codegen` task runs before `build`/
`typecheck`, per `web/turbo.json`).

**MSW (Mock Service Worker) intercepts GraphQL requests in the
browser, keyed off the same generated `*Document` consts the real
`useQuery`/`useMutation` hooks call.** `apps/web/src/mocks/handlers.ts`
implements every operation in `schema.graphql` against a small
in-memory model (orders and wallets keyed by a monotonic id) — not
static fixtures, so a screen that creates a wallet and then deposits
into it sees its own write reflected, the same shape of behavior a
real BFF would produce. `main.tsx` starts the mock worker by default
(`VITE_USE_MOCKS=false` to turn it off) and only then renders the app,
so every screen in `apps/web` is built, clicked through, and tested
against this mock from the start — never against a hand-waved "the
BFF will return something like this."

**Codegen targets Apollo Client v3, not v4, as of this writing.**
`@graphql-codegen/typescript-react-apollo` (the plugin generating
`src/generated/graphql.tsx`'s hooks) still imports `useQuery`/
`useMutation` and their option types from the top-level `@apollo/client`
export — exactly what v3 provides. Apollo Client v4 moved the React
bindings to a separate `@apollo/client/react` entry point and renamed
several option types; the codegen plugin hasn't followed yet, and
generated code built against v4 fails to typecheck (`MutationHookOptions`,
`useQuery`, etc. no longer exist on the old import path — this was
caught by running `tsc --noEmit` immediately after first wiring the
two together, not assumed to work from either package's own docs).
`apps/web/src/apollo-client.ts` documents the pin inline so the next
change to either dependency re-checks this.

**`typescript-operations` runs without a separate `typescript` plugin
in the same codegen output.** Running both in one `generates` target
produced two conflicting declarations of every input type and enum
(`Duplicate identifier 'CreateOrderInput'`, `Enum declarations can
only merge with namespace or other enum declarations`) — caught the
same way, by actually running `tsc --noEmit` on the generated file
rather than trusting that the combination "looked standard."
`typescript-operations` alone already emits every schema type an
operation touches; `apps/web/codegen.ts` reflects that.

## Consequences

- `apps/web` never imports from `apps/bff`, and `apps/bff` never
  imports from `apps/web` — the only thing either depends on is
  `@fintech-kit/graphql-schema`, so the two can be worked on, reviewed,
  and even deployed on entirely different schedules.
- Swapping the mock for the real BFF is `VITE_USE_MOCKS=false` plus
  `VITE_BFF_URL` pointed at a running `apps/bff` — no screen's own
  code changes, because both the mock and the real resolver answer the
  exact same operations over the exact same GraphQL shape.
- The mock model is deliberately small (no persistence, no multi-tab
  sync, resets on every full page load) — it exists to develop and
  demo screens, not to replace `apps/bff`'s own tests or a real
  integration test against the Go services. Nothing here is asserted
  to match example-orders/wallet-ledger's actual business rules beyond
  the shapes already pinned down in ADR 0012 (no line items on an
  `Order`, `Transfer` returning no balances, and so on).
