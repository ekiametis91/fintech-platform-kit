// Package ports holds the interfaces the use cases depend on. Nothing in
// application or domain ever imports an adapter package directly — an
// adapter imports ports, never the other way around (the hexagon's one
// non-negotiable dependency direction).
package ports

import (
	"context"
	"errors"
	"time"

	"github.com/ekiametis91/fintech-platform-kit/services/example-orders/internal/domain"
	"github.com/google/uuid"
)

// ErrOrderNotFound is the port-level "no such order" error — every
// OrderRepository implementation returns this exact sentinel, never an
// adapter-specific one, so a caller (a use case, an HTTP handler) can
// branch on it without importing any concrete adapter.
var ErrOrderNotFound = errors.New("ports: order not found")

// OrderRepository persists and retrieves Orders. tx is an
// adapter-defined handle, same convention pkg/events uses, so a real
// adapter can write the order row and its outbox event in one database
// transaction.
type OrderRepository interface {
	Save(ctx context.Context, tx any, order *domain.Order) error
	FindByID(ctx context.Context, id uuid.UUID) (*domain.Order, error)
	// WithTransaction runs fn with a transaction handle the adapter
	// opens and commits/rolls back around it — the one place a caller
	// decides "this Save and this outbox write must be atomic", without
	// the use case importing any particular SQL driver.
	WithTransaction(ctx context.Context, fn func(ctx context.Context, tx any) error) error
	// ListStalePendingWalletOrders returns every wallet-paid order
	// (WalletID set) still Pending after olderThan — internal/reconcile's
	// input for ADR 0011's cross-service sweep: the one failure Kafka's
	// own at-least-once redelivery doesn't cover, an event lost outright
	// rather than merely delayed.
	ListStalePendingWalletOrders(ctx context.Context, olderThan time.Time) ([]*domain.Order, error)
}
