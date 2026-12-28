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
	"github.com/ekiametis91/fintech-platform-kit/pkg/auth"
	"github.com/ekiametis91/fintech-platform-kit/pkg/events"
	"github.com/ekiametis91/fintech-platform-kit/pkg/resilience"
	connectadapter "github.com/ekiametis91/fintech-platform-kit/services/wallet-ledger/internal/adapters/inbound/connect"
	walletv1 "github.com/ekiametis91/fintech-platform-kit/services/wallet-ledger/internal/adapters/inbound/connect/gen/wallet/v1"
	"github.com/ekiametis91/fintech-platform-kit/services/wallet-ledger/internal/adapters/inbound/connect/gen/wallet/v1/walletv1connect"
	"github.com/ekiametis91/fintech-platform-kit/services/wallet-ledger/internal/adapters/outbound/memory"
	"github.com/ekiametis91/fintech-platform-kit/services/wallet-ledger/internal/application/usecases"
)

// newTestServer wires the exact same in-memory adapters the REST
// adapter's own handler_test.go does, behind the ConnectRPC handler
// instead — proving the two adapters agree, not re-testing the use
// cases themselves.
func newTestServer(t *testing.T) (walletv1connect.WalletServiceClient, string) {
	t.Helper()
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))

	wallets := memory.NewWalletRepository()
	ledger := memory.NewLedgerRepository()
	outbox := events.NewInMemoryOutbox()
	idempotency := memory.NewIdempotencyStore()
	search := memory.NewTransactionSearch()
	fraudCheck := memory.NewFraudCheck(0)
	breaker := resilience.NewBreaker[bool](resilience.BreakerConfig{Name: "test", MaxRequestsHalfOpen: 1, OpenTimeout: time.Minute, TripOnConsecutiveFailures: 10})
	retryConfig := resilience.RetryConfig{MaxAttempts: 1, BaseDelay: time.Microsecond, MaxDelay: time.Microsecond}

	openWallet := usecases.NewOpenWalletUseCase(wallets, outbox)
	deposit := usecases.NewDepositUseCase(wallets, ledger, outbox, idempotency, logger)
	withdraw := usecases.NewWithdrawUseCase(wallets, ledger, outbox, idempotency, fraudCheck, breaker, retryConfig, logger)
	transfer := usecases.NewTransferUseCase(wallets, ledger, outbox, idempotency, logger)
	getStatement := usecases.NewGetStatementUseCase(ledger)
	searchTransactions := usecases.NewSearchTransactionsUseCase(search)

	handler := connectadapter.NewHandler(openWallet, deposit, withdraw, transfer, getStatement, searchTransactions, logger)

	issuer, err := auth.NewTokenIssuer([]byte("test-secret-at-least-32-bytes-long!"), "test-issuer")
	if err != nil {
		t.Fatalf("NewTokenIssuer: %v", err)
	}
	token, err := issuer.Issue("user-1", "tenant-1", []string{"customer"}, time.Minute)
	if err != nil {
		t.Fatalf("Issue: %v", err)
	}

	authInterceptor := connectadapter.AuthInterceptor(issuer, map[string]bool{
		walletv1connect.WalletServiceDepositProcedure:  true,
		walletv1connect.WalletServiceWithdrawProcedure: true,
		walletv1connect.WalletServiceTransferProcedure: true,
	})
	path, httpHandler := walletv1connect.NewWalletServiceHandler(handler, connectrpc.WithInterceptors(authInterceptor))

	mux := http.NewServeMux()
	mux.Handle(path, httpHandler)
	server := httptest.NewServer(mux)
	t.Cleanup(server.Close)

	client := walletv1connect.NewWalletServiceClient(server.Client(), server.URL)
	return client, token
}

func authed(req connectrpc.AnyRequest, token string) {
	req.Header().Set("Authorization", "Bearer "+token)
}

