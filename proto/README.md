# proto

The ConnectRPC contract source for this kit's synchronous, internal
transport (ADR 0010) — not a Go module, not generated code, just the
`.proto` schema every generated client/server comes from.

```
proto/
  buf.yaml                             lint + breaking-change config
  buf.gen.orders-go.yaml                generates orders.v1 into example-orders' own module
  buf.gen.wallet-go.yaml                generates wallet.v1 into wallet-ledger's own module
  buf.gen.orders-wallet-client-go.yaml  generates wallet.v1's *client* side into
                                        example-orders' own module — ADR 0011's
                                        reconciliation sweep, the one place
                                        example-orders calls wallet-ledger directly
  common/v1/common.proto   ErrorDetail — the (code, message) every
                           service's connect adapter attaches to an
                           RPC error
  orders/v1/orders.proto   example-orders' contract
  wallet/v1/wallet.proto   wallet-ledger's contract
```

## Regenerating

```sh
make proto-lint      # from the repo root
make proto-breaking  # against main's last state of proto/
make proto-go        # regenerates both services' gen/ trees
```

CI's `proto` job runs all three and additionally fails the build if
`make proto-go`'s output differs from what is committed — a `.proto`
change without a matching regeneration is a CI failure, not a
runtime surprise.

## Why generated code lives inside each service, not in `proto/` or a shared module

Every other generated artifact in this kit (Go, and later TypeScript
for the BFF) is generated straight into the consumer that needs it —
`services/example-orders/internal/adapters/inbound/connect/gen/`,
`services/wallet-ledger/internal/adapters/inbound/connect/gen/`, and
eventually the BFF's own codegen directory — never into a new shared
package. This keeps the module-per-service boundary this kit already
has (ADR 0001) intact: nothing about adding ConnectRPC changes which
Go module imports which.

`wallet.v1` is generated into *two* Go modules —
`services/wallet-ledger` (the handler side) and, for ADR 0011's
reconciliation sweep, `services/example-orders` (the client side
only). `wallet.proto`'s own `go_package` can only name one of them as
its default; `buf.gen.orders-wallet-client-go.yaml`'s `M` overrides
(`Mwallet/v1/wallet.proto=...`, `Mcommon/v1/common.proto=...`) redirect
just that one generation's cross-file imports to example-orders' own
path instead — the standard protobuf idiom for "one schema, generated
into a module that isn't the one named in the file," not a change to
the contract itself.

## Removing this

A project with no use for ConnectRPC (only REST, or a different RPC
framework entirely):

1. Delete `proto/` and this file.
2. Delete each service's `internal/adapters/inbound/connect/`
   directory, including its generated `gen/` subtree.
3. Delete the `router.Mount(connectPath, ...)` call and its
   surrounding wiring in each service's `cmd/api/main.go` — the REST
   adapter and every use case are untouched, since ConnectRPC only
   ever called them, never the reverse (ADR 0006).
4. Drop the `proto` job from `.github/workflows/ci.yml` and the
   `proto-*` targets from the root `Makefile`.

Removing ConnectRPC from one service only (keeping it on the other)
is the same four steps, scoped to that one service plus leaving
`proto/`'s other service's `.proto` file and `buf.gen.*.yaml` alone.
