// Package connect adapts this service's use cases to ConnectRPC — the
// synchronous, internal transport the BFF and other services call
// this service through (ADR 0010), alongside (never instead of) the
// REST adapter in internal/adapters/inbound/http. Like that package,
// it is the only one that imports connectrpc.com/connect or the
// generated protobuf types: a use case never knows which transport
// called it.
package connect

import (
	"context"
	"errors"
	"log/slog"

	connectrpc "connectrpc.com/connect"
	"github.com/ekiametis91/fintech-platform-kit/pkg/apierrors"
	"github.com/ekiametis91/fintech-platform-kit/pkg/money"
	ordersv1 "github.com/ekiametis91/fintech-platform-kit/services/example-orders/internal/adapters/inbound/connect/gen/orders/v1"
	"github.com/ekiametis91/fintech-platform-kit/services/example-orders/internal/adapters/inbound/connect/gen/orders/v1/ordersv1connect"
	"github.com/ekiametis91/fintech-platform-kit/services/example-orders/internal/application/ports"
	"github.com/ekiametis91/fintech-platform-kit/services/example-orders/internal/application/usecases"
	"github.com/ekiametis91/fintech-platform-kit/services/example-orders/internal/domain"
	"github.com/google/uuid"
)

var _ ordersv1connect.OrdersServiceHandler = (*Handler)(nil)

// Handler implements ordersv1connect.OrdersServiceHandler. It holds
// the exact same use cases internal/adapters/inbound/http.Handler
// does — both are thin translation layers over the one application
// layer, never a second implementation of the business logic.
type Handler struct {
	createOrder *usecases.CreateOrderUseCase
	getOrder    *usecases.GetOrderUseCase
	logger      *slog.Logger
}

// NewHandler builds a Handler.
func NewHandler(createOrder *usecases.CreateOrderUseCase, getOrder *usecases.GetOrderUseCase, logger *slog.Logger) *Handler {
	return &Handler{createOrder: createOrder, getOrder: getOrder, logger: logger}
}

func (h *Handler) CreateOrder(ctx context.Context, req *connectrpc.Request[ordersv1.CreateOrderRequest]) (*connectrpc.Response[ordersv1.CreateOrderResponse], error) {
	msg := req.Msg
	if msg.IdempotencyKey == "" {
		return nil, toConnectError(apierrors.Validation("MISSING_IDEMPOTENCY_KEY", "idempotency_key is required"))
	}
	if len(msg.Items) == 0 {
		return nil, toConnectError(apierrors.Validation("EMPTY_ITEMS", "items must not be empty"))
	}

	items := make([]domain.LineItem, 0, len(msg.Items))
	for _, i := range msg.Items {
		items = append(items, domain.LineItem{
			SKU:       i.Sku,
			Quantity:  int(i.Quantity),
			UnitPrice: money.FromCents(i.UnitPriceCents, money.Currency(i.Currency)),
		})
	}

	order, err := h.createOrder.Execute(ctx, msg.IdempotencyKey, msg.CustomerId, msg.WalletId, items)
	if err != nil {
		return nil, toConnectError(h.createOrderError(ctx, err))
	}

	return connectrpc.NewResponse(&ordersv1.CreateOrderResponse{Order: toProtoOrder(order)}), nil
}

// createOrderError is this action's own small catalog, duplicated
// from internal/adapters/inbound/http.Handler's method of the same
// name rather than shared — the same "each inbound adapter owns its
// own thin error-translation switch" choice this kit's two outbox
// relay packages already make for a different kind of duplication.
// If this pair of switches ever drifts in a way that matters, that is
// the signal to extract a shared classifier, not a bug by itself.
func (h *Handler) createOrderError(ctx context.Context, err error) *apierrors.Error {
	switch {
	case errors.Is(err, domain.ErrEmptyOrder):
		return apierrors.Validation("EMPTY_ORDER", "an order must have at least one line item")
	case errors.Is(err, money.ErrCurrencyMismatch):
		return apierrors.Validation("CURRENCY_MISMATCH", "all line items must share one currency")
	default:
		h.logger.ErrorContext(ctx, "create order failed", "error", err)
		return apierrors.Internal(err)
	}
}

func (h *Handler) GetOrder(ctx context.Context, req *connectrpc.Request[ordersv1.GetOrderRequest]) (*connectrpc.Response[ordersv1.GetOrderResponse], error) {
	id, err := uuid.Parse(req.Msg.Id)
	if err != nil {
		return nil, toConnectError(apierrors.Validation("INVALID_ORDER_ID", "order id is not a valid UUID"))
	}

	order, err := h.getOrder.Execute(ctx, id)
	if err != nil {
		if errors.Is(err, ports.ErrOrderNotFound) {
			return nil, toConnectError(apierrors.NotFound("ORDER_NOT_FOUND", "order not found"))
		}
		h.logger.ErrorContext(ctx, "get order failed", "error", err)
		return nil, toConnectError(apierrors.Internal(err))
	}

	return connectrpc.NewResponse(&ordersv1.GetOrderResponse{Order: toProtoOrder(order)}), nil
}

func toProtoOrder(order *domain.Order) *ordersv1.Order {
	return &ordersv1.Order{
		Id:         order.ID.String(),
		CustomerId: order.CustomerID,
		TotalCents: order.Total.Cents(),
		Currency:   string(order.Total.Currency()),
		Status:     string(order.Status),
		WalletId:   order.WalletID,
	}
}