func TestOpenWalletDepositWithdraw(t *testing.T) {
	client, token := newTestServer(t)
	ctx := context.Background()

	openResp, err := client.OpenWallet(ctx, connectrpc.NewRequest(&walletv1.OpenWalletRequest{OwnerId: "owner-1", Currency: "BRL"}))
	if err != nil {
		t.Fatalf("OpenWallet: %v", err)
	}
	walletID := openResp.Msg.Wallet.Id

	depositReq := connectrpc.NewRequest(&walletv1.DepositRequest{IdempotencyKey: "dep-1", WalletId: walletID, AmountCents: 1000, Currency: "BRL"})
	authed(depositReq, token)
	depositResp, err := client.Deposit(ctx, depositReq)
	if err != nil {
		t.Fatalf("Deposit: %v", err)
	}
	if depositResp.Msg.Wallet.BalanceCents != 1000 {
		t.Fatalf("balance after deposit = %d, want 1000", depositResp.Msg.Wallet.BalanceCents)
	}

	withdrawReq := connectrpc.NewRequest(&walletv1.WithdrawRequest{IdempotencyKey: "wd-1", WalletId: walletID, AmountCents: 400, Currency: "BRL"})
	authed(withdrawReq, token)
	withdrawResp, err := client.Withdraw(ctx, withdrawReq)
	if err != nil {
		t.Fatalf("Withdraw: %v", err)
	}
	if withdrawResp.Msg.Wallet.BalanceCents != 600 {
		t.Fatalf("balance after withdraw = %d, want 600", withdrawResp.Msg.Wallet.BalanceCents)
	}
}

func TestWithdrawInsufficientFundsCarriesErrorDetailCode(t *testing.T) {
	client, token := newTestServer(t)
	ctx := context.Background()

	openResp, err := client.OpenWallet(ctx, connectrpc.NewRequest(&walletv1.OpenWalletRequest{OwnerId: "owner-1", Currency: "BRL"}))
	if err != nil {
		t.Fatalf("OpenWallet: %v", err)
	}

	withdrawReq := connectrpc.NewRequest(&walletv1.WithdrawRequest{IdempotencyKey: "wd-1", WalletId: openResp.Msg.Wallet.Id, AmountCents: 100, Currency: "BRL"})
	authed(withdrawReq, token)
	_, err = client.Withdraw(ctx, withdrawReq)

	var connectErr *connectrpc.Error
	if !errors.As(err, &connectErr) {
		t.Fatalf("error is not a *connect.Error: %v", err)
	}
	if connectErr.Code() != connectrpc.CodeFailedPrecondition {
		t.Fatalf("code = %v, want FailedPrecondition", connectErr.Code())
	}
	details := connectErr.Details()
	if len(details) != 1 {
		t.Fatalf("got %d error details, want 1", len(details))
	}
}

func TestDepositWithoutTokenIsUnauthenticated(t *testing.T) {
	client, _ := newTestServer(t)

	_, err := client.Deposit(context.Background(), connectrpc.NewRequest(&walletv1.DepositRequest{IdempotencyKey: "dep-1", WalletId: "00000000-0000-0000-0000-000000000000", AmountCents: 100, Currency: "BRL"}))
	if connectrpc.CodeOf(err) != connectrpc.CodeUnauthenticated {
		t.Fatalf("code = %v, want Unauthenticated", connectrpc.CodeOf(err))
	}
}

func TestTransferMovesFundsBetweenWallets(t *testing.T) {
	client, token := newTestServer(t)
	ctx := context.Background()

	fromResp, _ := client.OpenWallet(ctx, connectrpc.NewRequest(&walletv1.OpenWalletRequest{OwnerId: "owner-1", Currency: "BRL"}))
	toResp, _ := client.OpenWallet(ctx, connectrpc.NewRequest(&walletv1.OpenWalletRequest{OwnerId: "owner-2", Currency: "BRL"}))

	depositReq := connectrpc.NewRequest(&walletv1.DepositRequest{IdempotencyKey: "dep-1", WalletId: fromResp.Msg.Wallet.Id, AmountCents: 1000, Currency: "BRL"})
	authed(depositReq, token)
	if _, err := client.Deposit(ctx, depositReq); err != nil {
		t.Fatalf("Deposit: %v", err)
	}

	transferReq := connectrpc.NewRequest(&walletv1.TransferRequest{
		IdempotencyKey: "tr-1",
		FromWalletId:   fromResp.Msg.Wallet.Id,
		ToWalletId:     toResp.Msg.Wallet.Id,
		AmountCents:    400,
		Currency:       "BRL",
	})
	authed(transferReq, token)
	if _, err := client.Transfer(ctx, transferReq); err != nil {
		t.Fatalf("Transfer: %v", err)
	}

	statementReq := connectrpc.NewRequest(&walletv1.GetStatementRequest{WalletId: toResp.Msg.Wallet.Id})
	statementResp, err := client.GetStatement(ctx, statementReq)
	if err != nil {
		t.Fatalf("GetStatement: %v", err)
	}
	if len(statementResp.Msg.Entries) != 1 {
		t.Fatalf("got %d statement entries for the destination wallet, want 1", len(statementResp.Msg.Entries))
	}
}
