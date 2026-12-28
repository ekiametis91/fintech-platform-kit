// Package http adapts this service's use cases to chi routes. It is the
// only package in this service that imports chi or encodes/decodes
// JSON — a use case never knows it is being called over HTTP.
package http

import (
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"

	"github.com/ekiametis91/fintech-platform-kit/pkg/apierrors"
	"github.com/ekiametis91/fintech-platform-kit/pkg/money"
	"github.com/ekiametis91/fintech-platform-kit/services/example-orders/internal/application/ports"
	"github.com/ekiametis91/fintech-platform-kit/services/example-orders/internal/application/usecases"
	"github.com/ekiametis91/fintech-platform-kit/services/example-orders/internal/domain"
	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
)

// Handler holds this service's use cases and exposes them as
// http.HandlerFuncs registered onto a chi.Router by Routes.
type Handler struct {
	createOrder *usecases.CreateOrderUseCase
	getOrder    *usecases.GetOrderUseCase
	logger      *slog.Logger
}

// NewHandler builds a Handler.
func NewHandler(createOrder *usecases.CreateOrderUseCase, getOrder *usecases.GetOrderUseCase, logger *slog.Logger) *Handler {
	return &Handler{createOrder: createOrder, getOrder: getOrder, logger: logger}
}

// Routes registers this service's endpoints onto r. authMiddleware is
// applied only to the routes that need an authenticated caller —
// CreateOrder, in this demo — so Routes takes it as a parameter instead
// of hard-wiring pkg/auth into every route.
func (h *Handler) Routes(r chi.Router, authMiddleware func(http.Handler) http.Handler) {
	r.With(authMiddleware).Post("/orders", h.handleCreateOrder)
	r.Get("/orders/{id}", h.handleGetOrder)
}

type lineItemRequest struct {
	SKU            string `json:"sku"`
	Quantity       int    `json:"quantity"`
	UnitPriceCents int64  `json:"unit_price_cents"`
	Currency       string `json:"currency"`
}

type createOrderRequest struct {
	IdempotencyKey string `json:"idempotency_key"`
	CustomerID     string `json:"customer_id"`
	// WalletID, when set, pays this order from a wallet-ledger
	// balance instead of through PaymentGateway — see ADR 0011. Omit
	// it for the original, synchronous card-charge path.
	WalletID string            `json:"wallet_id,omitempty"`
	Items    []lineItemRequest `json:"items"`
}

type orderResponse struct {
	ID         string `json:"id"`
	CustomerID string `json:"customer_id"`
	WalletID   string `json:"wallet_id,omitempty"`
	TotalCents int64  `json:"total_cents"`
	Currency   string `json:"currency"`
	Status     string `json:"status"`
}

func toOrderResponse(order *domain.Order) orderResponse {
	return orderResponse{
		ID:         order.ID.String(),
		CustomerID: order.CustomerID,
		WalletID:   order.WalletID,
		TotalCents: order.Total.Cents(),
		Currency:   string(order.Total.Currency()),
		Status:     string(order.Status),
	}
}

func (h *Handler) handleCreateOrder(w http.ResponseWriter, r *http.Request) {
	var req createOrderRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		apierrors.WriteHTTP(w, apierrors.Validation("INVALID_BODY", "request body is not valid JSON"))
		return
	}
	if req.IdempotencyKey == "" {
		apierrors.WriteHTTP(w, apierrors.Validation("MISSING_IDEMPOTENCY_KEY", "idempotency_key is required"))
		return
	}
	if len(req.Items) == 0 {
		apierrors.WriteHTTP(w, apierrors.Validation("EMPTY_ITEMS", "items must not be empty"))
		return
	}

	items := make([]domain.LineItem, 0, len(req.Items))
	for _, i := range req.Items {
		items = append(items, domain.LineItem{
			SKU:       i.SKU,
			Quantity:  i.Quantity,
			UnitPrice: money.FromCents(i.UnitPriceCents, money.Currency(i.Currency)),
		})
	}

	order, err := h.createOrder.Execute(r.Context(), req.IdempotencyKey, req.CustomerID, req.WalletID, items)
	if err != nil {
		apierrors.WriteHTTP(w, h.createOrderError(r, err))
		return
	}

	writeJSON(w, http.StatusCreated, toOrderResponse(order))
}

// createOrderError is this action's own small catalog: every error
// CreateOrderUseCase.Execute can return, mapped to the one static,
// request-data-free *apierrors.Error a client sees for it. A case this
// switch does not recognize falls through to apierrors.Internal, after
// the raw error (never shown to the client) is logged for whoever is
// on call.
func (h *Handler) createOrderError(r *http.Request, err error) *apierrors.Error {
	switch {
	case errors.Is(err, domain.ErrEmptyOrder):
		return apierrors.Validation("EMPTY_ORDER", "an order must have at least one line item")
	case errors.Is(err, money.ErrCurrencyMismatch):
		return apierrors.Validation("CURRENCY_MISMATCH", "all line items must share one currency")
	default:
		h.logger.ErrorContext(r.Context(), "create order failed", "error", err)
		return apierrors.Internal(err)
	}
}

func (h *Handler) handleGetOrder(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		apierrors.WriteHTTP(w, apierrors.Validation("INVALID_ORDER_ID", "order id is not a valid UUID"))
		return
	}

	order, err := h.getOrder.Execute(r.Context(), id)
	if err != nil {
		if errors.Is(err, ports.ErrOrderNotFound) {
			apierrors.WriteHTTP(w, apierrors.NotFound("ORDER_NOT_FOUND", "order not found"))
			return
		}
		h.logger.ErrorContext(r.Context(), "get order failed", "error", err)
		apierrors.WriteHTTP(w, apierrors.Internal(err))
		return
	}

	writeJSON(w, http.StatusOK, toOrderResponse(order))
}

func writeJSON(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(body)
}
