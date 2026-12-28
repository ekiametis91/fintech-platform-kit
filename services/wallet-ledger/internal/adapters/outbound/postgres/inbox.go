package postgres

import (
	"context"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Inbox is a real events.InboxStore backed by inbox_processed. Unlike
// WalletRepository/LedgerRepository/Outbox, it never joins a wallet
// mutation's transaction — the projector that uses it (internal/projector)
// writes to Elasticsearch, a different system a Postgres transaction
// cannot span, so AlreadyProcessed/MarkProcessed always run as their
// own standalone statements against the pool, and the tx parameter
// events.InboxStore's interface requires is accepted but ignored.
// Correctness instead comes from Elasticsearch's own Index-by-id
// being idempotent (see internal/adapters/outbound/elasticsearch) —
// this inbox exists to skip redundant re-indexing work on redelivery,
// not to prevent a correctness bug if it were ever skipped.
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
