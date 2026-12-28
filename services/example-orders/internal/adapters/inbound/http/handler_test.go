package http

import (
	"bytes"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
	"github.com/ekiametis91/fintech-platform-kit/pkg/auth"
	"github.com/ekiametis91/fintech-platform-kit/pkg/events"
	"github.com/ekiametis91/fintech-platform-kit/services/example-orders/internal/adapters/outbound/memory"
	"github.com/ekiametis91/fintech-platform-kit/services/example-orders/internal/application/usecases"
	"github.com/go-chi/chi/v5"
	"github.com/redis/go-redis/v9"
)

func newTestServer(t *testing.T) (http.Handler, string) {
	t.Helper()
	mr := miniredis.RunT(t)
	redisClient := redis.NewClient(&redis.Options{Addr: mr.Addr()})
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))

	repo := memory.NewOrderRepository()
	outbox := events.NewInMemoryOutbox()
	gateway := memory.NewFakePaymentGateway(0)

	createOrder := usecases.NewCreateOrderUseCase(repo, outbox, gateway, redisClient, nil, logger)
	getOrder := usecases.NewGetOrderUseCase(repo)
	handler := NewHandler(createOrder, getOrder, logger)

	issuer, err := auth.NewTokenIssuer([]byte("test-secret-at-least-32-bytes-long!"), "test-issuer")
	if err != nil {
		t.Fatalf("NewTokenIssuer() error = %v", err)
	}
	token, err := issuer.Issue("user-1", "tenant-1", []string{"customer"}, time.Minute)
	if err != nil {
		t.Fatalf("Issue() error = %v", err)
	}

	router := chi.NewRouter()
	handler.Routes(router, auth.Middleware(issuer))
	return router, token
}

func TestHandleCreateOrderRequiresAuth(t *testing.T) {
	router, _ := newTestServer(t)

	body := bytes.NewBufferString(`{"idempotency_key":"k1","customer_id":"c1","items":[{"sku":"s1","quantity":1,"unit_price_cents":100,"currency":"BRL"}]}`)
	req := httptest.NewRequest(http.MethodPost, "/orders", body)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)

	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("status = %d, want 401", rec.Code)
	}
}

func TestHandleCreateOrderThenGetOrder(t *testing.T) {
	router, token := newTestServer(t)

	body := bytes.NewBufferString(`{"idempotency_key":"k1","customer_id":"c1","items":[{"sku":"s1","quantity":2,"unit_price_cents":500,"currency":"BRL"}]}`)
	req := httptest.NewRequest(http.MethodPost, "/orders", body)
	req.Header.Set("Authorization", "Bearer "+token)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)

	if rec.Code != http.StatusCreated {
		t.Fatalf("create status = %d, want 201, body = %s", rec.Code, rec.Body.String())
	}

	var created orderResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &created); err != nil {
		t.Fatalf("unmarshal create response: %v", err)
	}
	if created.TotalCents != 1000 {
		t.Fatalf("TotalCents = %d, want 1000", created.TotalCents)
	}
	if created.Status != "confirmed" {
		t.Fatalf("Status = %q, want confirmed", created.Status)
	}

	getReq := httptest.NewRequest(http.MethodGet, "/orders/"+created.ID, nil)
	getRec := httptest.NewRecorder()
	router.ServeHTTP(getRec, getReq)

	if getRec.Code != http.StatusOK {
		t.Fatalf("get status = %d, want 200, body = %s", getRec.Code, getRec.Body.String())
	}

	var fetched orderResponse
	if err := json.Unmarshal(getRec.Body.Bytes(), &fetched); err != nil {
		t.Fatalf("unmarshal get response: %v", err)
	}
	if fetched.ID != created.ID {
		t.Fatalf("fetched ID = %q, want %q", fetched.ID, created.ID)
	}
}

func TestHandleGetOrderNotFound(t *testing.T) {
	router, _ := newTestServer(t)

	req := httptest.NewRequest(http.MethodGet, "/orders/00000000-0000-0000-0000-000000000000", nil)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)

	if rec.Code != http.StatusNotFound {
		t.Fatalf("status = %d, want 404", rec.Code)
	}

	var body struct {
		Error struct {
			Code    string `json:"code"`
			Message string `json:"message"`
		} `json:"error"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("unmarshal error response: %v", err)
	}
	if body.Error.Code != "ORDER_NOT_FOUND" {
		t.Fatalf("error.code = %q, want ORDER_NOT_FOUND", body.Error.Code)
	}
}

func TestHandleCreateOrderRejectsEmptyItems(t *testing.T) {
	router, token := newTestServer(t)

	body := bytes.NewBufferString(`{"idempotency_key":"k1","customer_id":"c1","items":[]}`)
	req := httptest.NewRequest(http.MethodPost, "/orders", body)
	req.Header.Set("Authorization", "Bearer "+token)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400", rec.Code)
	}

	var errBody struct {
		Error struct {
			Code    string `json:"code"`
			Message string `json:"message"`
		} `json:"error"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &errBody); err != nil {
		t.Fatalf("unmarshal error response: %v", err)
	}
	if errBody.Error.Code != "EMPTY_ITEMS" {
		t.Fatalf("error.code = %q, want EMPTY_ITEMS", errBody.Error.Code)
	}
}
