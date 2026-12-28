# search-index

A VPC-attached search cluster backing a CQRS read model —
`services/wallet-ledger`'s `ports.TransactionSearchRepository` is the
one consumer in this kit (ADR 0008).

**AWS reference implementation:** OpenSearch Service. The adapter it
backs (`internal/adapters/outbound/elasticsearch`) speaks plain
HTTP/REST, not a client vendored to one distribution, so pointing it
at an OpenSearch endpoint needs no code change.

**Alternative implementation:** MongoDB Atlas, or AWS DocumentDB
(Mongo-compatible), behind a new `ports.TransactionSearchRepository`
adapter — see that port's own doc comment.

**Opt-in, unlike every other module here.** `envs/sandbox` and
`envs/prod` only create this module when `var.enable_search_index` is
`true` (default `false`) — a project with no use for CQRS should never
pay for this cluster's instances just because the module exists in
this repo. See the root README's "Keeping only what you need" section
and ADR 0006.
