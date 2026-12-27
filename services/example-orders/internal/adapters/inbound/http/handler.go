// Package http adapts this service's use cases to chi routes. It is the
// only package in this service that imports chi or encodes/decodes
// JSON — a use case never knows it is being called over HTTP.
package http

import (
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"

	"github.com/ekiametis91/go-fintech-saas-kit/pkg/money"
	"github.com/ekiametis91/go-fintech-saas-kit/services/example-orders/internal/application/ports"
	"github.com/ekiametis91/go-fintech-saas-kit/services/example-orders/internal/application/usecases"
	"github.com/ekiametis91/go-fintech-saas-kit/services/example-orders/internal/domain"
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
	IdempotencyKey string            `json:"idempotency_key"`
	CustomerID     string            `json:"customer_id"`
	Items          []lineItemRequest `json:"items"`
}

type orderResponse struct {
	ID         string `json:"id"`
	CustomerID string `json:"customer_id"`
	TotalCents int64  `json:"total_cents"`
	Currency   string `json:"currency"`
	Status     string `json:"status"`
}

func toOrderResponse(order *domain.Order) orderResponse {
	return orderResponse{
		ID:         order.ID.String(),
		CustomerID: order.CustomerID,
		TotalCents: order.Total.Cents(),
		Currency:   string(order.Total.Currency()),
		Status:     string(order.Status),
	}
}

func (h *Handler) handleCreateOrder(w http.ResponseWriter, r *http.Request) {
	var req createOrderRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON body")
		return
	}
	if req.IdempotencyKey == "" {
		writeError(w, http.StatusBadRequest, "idempotency_key is required")
		return
	}
	if len(req.Items) == 0 {
		writeError(w, http.StatusBadRequest, "items must not be empty")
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

	order, err := h.createOrder.Execute(r.Context(), req.IdempotencyKey, req.CustomerID, items)
	if err != nil {
		h.logger.ErrorContext(r.Context(), "create order failed", "error", err)
		switch {
		case errors.Is(err, domain.ErrEmptyOrder), errors.Is(err, money.ErrCurrencyMismatch):
			writeError(w, http.StatusBadRequest, err.Error())
		default:
			writeError(w, http.StatusInternalServerError, "failed to create order")
		}
		return
	}

	writeJSON(w, http.StatusCreated, toOrderResponse(order))
}

func (h *Handler) handleGetOrder(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid order id")
		return
	}

	order, err := h.getOrder.Execute(r.Context(), id)
	if err != nil {
		if errors.Is(err, ports.ErrOrderNotFound) {
			writeError(w, http.StatusNotFound, "order not found")
			return
		}
		writeError(w, http.StatusInternalServerError, "failed to fetch order")
		return
	}

	writeJSON(w, http.StatusOK, toOrderResponse(order))
}

func writeJSON(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(body)
}

func writeError(w http.ResponseWriter, status int, message string) {
	writeJSON(w, status, map[string]string{"error": message})
}
