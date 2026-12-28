package connect_test

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	connectrpc "connectrpc.com/connect"
	"github.com/alicebob/miniredis/v2"
	"github.com/ekiametis91/fintech-platform-kit/pkg/auth"
	"github.com/ekiametis91/fintech-platform-kit/pkg/events"
	connectadapter "github.com/ekiametis91/fintech-platform-kit/services/example-orders/internal/adapters/inbound/connect"
	ordersv1 "github.com/ekiametis91/fintech-platform-kit/services/example-orders/internal/adapters/inbound/connect/gen/orders/v1"
	"github.com/ekiametis91/fintech-platform-kit/services/example-orders/internal/adapters/inbound/connect/gen/orders/v1/ordersv1connect"
	"github.com/ekiametis91/fintech-platform-kit/services/example-orders/internal/adapters/outbound/memory"
	"github.com/ekiametis91/fintech-platform-kit/services/example-orders/internal/application/usecases"
	"github.com/redis/go-redis/v9"
)

// newTestServer wires the exact same use cases the REST adapter's own
// handler_test.go does, behind the ConnectRPC handler instead — the
// point this package's tests exist to prove is that the two adapters
// agree, not that the use cases work (that is already covered where
// the use cases live).
func newTestServer(t *testing.T) (ordersv1connect.OrdersServiceClient, *auth.TokenIssuer, string) {
	t.Helper()
	mr := miniredis.RunT(t)
	redisClient := redis.NewClient(&redis.Options{Addr: mr.Addr()})
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))

	repo := memory.NewOrderRepository()
	outbox := events.NewInMemoryOutbox()
	gateway := memory.NewFakePaymentGateway(0)

	createOrder := usecases.NewCreateOrderUseCase(repo, outbox, gateway, redisClient, nil, logger)
	getOrder := usecases.NewGetOrderUseCase(repo)
	handler := connectadapter.NewHandler(createOrder, getOrder, logger)

	issuer, err := auth.NewTokenIssuer([]byte("test-secret-at-least-32-bytes-long!"), "test-issuer")
	if err != nil {
		t.Fatalf("NewTokenIssuer() error = %v", err)
	}
	token, err := issuer.Issue("user-1", "tenant-1", []string{"customer"}, time.Minute)
	if err != nil {
		t.Fatalf("Issue() error = %v", err)
	}

	authInterceptor := connectadapter.AuthInterceptor(issuer, map[string]bool{
		ordersv1connect.OrdersServiceCreateOrderProcedure: true,
	})
	path, httpHandler := ordersv1connect.NewOrdersServiceHandler(handler, connectrpc.WithInterceptors(authInterceptor))

	mux := http.NewServeMux()
	mux.Handle(path, httpHandler)
	server := httptest.NewServer(mux)
	t.Cleanup(server.Close)

	client := ordersv1connect.NewOrdersServiceClient(server.Client(), server.URL)
	return client, issuer, token
}

func TestCreateOrderThenGetOrder(t *testing.T) {
	client, _, token := newTestServer(t)
	ctx := context.Background()

	req := connectrpc.NewRequest(&ordersv1.CreateOrderRequest{
		IdempotencyKey: "k1",
		CustomerId:     "cust-1",
		Items: []*ordersv1.OrderItem{
			{Sku: "sku-1", Quantity: 2, UnitPriceCents: 1500, Currency: "BRL"},
		},
	})
	req.Header().Set("Authorization", "Bearer "+token)

	createResp, err := client.CreateOrder(ctx, req)
	if err != nil {
		t.Fatalf("CreateOrder: %v", err)
	}
	if createResp.Msg.Order.Status != "confirmed" {
		t.Fatalf("status = %q, want confirmed", createResp.Msg.Order.Status)
	}
	if createResp.Msg.Order.TotalCents != 3000 {
		t.Fatalf("total_cents = %d, want 3000", createResp.Msg.Order.TotalCents)
	}

	getResp, err := client.GetOrder(ctx, connectrpc.NewRequest(&ordersv1.GetOrderRequest{Id: createResp.Msg.Order.Id}))
	if err != nil {
		t.Fatalf("GetOrder: %v", err)
	}
	if getResp.Msg.Order.Id != createResp.Msg.Order.Id {
		t.Fatalf("GetOrder returned a different order")
	}
}

func TestCreateOrderWithoutTokenIsUnauthenticated(t *testing.T) {
	client, _, _ := newTestServer(t)

	_, err := client.CreateOrder(context.Background(), connectrpc.NewRequest(&ordersv1.CreateOrderRequest{
		IdempotencyKey: "k1",
		CustomerId:     "cust-1",
		Items:          []*ordersv1.OrderItem{{Sku: "sku-1", Quantity: 1, UnitPriceCents: 100, Currency: "BRL"}},
	}))
	if connectrpc.CodeOf(err) != connectrpc.CodeUnauthenticated {
		t.Fatalf("code = %v, want Unauthenticated", connectrpc.CodeOf(err))
	}
}

func TestGetOrderNotFoundCarriesErrorDetailCode(t *testing.T) {
	client, _, _ := newTestServer(t)

	_, err := client.GetOrder(context.Background(), connectrpc.NewRequest(&ordersv1.GetOrderRequest{Id: "00000000-0000-0000-0000-000000000000"}))
	var connectErr *connectrpc.Error
	if !errors.As(err, &connectErr) {
		t.Fatalf("error is not a *connect.Error: %v", err)
	}
	if connectErr.Code() != connectrpc.CodeNotFound {
		t.Fatalf("code = %v, want NotFound", connectErr.Code())
	}

	details := connectErr.Details()
	if len(details) != 1 {
		t.Fatalf("got %d error details, want 1", len(details))
	}
}

func TestCreateOrderRejectsEmptyItems(t *testing.T) {
	client, _, token := newTestServer(t)

	req := connectrpc.NewRequest(&ordersv1.CreateOrderRequest{IdempotencyKey: "k1", CustomerId: "cust-1"})
	req.Header().Set("Authorization", "Bearer "+token)

	_, err := client.CreateOrder(context.Background(), req)
	if connectrpc.CodeOf(err) != connectrpc.CodeInvalidArgument {
		t.Fatalf("code = %v, want InvalidArgument", connectrpc.CodeOf(err))
	}
}
