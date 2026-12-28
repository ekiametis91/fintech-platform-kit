// Package postgres is wallet-ledger's real, database-backed adapters
// — the ones the in-memory package (../memory) stands in for in every
// use-case test.
package postgres

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/ekiametis91/fintech-platform-kit/pkg/money"
	"github.com/ekiametis91/fintech-platform-kit/services/wallet-ledger/internal/application/ports"
	"github.com/ekiametis91/fintech-platform-kit/services/wallet-ledger/internal/domain"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

// querier is the slice of pgx.Tx this package needs, same convention
// example-orders' postgres package uses.
type querier interface {
	Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error)
}

func txQuerier(tx any) (querier, error) {
	q, ok := tx.(querier)
	if !ok {
		return nil, fmt.Errorf("postgres: expected a pgx.Tx-compatible value, got %T", tx)
	}
	return q, nil
}

// WalletRepository is a real ports.WalletRepository.
type WalletRepository struct {
	pool *pgxpool.Pool
}

// NewWalletRepository wraps an already-connected pool.
func NewWalletRepository(pool *pgxpool.Pool) *WalletRepository {
	return &WalletRepository{pool: pool}
}

// WithTransaction begins a real Postgres transaction, same shape as
// example-orders' OrderRepository.WithTransaction.
func (r *WalletRepository) WithTransaction(ctx context.Context, fn func(ctx context.Context, tx any) error) error {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("postgres: begin transaction: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	if err := fn(ctx, tx); err != nil {
		return err
	}
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("postgres: commit transaction: %w", err)
	}
	return nil
}

// Save is this adapter's one piece of real optimistic-concurrency
// control (ADR 0007): for a never-before-saved wallet (Version 0) it
// inserts; for any other Version it issues
// `UPDATE ... SET version = $new WHERE id = $id AND version = $new-1`
// and treats zero rows affected as a lost race —
// *ports.OptimisticLockError, never a panic or a silently-ignored
// no-op — exactly the information applyChange's retry loop in
// internal/application/usecases needs to reload and try again.
func (r *WalletRepository) Save(ctx context.Context, tx any, wallet *domain.Wallet) error {
	q, err := txQuerier(tx)
	if err != nil {
		return err
	}

	if wallet.Version == 0 {
		_, err := q.Exec(ctx, `
			INSERT INTO wallets (id, owner_id, balance_cents, currency, version, created_at)
			VALUES ($1, $2, $3, $4, $5, $6)
		`, wallet.ID, wallet.OwnerID, wallet.Balance.Cents(), string(wallet.Balance.Currency()), wallet.Version, wallet.CreatedAt)
		if err != nil {
			return fmt.Errorf("postgres: insert wallet: %w", err)
		}
		return nil
	}

	expectedPriorVersion := wallet.Version - 1
	tag, err := q.Exec(ctx, `
		UPDATE wallets SET balance_cents = $1, version = $2
		WHERE id = $3 AND version = $4
	`, wallet.Balance.Cents(), wallet.Version, wallet.ID, expectedPriorVersion)
	if err != nil {
		return fmt.Errorf("postgres: update wallet: %w", err)
	}
	if tag.RowsAffected() == 0 {
		actual, findErr := r.currentVersion(ctx, wallet.ID)
		if findErr != nil {
			return fmt.Errorf("postgres: update wallet: no rows affected, and could not read current version: %w", findErr)
		}
		return &ports.OptimisticLockError{WalletID: wallet.ID, Expected: expectedPriorVersion, Actual: actual}
	}
	return nil
}

func (r *WalletRepository) currentVersion(ctx context.Context, id uuid.UUID) (int64, error) {
	var version int64
	err := r.pool.QueryRow(ctx, `SELECT version FROM wallets WHERE id = $1`, id).Scan(&version)
	return version, err
}

// FindByID loads a wallet directly into a struct literal, never via
// domain.NewWallet — same reasoning as example-orders'
// OrderRepository.FindByID: this is a reload of existing state, not
// the creation of a new aggregate, so it must record no events.
func (r *WalletRepository) FindByID(ctx context.Context, id uuid.UUID) (*domain.Wallet, error) {
	var (
		ownerID      string
		balanceCents int64
		currency     string
		version      int64
		createdAt    time.Time
	)

	err := r.pool.QueryRow(ctx, `
		SELECT owner_id, balance_cents, currency, version, created_at
		FROM wallets WHERE id = $1
	`, id).Scan(&ownerID, &balanceCents, &currency, &version, &createdAt)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ports.ErrWalletNotFound
		}
		return nil, fmt.Errorf("postgres: find wallet: %w", err)
	}

	return &domain.Wallet{
		ID:        id,
		OwnerID:   ownerID,
		Balance:   money.FromCents(balanceCents, money.Currency(currency)),
		Version:   version,
		CreatedAt: createdAt,
	}, nil
}

// ListAll is used by internal/reconcile, which needs every wallet to
// check its cached Balance against the ledger's sum.
func (r *WalletRepository) ListAll(ctx context.Context) ([]*domain.Wallet, error) {
	rows, err := r.pool.Query(ctx, `SELECT id, owner_id, balance_cents, currency, version, created_at FROM wallets`)
	if err != nil {
		return nil, fmt.Errorf("postgres: list wallets: %w", err)
	}
	defer rows.Close()

	var out []*domain.Wallet
	for rows.Next() {
		var (
			id           uuid.UUID
			ownerID      string
			balanceCents int64
			currency     string
			version      int64
			createdAt    time.Time
		)
		if err := rows.Scan(&id, &ownerID, &balanceCents, &currency, &version, &createdAt); err != nil {
			return nil, fmt.Errorf("postgres: scan wallet: %w", err)
		}
		out = append(out, &domain.Wallet{
			ID:        id,
			OwnerID:   ownerID,
			Balance:   money.FromCents(balanceCents, money.Currency(currency)),
			Version:   version,
			CreatedAt: createdAt,
		})
	}
	return out, rows.Err()
}
