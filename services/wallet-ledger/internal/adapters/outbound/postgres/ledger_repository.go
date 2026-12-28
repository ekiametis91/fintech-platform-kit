package postgres

import (
	"context"
	"fmt"

	"github.com/ekiametis91/fintech-platform-kit/pkg/money"
	"github.com/ekiametis91/fintech-platform-kit/services/wallet-ledger/internal/domain"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

// LedgerRepository is a real ports.LedgerRepository: append-only, by
// construction — no method here issues an UPDATE or DELETE against
// ledger_entries (ADR 0009).
type LedgerRepository struct {
	pool *pgxpool.Pool
}

// NewLedgerRepository wraps an already-connected pool.
func NewLedgerRepository(pool *pgxpool.Pool) *LedgerRepository {
	return &LedgerRepository{pool: pool}
}

func (r *LedgerRepository) Append(ctx context.Context, tx any, entry *domain.LedgerEntry) error {
	q, err := txQuerier(tx)
	if err != nil {
		return err
	}

	_, err = q.Exec(ctx, `
		INSERT INTO ledger_entries (id, wallet_id, direction, amount_cents, currency, reference_id, description, created_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
	`, entry.ID, entry.WalletID, string(entry.Direction), entry.Amount.Cents(), string(entry.Amount.Currency()), entry.ReferenceID, entry.Description, entry.CreatedAt)
	if err != nil {
		return fmt.Errorf("postgres: append ledger entry: %w", err)
	}
	return nil
}

func (r *LedgerRepository) ListByWallet(ctx context.Context, walletID uuid.UUID) ([]domain.LedgerEntry, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT id, wallet_id, direction, amount_cents, currency, reference_id, description, created_at
		FROM ledger_entries WHERE wallet_id = $1
		ORDER BY created_at
	`, walletID)
	if err != nil {
		return nil, fmt.Errorf("postgres: list ledger entries: %w", err)
	}
	defer rows.Close()

	var out []domain.LedgerEntry
	for rows.Next() {
		var (
			entry       domain.LedgerEntry
			direction   string
			amountCents int64
			currency    string
		)
		if err := rows.Scan(&entry.ID, &entry.WalletID, &direction, &amountCents, &currency, &entry.ReferenceID, &entry.Description, &entry.CreatedAt); err != nil {
			return nil, fmt.Errorf("postgres: scan ledger entry: %w", err)
		}
		entry.Direction = domain.Direction(direction)
		entry.Amount = money.FromCents(amountCents, money.Currency(currency))
		out = append(out, entry)
	}
	return out, rows.Err()
}

// SumByWallet uses SUM(CASE ...) rather than Go-side iteration, so a
// reconciliation job scales with the database's own aggregation, not
// with how many rows this process has to pull across the wire.
func (r *LedgerRepository) SumByWallet(ctx context.Context, walletID uuid.UUID, currency money.Currency) (money.Money, error) {
	var sumCents *int64
	err := r.pool.QueryRow(ctx, `
		SELECT SUM(CASE WHEN direction = 'credit' THEN amount_cents ELSE -amount_cents END)
		FROM ledger_entries WHERE wallet_id = $1
	`, walletID).Scan(&sumCents)
	if err != nil {
		return money.Money{}, fmt.Errorf("postgres: sum ledger entries: %w", err)
	}
	if sumCents == nil {
		return money.FromCents(0, currency), nil
	}
	return money.FromCents(*sumCents, currency), nil
}
