# ADR 0010: Protobuf + ConnectRPC as the internal synchronous transport, alongside REST — and a BFF speaking GraphQL at the edge

## Status

Accepted.

## Context

Both services exposed only REST+JSON. That is a fine public contract,
but it is not the contract a BFF, or a future third service calling
either of these two synchronously, should have to speak: REST has no
schema a client generator can produce a typed client from, no
built-in streaming, and "the same error shape on every endpoint" is a
convention this kit enforces by hand (`pkg/apierrors`) rather than
something the transport carries for free. A frontend-facing BFF has
the opposite problem: it needs to compose data from both services —
sometimes nested, sometimes one field per item in a list — in whatever
shape a given screen needs, which is exactly what GraphQL is for and
exactly what a fixed REST response shape resists.

## Decision

Three transports, one per edge, matching this kit's overall
communication plan:

- **Frontend ↔ BFF: GraphQL over HTTP.** The BFF (Node.js/TypeScript,
  Apollo Server) is the only thing the frontend ever calls, and the
  only thing that ever assembles a cross-service response — see the
  BFF's own README once it exists for the DataLoader pattern that
  keeps that composition from becoming N+1 calls to the services
  behind it.
- **BFF ↔ service, and service ↔ service: protobuf + ConnectRPC.**
  Each service's contract is defined once, in `proto/<service>/v1/*.proto`
  at the repo root — never inside a service's own module — and
  generates two things from the same source: a Go server implementation
  (straight into that service's own module, via `make proto-go`) and,
  later, a TypeScript client for the BFF (via `@connectrpc/connect-node`,
  from the same `.proto` files). One schema, multiple languages
  generated from it, zero hand-written client/server boilerplate
  drifting apart.
- **Anything async: Kafka**, unchanged from ADR 0003/0008 — this ADR
  only concerns synchronous calls.

**ConnectRPC is a second inbound adapter, never a replacement for
REST.** Each service's `internal/adapters/inbound/connect` package
implements the generated `XxxServiceHandler` interface by calling the
exact same use cases `internal/adapters/inbound/http` already calls —
both are thin translation layers over one application layer, mounted
side by side on the same `chi.Router` in `cmd/api/main.go` (ConnectRPC
handlers are themselves `net/http.Handler`s, mounted via `router.Mount`).
REST stays as the directly-curlable, documented path; ConnectRPC is
what the BFF and any other service actually use. Removing either later
is deleting one package and one `router.Mount` call, never touching a
use case (ADR 0006).

**Errors carry the same (code, message) over both transports.**
`pkg/apierrors.Error` stays transport-agnostic (no connectrpc.com/connect
import) and gets one translation function per service's connect
package (`toConnectError`), which maps `Kind` to the matching
`connect.Code` and attaches the `Code`/`Message` as a
`common.v1.ErrorDetail` — a tiny shared proto message, generated into
each service's own tree (never a shared Go module, the same rule every
other generated type follows). A caller reads the exact same
`"INSUFFICIENT_FUNDS"` either way: parsed from a REST JSON body's
`error.code`, or from a ConnectRPC error's structured detail — never
by parsing the RPC status's free-text message.

**Auth is one interceptor per service**, mirroring `pkg/auth.Middleware`'s
asymmetric rule (not every RPC needs a caller) rather than wrapping
the whole ConnectRPC handler uniformly: `AuthInterceptor` checks the
called procedure's name against a `map[string]bool` of which
procedures require a token, exactly matching each service's own
`Routes` method's per-route `r.With(authMiddleware)` choices.
`pkg/auth.WithClaims` (new, exported alongside the existing
`FromContext`) is the one function either transport's auth code calls
to populate the context — so the two transports can never check a
caller's identity two different ways.

## Consequences

- A contract change (a new field, a new RPC) is written once, in
  `proto/`, and `make proto-go` regenerates both services' Go code —
  CI's `proto` job fails the build if generated code doesn't match
  what's committed, so "I edited the .proto but forgot to regenerate"
  is caught, not shipped.
- `buf breaking` (CI's `proto` job, and `make proto-breaking` locally)
  runs against the last state on `main`, so an accidental wire-breaking
  change to a request/response message is caught before merge — a
  guarantee REST's hand-maintained JSON shapes never had in this kit.
- Each service now has two inbound adapters, two sets of tests
  (`internal/adapters/inbound/http` and `internal/adapters/inbound/connect`)
  proving they agree. This is deliberate duplication of adapter code
  (never of business logic — both call the same use cases) in exchange
  for never forcing every caller onto the same transport.
- The BFF (not yet built) is unable to call either service any way
  other than ConnectRPC — this is intentional: the BFF is the one
  component in this kit's architecture explicitly meant to prove the
  schema-first contract is real, by never touching REST at all.
