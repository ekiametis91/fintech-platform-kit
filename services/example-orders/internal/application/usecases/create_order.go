// Package usecases implements the service's application logic. Each use
// case depends only on ports and domain — never on a concrete adapter,
// not even the in-memory ones the demo wires by default.
package usecases

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"time"

	"github.com/ekiametis91/go-fintech-saas-kit/pkg/concurrency/redislock"
	"github.com/ekiametis91/go-fintech-saas-kit/pkg/events"
	"github.com/ekiametis91/go-fintech-saas-kit/pkg/observability"
	"github.com/ekiametis91/go-fintech-saas-kit/pkg/resilience"
	"github.com/ekiametis91/go-fintech-saas-kit/services/example-orders/internal/application/ports"
	"github.com/ekiametis91/go-fintech-saas-kit/services/example-orders/internal/domain"
	"github.com/redis/go-redis/v9"
)

// orderCreatedPayload is the OrderCreated event's wire shape — cents and
// an ISO currency code, never money.Money itself (which has no JSON
// encoding by design: a wire payload should be an explicit, versioned
// shape, not a serialization of an internal type).
type orderCreatedPayload struct {
	OrderID    string `json:"order_id"`
	CustomerID string `json:"customer_id"`
	TotalCents int64  `json:"total_cents"`
	Currency   string `json:"currency"`
	Status     string `json:"status"`
}

// CreateOrderUseCase creates an order, charges it through PaymentGateway
// (wrapped in a retry), and persists the order together with its
// OrderCreated outbox event in one transaction. A Redis lock keyed by the
// caller-supplied idempotency key makes a retried HTTP request (the
// client's own retry, a double-click, a proxy replay) collapse onto a
// single execution instead of creating two orders.
type CreateOrderUseCase struct {
	repo    ports.OrderRepository
	outbox  events.OutboxWriter
	gateway ports.PaymentGateway
	redis   *redis.Client
	metrics *observability.RedMetrics
	logger  *slog.Logger
}

// NewCreateOrderUseCase wires the use case's dependencies. metrics may be
// nil (Observe is skipped) for callers that haven't set up OTel yet.
func NewCreateOrderUseCase(
	repo ports.OrderRepository,
	outbox events.OutboxWriter,
	gateway ports.PaymentGateway,
	redisClient *redis.Client,
	metrics *observability.RedMetrics,
	logger *slog.Logger,
) *CreateOrderUseCase {
	return &CreateOrderUseCase{
		repo:    repo,
		outbox:  outbox,
		gateway: gateway,
		redis:   redisClient,
		metrics: metrics,
		logger:  logger,
	}
}

// Execute runs the use case under an idempotency lock on idempotencyKey.
func (uc *CreateOrderUseCase) Execute(ctx context.Context, idempotencyKey, customerID string, items []domain.LineItem) (*domain.Order, error) {
	lockKey := "order:create:" + idempotencyKey

	var result *domain.Order
	err := redislock.WithLock(ctx, uc.redis, lockKey, 10*time.Second, func(ctx context.Context) error {
		order, err := domain.NewOrder(customerID, items)
		if err != nil {
			return fmt.Errorf("create order: %w", err)
		}

		chargeErr := uc.charge(ctx, order)
		if chargeErr != nil {
			if failErr := order.Fail(); failErr != nil {
				return failErr
			}
			uc.logger.WarnContext(ctx, "payment declined", "order_id", order.ID, "error", chargeErr)
		} else if err := order.Confirm(); err != nil {
			return err
		}

		if err := uc.persist(ctx, order); err != nil {
			return fmt.Errorf("persist order: %w", err)
		}

		result = order
		return nil
	})
	if err != nil {
		return nil, err
	}
	return result, nil
}

func (uc *CreateOrderUseCase) charge(ctx context.Context, order *domain.Order) error {
	start := time.Now()
	err := resilience.Do(ctx, resilience.DefaultRetryConfig, func(ctx context.Context) error {
		return uc.gateway.Charge(ctx, order.ID.String(), order.Total)
	})
	if uc.metrics != nil {
		uc.metrics.Observe(ctx, start, err)
	}
	return err
}

func (uc *CreateOrderUseCase) persist(ctx context.Context, order *domain.Order) error {
	payload, err := json.Marshal(orderCreatedPayload{
		OrderID:    order.ID.String(),
		CustomerID: order.CustomerID,
		TotalCents: order.Total.Cents(),
		Currency:   string(order.Total.Currency()),
		Status:     string(order.Status),
	})
	if err != nil {
		return fmt.Errorf("marshal OrderCreated payload: %w", err)
	}
	event := events.NewEnvelope("OrderCreated", payload, "Order", order.ID.String())

	return uc.repo.WithTransaction(ctx, func(ctx context.Context, tx any) error {
		if err := uc.repo.Save(ctx, tx, order); err != nil {
			return err
		}
		return uc.outbox.Write(ctx, tx, event)
	})
}
