package http

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/ekiametis91/fintech-platform-kit/pkg/auth"
	"github.com/ekiametis91/fintech-platform-kit/pkg/events"
	"github.com/ekiametis91/fintech-platform-kit/pkg/resilience"
	"github.com/ekiametis91/fintech-platform-kit/services/wallet-ledger/internal/adapters/outbound/memory"
	"github.com/ekiametis91/fintech-platform-kit/services/wallet-ledger/internal/application/ports"
	"github.com/ekiametis91/fintech-platform-kit/services/wallet-ledger/internal/application/usecases"
	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
)

func discardLogger() *slog.Logger {
	return slog.New(slog.NewTextHandler(io.Discard, nil))
}

func newTestServer(t *testing.T) (http.Handler, string, *memory.TransactionSearch) {
	t.Helper()
	logger := discardLogger()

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

	handler := NewHandler(openWallet, deposit, withdraw, transfer, getStatement, searchTransactions, logger)

	issuer, err := auth.NewTokenIssuer([]byte("test-secret-at-least-32-bytes-long!"), "test-issuer")
	if err != nil {
		t.Fatalf("NewTokenIssuer: %v", err)
	}
	token, err := issuer.Issue("user-1", "tenant-1", []string{"customer"}, time.Minute)
	if err != nil {
		t.Fatalf("Issue: %v", err)
	}

	router := chi.NewRouter()
	handler.Routes(router, auth.Middleware(issuer))
	return router, token, search
}

func openWallet(t *testing.T, router http.Handler, ownerID string) string {
	t.Helper()
	body := bytes.NewBufferString(fmt.Sprintf(`{"owner_id":%q,"currency":"BRL"}`, ownerID))
	req := httptest.NewRequest(http.MethodPost, "/wallets", body)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusCreated {
		t.Fatalf("open wallet status = %d, want 201, body = %s", rec.Code, rec.Body.String())
	}

	var resp walletResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	return resp.ID
}

