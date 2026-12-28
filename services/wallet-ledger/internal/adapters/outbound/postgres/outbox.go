package postgres

import (
	"context"
	"fmt"

	"github.com/ekiametis91/fintech-platform-kit/pkg/events"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Outbox is a real events.OutboxWriter + events.OutboxRelay, same
// shape as example-orders' postgres.Outbox.
type Outbox struct {
	pool *pgxpool.Pool
}

// NewOutbox wraps an already-connected pool.
func NewOutbox(pool *pgxpool.Pool) *Outbox {
	return &Outbox{pool: pool}
}

// Write inserts event through tx when the caller has one open — the
// normal case, keeping a use case's own write and its outbox entry
// atomic (ADR 0003). tx == nil is the one deliberate exception: a
// single INSERT is already atomic on its own, so internal/settlement
// (the only caller that does this) writes its OrderPaymentSettled
// envelope straight against the pool, the same way Inbox's own
// AlreadyProcessed/MarkProcessed always do — there is no WithTransaction
// to join, because the settlement event isn't wallet-ledger's own
// write (Deposit/Withdraw already committed, in its own transaction,
// before this runs); it is a second, independently-retriable fact
// about that write's outcome.
func (o *Outbox) Write(ctx context.Context, tx any, event events.Envelope) error {
	var q querier
	if tx == nil {
		q = o.pool
	} else {
		var err error
		q, err = txQuerier(tx)
		if err != nil {
			return err
		}
	}

	_, err := q.Exec(ctx, `
		INSERT INTO outbox_events (id, event_type, payload, aggregate_type, aggregate_id, occurred_at)
		VALUES ($1, $2, $3::jsonb, $4, $5, $6)
	`, event.ID, event.Type, string(event.Payload), event.AggregateType, event.AggregateID, event.OccurredAt)
	if err != nil {
		return fmt.Errorf("postgres: insert outbox event: %w", err)
	}
	return nil
}

func (o *Outbox) FetchUnpublished(ctx context.Context, limit int) ([]events.Envelope, error) {
	query := `
		SELECT id, event_type, payload, aggregate_type, aggregate_id, occurred_at
		FROM outbox_events
		WHERE published_at IS NULL
		ORDER BY occurred_at
	`
	args := []any{}
	if limit > 0 {
		query += " LIMIT $1"
		args = append(args, limit)
	}

	rows, err := o.pool.Query(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("postgres: fetch unpublished events: %w", err)
	}
	defer rows.Close()

	var out []events.Envelope
	for rows.Next() {
		var e events.Envelope
		var payload []byte
		if err := rows.Scan(&e.ID, &e.Type, &payload, &e.AggregateType, &e.AggregateID, &e.OccurredAt); err != nil {
			return nil, fmt.Errorf("postgres: scan outbox event: %w", err)
		}
		e.Payload = payload
		out = append(out, e)
	}
	return out, rows.Err()
}

func (o *Outbox) MarkPublished(ctx context.Context, ids []uuid.UUID) error {
	if len(ids) == 0 {
		return nil
	}
	_, err := o.pool.Exec(ctx, `
		UPDATE outbox_events SET published_at = now() WHERE id = ANY($1)
	`, ids)
	if err != nil {
		return fmt.Errorf("postgres: mark events published: %w", err)
	}
	return nil
}
