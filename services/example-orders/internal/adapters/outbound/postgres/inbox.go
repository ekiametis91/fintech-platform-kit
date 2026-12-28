package postgres

import (
	"context"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Inbox is a real events.InboxStore backed by inbox_processed — this
// service's first consumer (internal/settlement, ADR 0011). Same
// shape as wallet-ledger's own postgres.Inbox: AlreadyProcessed/
// MarkProcessed always run as their own standalone statements against
// the pool, ignoring tx, because settling an order already has its
// own transaction (persistOrder's own WithTransaction) that this
// dedupe check runs before, not inside.
type Inbox struct {
	pool *pgxpool.Pool
}

// NewInbox wraps an already-connected pool.
func NewInbox(pool *pgxpool.Pool) *Inbox {
	return &Inbox{pool: pool}
}

func (i *Inbox) AlreadyProcessed(ctx context.Context, tx any, consumerName string, eventID uuid.UUID) (bool, error) {
	var exists bool
	err := i.pool.QueryRow(ctx, `
		SELECT EXISTS(SELECT 1 FROM inbox_processed WHERE consumer_name = $1 AND event_id = $2)
	`, consumerName, eventID).Scan(&exists)
	if err != nil {
		return false, fmt.Errorf("postgres: check inbox: %w", err)
	}
	return exists, nil
}

func (i *Inbox) MarkProcessed(ctx context.Context, tx any, consumerName string, eventID uuid.UUID) error {
	_, err := i.pool.Exec(ctx, `
		INSERT INTO inbox_processed (consumer_name, event_id, processed_at) VALUES ($1, $2, now())
		ON CONFLICT (consumer_name, event_id) DO NOTHING
	`, consumerName, eventID)
	if err != nil {
		return fmt.Errorf("postgres: mark inbox processed: %w", err)
	}
	return nil
}
