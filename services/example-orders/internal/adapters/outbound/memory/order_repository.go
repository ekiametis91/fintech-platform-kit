// Package memory implements this service's outbound ports in-memory —
// used by the demo's default wiring (no DATABASE_URL) and by the use
// case tests. See ../postgres for the real, database-backed adapter
// implementing the exact same ports.
package memory

import (
	"context"
	"sync"
	"time"

	"github.com/ekiametis91/fintech-platform-kit/services/example-orders/internal/application/ports"
	"github.com/ekiametis91/fintech-platform-kit/services/example-orders/internal/domain"
	"github.com/google/uuid"
)

// OrderRepository is a thread-safe, in-memory ports.OrderRepository.
// WithTransaction has no real transaction to open — it just runs fn
// directly, passing nil as the tx handle — because there is nothing here
// for two writes to race against inside one process's map.
type OrderRepository struct {
	mu     sync.Mutex
	orders map[uuid.UUID]domain.Order
}

// NewOrderRepository builds an empty OrderRepository.
func NewOrderRepository() *OrderRepository {
	return &OrderRepository{orders: make(map[uuid.UUID]domain.Order)}
}

func (r *OrderRepository) Save(ctx context.Context, tx any, order *domain.Order) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.orders[order.ID] = *order
	return nil
}

func (r *OrderRepository) FindByID(ctx context.Context, id uuid.UUID) (*domain.Order, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	order, ok := r.orders[id]
	if !ok {
		return nil, ports.ErrOrderNotFound
	}
	return &order, nil
}

func (r *OrderRepository) WithTransaction(ctx context.Context, fn func(ctx context.Context, tx any) error) error {
	return fn(ctx, nil)
}

func (r *OrderRepository) ListStalePendingWalletOrders(ctx context.Context, olderThan time.Time) ([]*domain.Order, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	var out []*domain.Order
	for _, order := range r.orders {
		order := order
		if order.Status == domain.StatusPending && order.WalletID != "" && order.CreatedAt.Before(olderThan) {
			out = append(out, &order)
		}
	}
	return out, nil
}
