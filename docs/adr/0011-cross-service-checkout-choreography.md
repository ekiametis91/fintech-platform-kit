# ADR 0011: A cross-service checkout — wallet-paid orders, settled asynchronously via Kafka choreography

## Status

Accepted.

## Context

example-orders and wallet-ledger have existed side by side since this
kit's second service was added, but nothing actually connected them:
each publishes its own domain events, each has its own outbox relay,
and neither has ever consumed the other's topic. That leaves one of
this kit's own stated goals unmet — showing a *cross-domain* flow, not
just two unrelated services that happen to share patterns.

A checkout paid from a wallet balance is the natural candidate: it is
a real dependency between two bounded contexts (an order's payment
outcome depends on another service's money-moving state machine), and
it exercises the outbox/inbox machinery (ADR 0003) for something it
was never exercised for before — a service *consuming* an event, not
only producing and relaying one.

Two ways to connect them were on the table. A synchronous ConnectRPC
call from example-orders to wallet-ledger (ADR 0010 already wires that
transport) would make CreateOrder block on wallet-ledger being up,
reachable, and fast — the same coupling this kit's whole outbox/Kafka
story exists to avoid. **Choreography** — each service reacting to the
other's events, with no service aware the other is even involved,
beyond the event contract — keeps that independence: example-orders
never calls wallet-ledger, never knows if it is healthy, and a wallet
debit that takes an extra seven seconds under load never makes
CreateOrder slower than it already is for every other order.

## Decision

**`CreateOrderRequest.wallet_id` (optional) picks the payment path.**
Empty — unchanged, synchronous `PaymentGateway.Charge`, exactly as
before ADR 0011. Set — `CreateOrderUseCase.Execute` skips the gateway
entirely and saves the order genuinely `Pending`, with `OrderCreated`
on the outbox carrying `wallet_id`. Both paths are the same use case,
same endpoint, same proto message — a caller picks per request, and
every order created before this ADR behaves exactly as it always did.

**The choreography, in order:**

1. example-orders' relay publishes `OrderCreated` (with `wallet_id`)
   to `example-orders.events`, as it always has.
2. wallet-ledger's new `internal/settlement` consumer reads that
   topic. An event with an empty `wallet_id` is skipped (that order
   paid through the gateway — none of wallet-ledger's business). One
   with a `wallet_id` set is a withdrawal request: it calls the exact
   same `WithdrawUseCase.Execute` the REST/ConnectRPC handlers call,
   with the idempotency key `order-settlement:<order id>` — so a
   redelivered event (Kafka's at-least-once, not an edge case but the
   normal case) reuses `WithdrawUseCase`'s own idempotency-key
   handling instead of needing a second dedupe mechanism for the money
   movement itself.
3. Whatever happens — debited, or rejected for insufficient funds, an
   unknown wallet, or a fraud-check denial — is *not* an error from
   this consumer's point of view. It is the expected range of answers
   to "can this order be paid for," and it is reported back as
   `OrderPaymentSettled{order_id, outcome, reason}` on wallet-ledger's
   own outbox. Only a genuinely unexpected failure (the database is
   down, the broker won't accept the publish) is left unprocessed, for
   Kafka to redeliver.
4. example-orders' mirroring `internal/settlement` consumer reads
   `wallet-ledger.events`, and calls the new `SettleOrderUseCase` —
   `Confirm()` or `Fail()` on the order `OrderPaymentSettled` names,
   through the same save-and-outbox-write path (`persistOrder`, a
   function now, not a method, shared with `CreateOrderUseCase`) that
   every other order status change already uses.

**Neither service's event struct is shared.** wallet-ledger's
`internal/settlement` declares its own small `orderCreated` struct —
only the fields it needs — decoding example-orders' JSON payload by
field name; example-orders' `internal/settlement` does the same for
`orderPaymentSettled`. Two Go modules, two independent views of one
wire contract, the same rule ADR 0001 already applies to everything
else cross-service in this kit. A proto-defined contract (ADR 0010)
would remove this duplication, at the cost of coupling two services'
*async* events to the same generated types their *sync* RPCs use for
an unrelated reason — not a trade this kit makes for one flow.

**A standalone outbox write, outside any use case's transaction.**
`WithdrawUseCase.Execute` already commits its own transaction before
returning; the `OrderPaymentSettled` write happens after, so it cannot
join it. `postgres.Outbox.Write` now accepts `tx == nil` as a
deliberate second mode — insert straight against the pool, since one
`INSERT` is already atomic on its own — the same relaxation
`postgres.Inbox` already took for `AlreadyProcessed`/`MarkProcessed`,
for the identical reason: nothing left open to join.

**Reconciliation: the one gap at-least-once redelivery doesn't cover.**
Kafka redelivers a message the handler failed to process, but nothing
redelivers a message that was never produced, or never reaches the
topic at all — a long enough outage, a bug that silently drops a
publish, anything where there is no message sitting in Kafka to retry
in the first place. An order stuck `Pending` for that reason would
otherwise stay stuck forever. example-orders' new `internal/reconcile`
sweeps for exactly this: every wallet-paid order `Pending` longer than
a threshold (five minutes, by default — comfortably past how long the
choreography ever actually takes), resolved by calling wallet-ledger
directly, synchronously, over ConnectRPC — the one place in this kit's
whole choreography a service calls another rather than reacting to
its events, and exactly what ADR 0010's synchronous transport exists
for. The call reuses the identical idempotency key
(`order-settlement:<order id>`) the async path would have used, which
is what makes it safe regardless of how far the original attempt got:
if wallet-ledger already debited the wallet (and only the confirmation
back to example-orders was lost), `WithdrawUseCase`'s own idempotency
handling returns the wallet's current state with no error, read here
as "paid"; if wallet-ledger never saw the order at all, this call
performs the real withdrawal for the first time. Either way, the
reconciler then calls the exact same `SettleOrderUseCase` the Kafka
consumer calls — there is no second, parallel way an order gets
confirmed or failed, only a second way of triggering the same one.

## Consequences

- This is the first thing in this kit with **no credible in-memory
  fallback.** `docker-compose.cqrs.yml` gains
  `wallet-ledger-settlement-consumer` and
  `example-orders-settlement-consumer` — real services, each with its
  own `cmd/settlement-consumer` binary, each requiring `DATABASE_URL`
  and `KAFKA_BROKERS` to even start. There is no "no Kafka" story for
  a binary whose entire job is reading a Kafka topic, unlike every
  other adapter in this kit that falls back to memory/logging.
- example-orders gains its first consumer, and with it, its first
  `inbox_processed` table (migration `0002_wallet_settlement.sql`) and
  its first `postgres.Inbox` adapter — mirroring wallet-ledger's own,
  which existed already for its projector.
- **A real infrastructure bug, not a logic bug, surfaced only by
  running the full Compose stack end to end** — not by any unit test,
  which runs against `events.InMemoryBroker` and has no such failure
  mode to reproduce: `pkg/broker/kafka.Consumer.Subscribe` discovers a
  topic's partitions once, at startup. A consumer group that joins
  before its topic has ever had a message (every fresh `docker compose
  up`, and any consumer whose producer hasn't written yet) gets
  assigned zero partitions and stays that way *forever* — the topic
  gets created later, gets messages, and the already-running consumer
  never notices, with no error and no log line to say why. The fix is
  one field: `WatchPartitionChanges: true` on the reader config — but
  finding it took bringing up `example-orders-api`,
  `wallet-ledger-api`, Kafka, and both new consumers together, placing
  a real order, and watching it sit `Pending` with no settlement ever
  arriving. This is the argument, in this kit's own words, for why
  "it builds and the unit tests pass" is not the same claim as "the
  distributed system works" — see the root README's own section on
  this.
- `CreateOrderUseCase.Execute` gained a `walletID` parameter and a
  branch; `persistOrder` (was `CreateOrderUseCase.persist`) is now a
  free function, reused by the new `SettleOrderUseCase` — the only
  change to existing, already-shipped code this ADR required. Every
  pre-ADR-0011 test, and every order created with `wallet_id` empty,
  behaves identically to before.
- example-orders gains its first credential for another service:
  `cmd/reconcile` mints its own short-lived token, asserting
  wallet-ledger's issuer string, from a secret of its own
  (`WALLET_LEDGER_JWT_SECRET` — never the same env var as this
  service's own `JWT_SECRET`, even where a dev environment happens to
  give both the same value). This is the one place in this whole kit
  a service holds a key for another, and it exists only because an
  operational sweep, unlike the hot path, is allowed to trade
  decoupling for directness.
- `internal/reconcile`'s own tests use a stub
  `ports.WalletSettlementClient` — paid, rejected, and transient-error
  branches, plus one proving a fresh (not-yet-stale) order is left
  alone — the same "fake the one synchronous dependency, exercise the
  real branching" shape every other use case's tests in this kit
  already use. The real `WalletClient` (ConnectRPC) itself is
  exercised the same way ADR 0010's own connect handlers are: a real
  wire call in `internal/adapters/outbound/connect`'s own tests,
  against a real generated client.

## Removing this

Delete both services' `internal/settlement` packages and
`cmd/settlement-consumer` binaries; drop
`wallet-ledger-settlement-consumer` and
`example-orders-settlement-consumer` from `docker-compose.cqrs.yml`;
drop the `wallet_id` field from `CreateOrderRequest`/`Order` (REST,
proto, and `domain.Order` itself) and the branch in
`CreateOrderUseCase.Execute`; drop example-orders'
`internal/adapters/outbound/postgres/inbox.go` and the
`inbox_processed` table (a new migration, never editing
`0002_wallet_settlement.sql` once it has shipped). Kafka, the outbox
relays, and the CQRS projector are all unrelated to this ADR and stay
exactly as ADR 0003/0008 left them.

Keeping the choreography but dropping just the reconciliation sweep:
delete example-orders' `internal/reconcile`, `cmd/reconcile`, and
`internal/adapters/outbound/connect`; drop
`ListStalePendingWalletOrders` from `ports.OrderRepository` and both
its implementations; drop `example-orders-reconcile` from
`docker-compose.cqrs.yml`; delete
`proto/buf.gen.orders-wallet-client-go.yaml` and drop its invocation
from `make proto-go`. The two settlement consumers, and every order
that settles the normal way, are unaffected — this only removes the
safety net for the case they, by design, don't cover.
