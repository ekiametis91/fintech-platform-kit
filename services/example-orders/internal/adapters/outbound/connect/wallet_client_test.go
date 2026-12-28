package connect_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	connectrpc "connectrpc.com/connect"
	outboundconnect "github.com/ekiametis91/fintech-platform-kit/services/example-orders/internal/adapters/outbound/connect"
	walletv1 "github.com/ekiametis91/fintech-platform-kit/services/example-orders/internal/adapters/outbound/connect/gen/wallet/v1"
	"github.com/ekiametis91/fintech-platform-kit/services/example-orders/internal/adapters/outbound/connect/gen/wallet/v1/walletv1connect"
)

// fakeWalletService is a real ConnectRPC server — a real wire call
// goes over a real httptest.Server — standing in for wallet-ledger
// itself. It embeds UnimplementedWalletServiceHandler and overrides
// only Withdraw, the one RPC WalletClient ever calls.
type fakeWalletService struct {
	walletv1connect.UnimplementedWalletServiceHandler
	// wantAuth, when set, is asserted against the request's bearer
	// token — proving WalletClient actually sends the token it was
	// built with, not just that it compiles against the right
	// interface.
	wantAuth string
	code     connectrpc.Code
	message  string
}

func (f *fakeWalletService) Withdraw(ctx context.Context, req *connectrpc.Request[walletv1.WithdrawRequest]) (*connectrpc.Response[walletv1.WithdrawResponse], error) {
	if f.wantAuth != "" && req.Header().Get("Authorization") != "Bearer "+f.wantAuth {
		return nil, connectrpc.NewError(connectrpc.CodeUnauthenticated, errUnauthenticated)
	}
	if f.code != 0 {
		return nil, connectrpc.NewError(f.code, errFromMessage(f.message))
	}
	return connectrpc.NewResponse(&walletv1.WithdrawResponse{}), nil
}

type simpleError string

func (e simpleError) Error() string { return string(e) }

var errUnauthenticated = simpleError("unauthenticated")

func errFromMessage(msg string) error { return simpleError(msg) }

func newTestServer(t *testing.T, svc *fakeWalletService, token string) (*httptest.Server, *outboundconnect.WalletClient) {
	t.Helper()
	path, handler := walletv1connect.NewWalletServiceHandler(svc)
	mux := http.NewServeMux()
	mux.Handle(path, handler)
	server := httptest.NewServer(mux)
	t.Cleanup(server.Close)

	client := outboundconnect.NewWalletClient(server.Client(), server.URL, token)
	return server, client
}

func TestWithdrawReturnsPaidOnSuccess(t *testing.T) {
	_, client := newTestServer(t, &fakeWalletService{wantAuth: "test-token"}, "test-token")

	paid, err := client.Withdraw(context.Background(), "order-settlement:order-1", "wallet-1", 1200, "BRL")
	if err != nil {
		t.Fatalf("Withdraw() error = %v", err)
	}
	if !paid {
		t.Fatal("paid = false, want true")
	}
}

func TestWithdrawReturnsNotPaidOnBusinessRejection(t *testing.T) {
	_, client := newTestServer(t, &fakeWalletService{code: connectrpc.CodeFailedPrecondition, message: "insufficient funds"}, "test-token")

	paid, err := client.Withdraw(context.Background(), "order-settlement:order-2", "wallet-1", 1200, "BRL")
	if err != nil {
		t.Fatalf("Withdraw() error = %v, want nil — a business rejection is not a call failure", err)
	}
	if paid {
		t.Fatal("paid = true, want false")
	}
}

func TestWithdrawReturnsErrorOnUnexpectedFailure(t *testing.T) {
	_, client := newTestServer(t, &fakeWalletService{code: connectrpc.CodeInternal, message: "boom"}, "test-token")

	_, err := client.Withdraw(context.Background(), "order-settlement:order-3", "wallet-1", 1200, "BRL")
	if err == nil {
		t.Fatal("Withdraw() error = nil, want a non-nil error for an unexpected failure")
	}
}

func TestWithdrawSendsTheGivenToken(t *testing.T) {
	_, client := newTestServer(t, &fakeWalletService{wantAuth: "the-right-token"}, "the-right-token")

	if _, err := client.Withdraw(context.Background(), "order-settlement:order-4", "wallet-1", 1200, "BRL"); err != nil {
		t.Fatalf("Withdraw() error = %v, want nil — the fake only accepts the token WalletClient was built with", err)
	}
}
