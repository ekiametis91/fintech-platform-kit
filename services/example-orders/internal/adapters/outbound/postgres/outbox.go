package postgres

import (
	"context"
	"fmt"

	"github.com/ekiametis91/fintech-platform-kit/pkg/events"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Outbox is a real events.OutboxWriter + events.OutboxRelay backed by
// the outbox_events table. Write participates in whatever transaction
// a use case opened via OrderRepository.WithTransaction — that is the
// whole point of the outbox pattern (ADR 0003): the order row and its
// events either both land or neither does. FetchUnpublished and
// MarkPublished run outside any application transaction, on the
// relay's own schedule.
type Outbox struct {
	pool *pgxpool.Pool
}

// NewOutbox wraps an already-connected pool.
func NewOutbox(pool *pgxpool.Pool) *Outbox {
	return &Outbox{pool: pool}
}

// Write inserts one event row. The payload travels as text and is
// cast to jsonb in SQL: pgx's default bytea mapping for []byte isn't
// assignable to a jsonb column, but text->jsonb is a valid cast.
func (o *Outbox) Write(ctx context.Context, tx any, event events.Envelope) error {
	q, err := txQuerier(tx)
	if err != nil {
		return err
	}

	_, err = q.Exec(ctx, `
		INSERT INTO outbox_events (id, event_type, payload, aggregate_type, aggregate_id, occurred_at)
		VALUES ($1, $2, $3::jsonb, $4, $5, $6)
	`, event.ID, event.Type, string(event.Payload), event.AggregateType, event.AggregateID, event.OccurredAt)
	if err != nil {
		return fmt.Errorf("postgres: insert outbox event: %w", err)
	}
	return nil
}

// FetchUnpublished returns the oldest unpublished events first, so a
// relay that crashes mid-batch resumes in the same order it left off.
// limit <= 0 means no limit — mainly useful in tests against a small
// fixture; a real relay always passes a bounded batch size.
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

// MarkPublished stamps published_at on every id given, in one round
// trip. A relay calls this only after its broker publish succeeded,
// so a crash between publish and this call merely causes a harmless
// re-publish next run — never a silent drop.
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
