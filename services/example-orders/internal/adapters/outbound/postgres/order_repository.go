// Package postgres is this service's real, database-backed adapters —
// the ones the in-memory package (../memory) stood in for throughout
// this kit's own development and tests. Every write goes through
// WithTransaction, so a use case's Save and its outbox.Write always
// land in the same Postgres transaction (ADR 0003); nothing here
// opens a second one.
package postgres

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/ekiametis91/fintech-platform-kit/pkg/money"
	"github.com/ekiametis91/fintech-platform-kit/services/example-orders/internal/application/ports"
	"github.com/ekiametis91/fintech-platform-kit/services/example-orders/internal/domain"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

// querier is the slice of pgx.Tx this package actually needs — not the
// whole interface — so txQuerier can accept anything that satisfies it
// structurally, pgx.Tx included, without this file importing pgx.Tx's
// full surface.
type querier interface {
	Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error)
}

// txQuerier recovers the pgx.Tx that OrderRepository.WithTransaction
// handed the use case as `tx any`. A type assertion failure here means
// a caller passed a tx from some other adapter package — a wiring bug,
// reported clearly rather than panicking.
func txQuerier(tx any) (querier, error) {
	q, ok := tx.(querier)
	if !ok {
		return nil, fmt.Errorf("postgres: expected a pgx.Tx-compatible value, got %T", tx)
	}
	return q, nil
}

// OrderRepository is a real ports.OrderRepository backed by Postgres.
type OrderRepository struct {
	pool *pgxpool.Pool
}

// NewOrderRepository wraps an already-connected pool.
func NewOrderRepository(pool *pgxpool.Pool) *OrderRepository {
	return &OrderRepository{pool: pool}
}

// WithTransaction begins a real Postgres transaction, runs fn with it,
// and commits — or rolls back if fn (or the commit itself) fails. The
// deferred Rollback is a safe no-op once Commit has already succeeded.
func (r *OrderRepository) WithTransaction(ctx context.Context, fn func(ctx context.Context, tx any) error) error {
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

// Save upserts order and every one of its line items. The upsert on
// orders (rather than a plain insert) is what lets the same order be
// saved again after a later status transition — Confirm/Fail already
// happened in memory by the time a use case calls Save once per
// Execute, but a repository has no business assuming it will only ever
// be asked to save a given order id once.
func (r *OrderRepository) Save(ctx context.Context, tx any, order *domain.Order) error {
	q, err := txQuerier(tx)
	if err != nil {
		return err
	}

	_, err = q.Exec(ctx, `
		INSERT INTO orders (id, customer_id, total_cents, currency, status, created_at, wallet_id)
		VALUES ($1, $2, $3, $4, $5, $6, $7)
		ON CONFLICT (id) DO UPDATE SET status = EXCLUDED.status
	`, order.ID, order.CustomerID, order.Total.Cents(), string(order.Total.Currency()), string(order.Status), order.CreatedAt, order.WalletID)
	if err != nil {
		return fmt.Errorf("postgres: upsert order: %w", err)
	}

	for _, item := range order.Items {
		_, err = q.Exec(ctx, `
			INSERT INTO order_items (order_id, sku, quantity, unit_price_cents, currency)
			VALUES ($1, $2, $3, $4, $5)
			ON CONFLICT (order_id, sku) DO NOTHING
		`, order.ID, item.SKU, item.Quantity, item.UnitPrice.Cents(), string(item.UnitPrice.Currency()))
		if err != nil {
			return fmt.Errorf("postgres: insert order item %s: %w", item.SKU, err)
		}
	}

	return nil
}

// FindByID loads an order and its items and reconstructs a
// *domain.Order directly, via struct literal rather than
// domain.NewOrder. That distinction matters: NewOrder's job is
// enforcing invariants on a brand-new order and recording the
// OrderCreated event that announces it — neither applies to an order
// that already existed and is merely being read back.
func (r *OrderRepository) FindByID(ctx context.Context, id uuid.UUID) (*domain.Order, error) {
	var (
		customerID string
		totalCents int64
		currency   string
		status     string
		createdAt  time.Time
		walletID   string
	)

	err := r.pool.QueryRow(ctx, `
		SELECT customer_id, total_cents, currency, status, created_at, wallet_id
		FROM orders WHERE id = $1
	`, id).Scan(&customerID, &totalCents, &currency, &status, &createdAt, &walletID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ports.ErrOrderNotFound
		}
		return nil, fmt.Errorf("postgres: find order: %w", err)
	}

	items, err := r.findItems(ctx, id)
	if err != nil {
		return nil, err
	}

	return &domain.Order{
		ID:         id,
		CustomerID: customerID,
		WalletID:   walletID,
		Items:      items,
		Total:      money.FromCents(totalCents, money.Currency(currency)),
		Status:     domain.Status(status),
		CreatedAt:  createdAt,
	}, nil
}

// ListStalePendingWalletOrders loads every wallet-paid order still
// Pending after olderThan, items included — see ports.OrderRepository's
// own doc comment for why this exists.
func (r *OrderRepository) ListStalePendingWalletOrders(ctx context.Context, olderThan time.Time) ([]*domain.Order, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT id, customer_id, total_cents, currency, status, created_at, wallet_id
		FROM orders
		WHERE status = 'pending' AND wallet_id <> '' AND created_at < $1
		ORDER BY created_at
	`, olderThan)
	if err != nil {
		return nil, fmt.Errorf("postgres: list stale pending wallet orders: %w", err)
	}
	defer rows.Close()

	var out []*domain.Order
	for rows.Next() {
		var (
			id         uuid.UUID
			customerID string
			totalCents int64
			currency   string
			status     string
			createdAt  time.Time
			walletID   string
		)
		if err := rows.Scan(&id, &customerID, &totalCents, &currency, &status, &createdAt, &walletID); err != nil {
			return nil, fmt.Errorf("postgres: scan stale pending wallet order: %w", err)
		}
		out = append(out, &domain.Order{
			ID:         id,
			CustomerID: customerID,
			WalletID:   walletID,
			Total:      money.FromCents(totalCents, money.Currency(currency)),
			Status:     domain.Status(status),
			CreatedAt:  createdAt,
		})
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	for _, order := range out {
		items, err := r.findItems(ctx, order.ID)
		if err != nil {
			return nil, err
		}
		order.Items = items
	}
	return out, nil
}

func (r *OrderRepository) findItems(ctx context.Context, orderID uuid.UUID) ([]domain.LineItem, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT sku, quantity, unit_price_cents, currency
		FROM order_items WHERE order_id = $1
		ORDER BY sku
	`, orderID)
	if err != nil {
		return nil, fmt.Errorf("postgres: find order items: %w", err)
	}
	defer rows.Close()

	var items []domain.LineItem
	for rows.Next() {
		var (
			sku            string
			quantity       int
			unitPriceCents int64
			itemCurrency   string
		)
		if err := rows.Scan(&sku, &quantity, &unitPriceCents, &itemCurrency); err != nil {
			return nil, fmt.Errorf("postgres: scan order item: %w", err)
		}
		items = append(items, domain.LineItem{
			SKU:       sku,
			Quantity:  quantity,
			UnitPrice: money.FromCents(unitPriceCents, money.Currency(itemCurrency)),
		})
	}
	return items, rows.Err()
}
