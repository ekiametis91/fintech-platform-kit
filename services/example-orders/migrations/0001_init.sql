-- orders and order_items are the aggregate's own storage: a row each,
-- loaded back together as one domain.Order by the postgres adapter.
CREATE TABLE orders (
    id          UUID PRIMARY KEY,
    customer_id TEXT NOT NULL,
    total_cents BIGINT NOT NULL,
    currency    TEXT NOT NULL,
    status      TEXT NOT NULL,
    created_at  TIMESTAMPTZ NOT NULL
);

CREATE TABLE order_items (
    order_id         UUID NOT NULL REFERENCES orders (id),
    sku              TEXT NOT NULL,
    quantity         INT NOT NULL,
    unit_price_cents BIGINT NOT NULL,
    currency         TEXT NOT NULL,
    PRIMARY KEY (order_id, sku)
);

-- outbox_events is pkg/events' OutboxWriter/OutboxRelay port, made
-- concrete: published_at IS NULL is "not yet published" — see
-- ADR 0003. The partial index keeps FetchUnpublished's query (WHERE
-- published_at IS NULL) fast even once the table holds years of
-- already-published history.
CREATE TABLE outbox_events (
    id             UUID PRIMARY KEY,
    event_type     TEXT NOT NULL,
    payload        JSONB NOT NULL,
    aggregate_type TEXT NOT NULL,
    aggregate_id   TEXT NOT NULL,
    occurred_at    TIMESTAMPTZ NOT NULL,
    published_at   TIMESTAMPTZ
);

CREATE INDEX idx_outbox_events_unpublished
    ON outbox_events (occurred_at)
    WHERE published_at IS NULL;
