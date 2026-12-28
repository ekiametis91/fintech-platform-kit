-- wallet_id is empty for every order created before ADR 0011 (the
-- original, synchronous PaymentGateway path never set it) and for any
-- order that keeps using that path today. NOT NULL + DEFAULT '' keeps
-- "no wallet" a plain empty string end to end, matching domain.Order's
-- own zero value, rather than introducing a second way to say it (NULL)
-- that every reader would also have to handle.
ALTER TABLE orders
    ADD COLUMN wallet_id TEXT NOT NULL DEFAULT '';

-- inbox_processed: this service's first consumer (internal/settlement,
-- ADR 0011) needs the same at-least-once dedupe wallet-ledger's own
-- projector already relies on — see that service's 0001_init.sql for
-- the identical table, duplicated here rather than shared, same as
-- every other cross-service duplication in this kit.
CREATE TABLE inbox_processed (
    consumer_name TEXT NOT NULL,
    event_id      UUID NOT NULL,
    processed_at  TIMESTAMPTZ NOT NULL,
    PRIMARY KEY (consumer_name, event_id)
);