func errorCode(t *testing.T, rec *httptest.ResponseRecorder) string {
	t.Helper()
	var body struct {
		Error struct {
			Code string `json:"code"`
		} `json:"error"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("unmarshal error body: %v", err)
	}
	return body.Error.Code
}

func TestHandleOpenWalletThenDepositThenWithdraw(t *testing.T) {
	router, token, _ := newTestServer(t)
	walletID := openWallet(t, router, "owner-1")

	depositBody := bytes.NewBufferString(`{"idempotency_key":"dep-1","amount_cents":1000,"currency":"BRL"}`)
	depositReq := httptest.NewRequest(http.MethodPost, "/wallets/"+walletID+"/deposits", depositBody)
	depositReq.Header.Set("Authorization", "Bearer "+token)
	depositRec := httptest.NewRecorder()
	router.ServeHTTP(depositRec, depositReq)
	if depositRec.Code != http.StatusOK {
		t.Fatalf("deposit status = %d, want 200, body = %s", depositRec.Code, depositRec.Body.String())
	}

	var afterDeposit walletResponse
	if err := json.Unmarshal(depositRec.Body.Bytes(), &afterDeposit); err != nil {
		t.Fatalf("unmarshal deposit response: %v", err)
	}
	if afterDeposit.BalanceCts != 1000 {
		t.Fatalf("balance after deposit = %d, want 1000", afterDeposit.BalanceCts)
	}

	withdrawBody := bytes.NewBufferString(`{"idempotency_key":"wd-1","amount_cents":400,"currency":"BRL"}`)
	withdrawReq := httptest.NewRequest(http.MethodPost, "/wallets/"+walletID+"/withdrawals", withdrawBody)
	withdrawReq.Header.Set("Authorization", "Bearer "+token)
	withdrawRec := httptest.NewRecorder()
	router.ServeHTTP(withdrawRec, withdrawReq)
	if withdrawRec.Code != http.StatusOK {
		t.Fatalf("withdraw status = %d, want 200, body = %s", withdrawRec.Code, withdrawRec.Body.String())
	}

	var afterWithdraw walletResponse
	if err := json.Unmarshal(withdrawRec.Body.Bytes(), &afterWithdraw); err != nil {
		t.Fatalf("unmarshal withdraw response: %v", err)
	}
	if afterWithdraw.BalanceCts != 600 {
		t.Fatalf("balance after withdraw = %d, want 600", afterWithdraw.BalanceCts)
	}
}

func TestHandleWithdrawRejectsInsufficientFunds(t *testing.T) {
	router, token, _ := newTestServer(t)
	walletID := openWallet(t, router, "owner-1")

	body := bytes.NewBufferString(`{"idempotency_key":"wd-1","amount_cents":100,"currency":"BRL"}`)
	req := httptest.NewRequest(http.MethodPost, "/wallets/"+walletID+"/withdrawals", body)
	req.Header.Set("Authorization", "Bearer "+token)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)

	if rec.Code != http.StatusConflict {
		t.Fatalf("status = %d, want 409, body = %s", rec.Code, rec.Body.String())
	}
	if code := errorCode(t, rec); code != "INSUFFICIENT_FUNDS" {
		t.Fatalf("error.code = %q, want INSUFFICIENT_FUNDS", code)
	}
}

func TestHandleDepositRequiresAuth(t *testing.T) {
	router, _, _ := newTestServer(t)
	walletID := openWallet(t, router, "owner-1")

	body := bytes.NewBufferString(`{"idempotency_key":"dep-1","amount_cents":1000,"currency":"BRL"}`)
	req := httptest.NewRequest(http.MethodPost, "/wallets/"+walletID+"/deposits", body)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)

	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("status = %d, want 401", rec.Code)
	}
}

func TestHandleTransferMovesFundsBetweenWallets(t *testing.T) {
	router, token, _ := newTestServer(t)
	fromID := openWallet(t, router, "owner-1")
	toID := openWallet(t, router, "owner-2")

	depositBody := bytes.NewBufferString(`{"idempotency_key":"dep-1","amount_cents":1000,"currency":"BRL"}`)
	depositReq := httptest.NewRequest(http.MethodPost, "/wallets/"+fromID+"/deposits", depositBody)
	depositReq.Header.Set("Authorization", "Bearer "+token)
	router.ServeHTTP(httptest.NewRecorder(), depositReq)

	transferBody := bytes.NewBufferString(fmt.Sprintf(`{"idempotency_key":"tr-1","from_wallet_id":%q,"to_wallet_id":%q,"amount_cents":400,"currency":"BRL"}`, fromID, toID))
	transferReq := httptest.NewRequest(http.MethodPost, "/transfers", transferBody)
	transferReq.Header.Set("Authorization", "Bearer "+token)
	transferRec := httptest.NewRecorder()
	router.ServeHTTP(transferRec, transferReq)

	if transferRec.Code != http.StatusNoContent {
		t.Fatalf("transfer status = %d, want 204, body = %s", transferRec.Code, transferRec.Body.String())
	}

	statementReq := httptest.NewRequest(http.MethodGet, "/wallets/"+toID+"/statement", nil)
	statementReq.Header.Set("Authorization", "Bearer "+token)
	statementRec := httptest.NewRecorder()
	router.ServeHTTP(statementRec, statementReq)

	if statementRec.Code != http.StatusOK {
		t.Fatalf("statement status = %d, want 200, body = %s", statementRec.Code, statementRec.Body.String())
	}
	var entries []map[string]any
	if err := json.Unmarshal(statementRec.Body.Bytes(), &entries); err != nil {
		t.Fatalf("unmarshal statement: %v", err)
	}
	if len(entries) != 1 {
		t.Fatalf("got %d statement entries for the destination wallet, want 1", len(entries))
	}
}

func TestHandleOpenWalletRejectsMissingOwnerID(t *testing.T) {
	router, _, _ := newTestServer(t)

	body := bytes.NewBufferString(`{"currency":"BRL"}`)
	req := httptest.NewRequest(http.MethodPost, "/wallets", body)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400", rec.Code)
	}
	if code := errorCode(t, rec); code != "MISSING_OWNER_ID" {
		t.Fatalf("error.code = %q, want MISSING_OWNER_ID", code)
	}
}

func TestHandleSearchTransactionsReturnsSnakeCaseFields(t *testing.T) {
	router, token, search := newTestServer(t)
	walletID := openWallet(t, router, "owner-1")
	parsedWalletID, err := uuid.Parse(walletID)
	if err != nil {
		t.Fatalf("parse wallet id: %v", err)
	}

	entryID := uuid.New()
	if err := search.Index(context.Background(), ports.TransactionView{
		EntryID:     entryID,
		WalletID:    parsedWalletID,
		OwnerID:     "owner-1",
		Direction:   "credit",
		AmountCents: 1000,
		Currency:    "BRL",
		ReferenceID: "ref-1",
		Description: "deposit",
	}); err != nil {
		t.Fatalf("Index: %v", err)
	}

	req := httptest.NewRequest(http.MethodGet, "/wallets/"+walletID+"/transactions", nil)
	req.Header.Set("Authorization", "Bearer "+token)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200, body = %s", rec.Code, rec.Body.String())
	}

	var views []map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &views); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if len(views) != 1 {
		t.Fatalf("got %d views, want 1", len(views))
	}
	for _, field := range []string{"entry_id", "wallet_id", "owner_id", "direction", "amount_cents", "currency", "reference_id", "description"} {
		if _, ok := views[0][field]; !ok {
			t.Fatalf("response missing snake_case field %q: %+v", field, views[0])
		}
	}
	if views[0]["entry_id"] != entryID.String() {
		t.Fatalf("entry_id = %v, want %s", views[0]["entry_id"], entryID.String())
	}
}
