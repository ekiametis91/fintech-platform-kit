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

	"github.com/ekiametis91/fintech-platform-kit/pkg/concurrency/redislock"
	"github.com/ekiametis91/fintech-platform-kit/pkg/events"
	"github.com/ekiametis91/fintech-platform-kit/pkg/observability"
	"github.com/ekiametis91/fintech-platform-kit/pkg/resilience"
	"github.com/ekiametis91/fintech-platform-kit/services/example-orders/internal/application/ports"
	"github.com/ekiametis91/fintech-platform-kit/services/example-orders/internal/domain"
	"github.com/redis/go-redis/v9"
)

// CreateOrderUseCase creates an order, charges it through PaymentGateway
// (wrapped in a retry), and persists the order together with its
// OrderCreated outbox event in one transaction. A Redis lock keyed by the
// caller-supplied idempotency key makes a retried HTTP request (the
// client's own retry, a double-click, a proxy replay) collapse onto a
// single execution instead of creating two orders.
//
// The outbox event(s) it writes are never hand-built here: Order
// itself records what happened (domain.OrderCreated,
// domain.OrderConfirmed/domain.OrderFailed) as it happens, and persist
// only translates those into events.Envelope — the use case moves
// events from the domain to the outbox, it does not invent them.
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
// walletID is empty for the original golden path (charge through
// PaymentGateway, synchronously, before returning); non-empty means
// "pay from this wallet instead" — the order is left Pending and
// persisted as-is, and wallet-ledger's settlement consumer confirms
// or fails it later, asynchronously, over Kafka (ADR 0011). Nothing
// about the walletID=="" path below changed.
func (uc *CreateOrderUseCase) Execute(ctx context.Context, idempotencyKey, customerID, walletID string, items []domain.LineItem) (*domain.Order, error) {
	lockKey := "order:create:" + idempotencyKey

	var result *domain.Order
	err := redislock.WithLock(ctx, uc.redis, lockKey, 10*time.Second, func(ctx context.Context) error {
		order, err := domain.NewOrder(customerID, walletID, items)
		if err != nil {
			return fmt.Errorf("create order: %w", err)
		}

		if walletID == "" {
			chargeErr := uc.charge(ctx, order)
			if chargeErr != nil {
				if failErr := order.Fail(); failErr != nil {
					return failErr
				}
				uc.logger.WarnContext(ctx, "payment declined", "order_id", order.ID, "error", chargeErr)
			} else if err := order.Confirm(); err != nil {
				return err
			}
		}

		if err := persistOrder(ctx, uc.repo, uc.outbox, order); err != nil {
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

// persistOrder saves order and writes every domain event it has
// recorded to the outbox, in one transaction. It is a free function,
// not a method, because SettleOrderUseCase needs the exact same
// sequence (translate recorded events, clear them, save + write
// atomically) for a different trigger — an async settlement event,
// not a synchronous HTTP request — over the same ports.OrderRepository
// and events.OutboxWriter. Nothing use-case-specific lives here.
func persistOrder(ctx context.Context, repo ports.OrderRepository, outbox events.OutboxWriter, order *domain.Order) error {
	envelopes, err := toEnvelopes(order)
	if err != nil {
		return fmt.Errorf("translate domain events: %w", err)
	}
	order.ClearEvents()

	return repo.WithTransaction(ctx, func(ctx context.Context, tx any) error {
		if err := repo.Save(ctx, tx, order); err != nil {
			return err
		}
		for _, envelope := range envelopes {
			if err := outbox.Write(ctx, tx, envelope); err != nil {
				return err
			}
		}
		return nil
	})
}

// toEnvelopes translates every domain event order recorded into a
// pkg/events.Envelope — the one place this service's domain events
// cross into the outbox's wire format. A domain event's exported
// fields are already the wire shape (see domain/events.go); this
// function's whole job is calling json.Marshal and nothing more.
func toEnvelopes(order *domain.Order) ([]events.Envelope, error) {
	domainEvents := order.Events()
	envelopes := make([]events.Envelope, 0, len(domainEvents))

	for _, event := range domainEvents {
		payload, err := json.Marshal(event)
		if err != nil {
			return nil, fmt.Errorf("marshal %s: %w", event.EventType(), err)
		}
		envelopes = append(envelopes, events.NewEnvelope(event.EventType(), payload, "Order", order.ID.String()))
	}

	return envelopes, nil
}
