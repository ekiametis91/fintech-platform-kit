# ADR 0006: Every optional piece ships on by default, and is removable by construction

## Status

Accepted.

## Context

This kit grew a second example service (`services/wallet-ledger`),
Kafka, and a CQRS/Elasticsearch read side on top of the original
`services/example-orders` + Postgres + Redis golden path. Not every
project that starts from this kit needs all of that: a simple CRUD
service has no use for a saga or a second read model, and plenty of
real systems never need a broker at all. But a kit that ships these
pieces turned off by default, behind a flag the user has to discover
and flip, teaches the wrong lesson — it implies Kafka/CQRS/sagas are
exotic, advanced-mode features, when the point of including them here
is to show what they look like wired into a real, running service.

The opposite failure is just as bad: shipping them on by default with
no clear path to removing them turns this kit into the thing it is
explicitly trying not to be — a framework a project is stuck with.

## Decision

Every optional piece ships **on by default** in the golden path, and
is **removable by construction** — removal is always a bounded,
documented set of deletions, never a refactor:

1. **Go module boundaries.** Anything genuinely optional lives in its
   own `go.work` module (`pkg/saga`, `pkg/apierrors`, `pkg/broker/kafka`)
   or its own subpackage inside a service
   (`internal/adapters/outbound/elasticsearch`, `internal/projector`).
   A service depends on it through an interface it already owned
   (`events.Publisher`, `ports.TransactionSearchRepository`), never the
   other way around — deleting the module/package and its one `require`
   line is enough; nothing else needs to change to keep compiling, once
   the one wiring call in `cmd/*/main.go` is swapped for the fallback
   that was already there.
2. **A committed, swappable default has no hard dependency.**
   `events.NewInMemoryBroker()`, `relay.LoggingPublisher`, and each
   service's in-memory adapters are not test doubles that happen to
   also work in dev — they are the real fallback a service runs with
   when `KAFKA_BROKERS`/`DATABASE_URL`/`ELASTICSEARCH_URL` is unset.
   This is what makes "on by default" safe: default means no broker,
   no second database, nothing extra to run, until an environment
   variable says otherwise.
3. **One Docker Compose file per infrastructure tier a project might
   not want**, not one flag inside a single file. The golden path
   (`docker-compose.yml`) never names Kafka or Elasticsearch.
   `docker-compose.cqrs.yml`, applied on top, is the one file that
   does — deleting it removes both the containers and the environment
   variables that would otherwise point at them, in one `rm`.
4. **A standardized "Removing this" README section** on every
   removable package/module/service, naming every file to delete and
   every place that still references it. See
   `pkg/broker/kafka/README.md`,
   `services/wallet-ledger/internal/adapters/outbound/elasticsearch/README.md`,
   and `services/wallet-ledger/README.md`'s own section for the shape
   this takes.
5. **Terraform modules an environment doesn't need yet stay
   uninstantiated**, not deleted — see ADR 0006's own instance of this
   in Terraform: `modules/search-index` is the kit's one *opt-in*
   module (`var.enable_search_index`, default `false`, in both
   `envs/sandbox` and `envs/prod`), because provisioning a managed
   search cluster has a real, nonzero cost the moment it exists, unlike
   a Go package sitting unused in `go.work`.

## Consequences

- A project built on this kit runs the full golden path — two
  services, two Postgres instances, Redis, both relays — with a single
  `docker compose up --build` and nothing else, proving the default
  path has no hidden infrastructure tax.
- Turning on CQRS/Kafka is one additional `-f` flag
  (`docker compose -f docker-compose.yml -f docker-compose.cqrs.yml up`),
  not a different way of running the stack.
- Removing a piece is always file deletions plus swapping one wiring
  call for a fallback that already exists and is already tested —
  never "now go rewrite the use case layer," because the use case
  layer only ever depended on the interface, never the concrete
  adapter.
- The cost is discipline: every new optional piece has to be built
  this way from the start (interface first, swappable default,
  "Removing this" section) — retrofitting removability onto something
  already tangled into a service is far more expensive than designing
  it in, which is why this ADR exists as a standing rule for anything
  added to this kit going forward, not just the pieces that prompted
  it.
