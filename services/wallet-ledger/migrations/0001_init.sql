-- wallets: the optimistic-lock-protected cache. version starts at 0
-- (set by the first insert, domain.NewWallet's Version) and is bumped
-- by exactly 1 per successful Save — see
-- internal/adapters/outbound/postgres/wallet_repository.go for the
-- UPDATE ... WHERE version = $old this column exists for (ADR 0007).
CREATE TABLE wallets (
    id         UUID PRIMARY KEY,
    owner_id   TEXT NOT NULL,
    balance_cents BIGINT NOT NULL,
    currency   TEXT NOT NULL,
    version    BIGINT NOT NULL,
    created_at TIMESTAMPTZ NOT NULL
);

-- ledger_entries: the source of truth. Append-only — no UPDATE or
-- DELETE statement in this service's adapters ever targets this
-- table. internal/reconcile compares SUM(signed_cents) per wallet_id
-- against wallets.balance_cents.
CREATE TABLE ledger_entries (
    id            UUID PRIMARY KEY,
    wallet_id     UUID NOT NULL REFERENCES wallets(id),
    direction     TEXT NOT NULL CHECK (direction IN ('credit', 'debit')),
    amount_cents  BIGINT NOT NULL CHECK (amount_cents > 0),
    currency      TEXT NOT NULL,
    reference_id  TEXT NOT NULL,
    description   TEXT NOT NULL,
    created_at    TIMESTAMPTZ NOT NULL
);

CREATE INDEX idx_ledger_entries_wallet_id ON ledger_entries (wallet_id);

-- idempotency_keys: DB-level idempotency via a unique constraint,
-- never a distributed lock — contrast with example-orders, which
-- holds a Redis lock for the duration of the whole operation
-- (pkg/concurrency/redislock). Reserve is a plain INSERT inside the
-- same transaction as the wallet/ledger change it guards; a duplicate
-- key is a unique-constraint violation the adapter translates to
-- ports.ErrIdempotencyKeyInUse (ADR 0007).
CREATE TABLE idempotency_keys (
    operation  TEXT NOT NULL,
    key        TEXT NOT NULL,
    created_at TIMESTAMPTZ NOT NULL,
    PRIMARY KEY (operation, key)
);

-- outbox_events: same shape and purpose as example-orders'
-- outbox_events table (see that service's migrations/0001_init.sql).
CREATE TABLE outbox_events (
    id             UUID PRIMARY KEY,
    event_type     TEXT NOT NULL,
    payload        JSONB NOT NULL,
    aggregate_type TEXT NOT NULL,
    aggregate_id   TEXT NOT NULL,
    occurred_at    TIMESTAMPTZ NOT NULL,
    published_at   TIMESTAMPTZ
);

CREATE INDEX idx_outbox_events_unpublished ON outbox_events (occurred_at) WHERE published_at IS NULL;

-- inbox_processed: dedupes a redelivered event per named consumer —
-- the projector's own at-least-once delivery from Kafka means the
-- same event.ID can arrive twice, and this table is what makes
-- re-indexing it into Elasticsearch a no-op the second time.
CREATE TABLE inbox_processed (
    consumer_name TEXT NOT NULL,
    event_id      UUID NOT NULL,
    processed_at  TIMESTAMPTZ NOT NULL,
    PRIMARY KEY (consumer_name, event_id)
);
