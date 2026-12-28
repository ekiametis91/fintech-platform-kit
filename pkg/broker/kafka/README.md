# pkg/broker/kafka

The Kafka reference implementation of `pkg/events.Publisher` and
`pkg/events.Subscriber`. It is the only package in this kit that
imports a Kafka client — every other package, including every example
service's domain and application layers, depends on the two
interfaces in `pkg/events`, never on this one.

```go
producer := kafka.NewProducer([]string{"localhost:9092"})
defer producer.Close()

err := producer.Publish(ctx, "orders.events", envelope)
```

```go
consumer := kafka.NewConsumer([]string{"localhost:9092"}, "wallet-ledger-projector")

err := consumer.Subscribe(ctx, "orders.events", func(ctx context.Context, e events.Envelope) error {
    return project(ctx, e)
})
```

## Delivery semantics

- **Ordering**: `Producer.Publish` keys every message by the event's
  `AggregateID`, so Kafka routes all events for one aggregate to the
  same partition — the only ordering guarantee a saga or a projector
  can rely on. Two different aggregates have no ordering guarantee
  relative to each other, by design.
- **At-least-once**: `Consumer.Subscribe` commits a message's offset
  only after `handler` returns `nil`. A handler error (or a crash
  before the commit) means the same message is redelivered. A handler
  that isn't idempotent under redelivery is a bug — pair it with an
  `events.InboxStore` keyed on `event.ID`, exactly as
  `services/wallet-ledger`'s projector does.
- **`WatchPartitionChanges: true`, always set**: without it, a
  consumer group that joins a topic before that topic has ever had a
  message gets assigned zero partitions and never notices once the
  topic is created and starts getting messages — no error, it just
  silently never delivers anything, until the process restarts and
  rejoins from scratch. This hit ADR 0011's own choreography on its
  first real `docker compose up`, where every service starts cold
  together; see that ADR's "Consequences" for the full story.

## Removing this

Nothing outside this package imports `kafka-go` or any type declared
here — every caller holds an `events.Publisher`/`events.Subscriber`
and was handed a `*kafka.Producer`/`*kafka.Consumer` only at the one
wiring point in that service's `cmd/*/main.go`. To remove Kafka from a
project built on this kit:

1. Delete this directory.
2. Drop `./pkg/broker/kafka` from `go.work`'s `use` block and from the
   Makefile's `MODULES` list.
3. In each service's `cmd/*/main.go`, replace the
   `kafka.NewProducer(...)`/`kafka.NewConsumer(...)` call with another
   `events.Publisher`/`events.Subscriber` implementation —
   `events.NewInMemoryBroker()` for tests and local dev with no broker
   at all, or a new adapter package (SQS, NATS, Pub/Sub) following this
   same shape.

No use case, domain type, or test in either example service changes,
because none of them ever named this package.
