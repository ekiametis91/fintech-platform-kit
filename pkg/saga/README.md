# saga

An ordered sequence of steps, each with its own compensation, rolled
back in reverse order the moment one fails.

```go
err := saga.Run(ctx, []saga.Step{
    {Name: "debit-source-wallet", Execute: debitSource, Compensate: reverseDebit},
    {Name: "credit-destination-wallet", Execute: creditDestination, Compensate: reverseCredit},
})
```

This package has no opinion on what compensating a step means — on an
append-only ledger, that should be "append a reversing entry," never
"delete or mutate the original one." See `services/wallet-ledger`'s own
docs and this kit's ADR on the subject for that reasoning; this package
just calls the `Compensate` func you gave it.

## Removing this

Not every service needs multi-step compensation — most don't.
`pkg/saga` is its own Go module with no dependents inside `pkg/*`
itself; a fork that doesn't need it can delete the directory and drop
its line from `go.work` and the root `Makefile`'s `MODULES` list with
no effect on anything else in this kit.
