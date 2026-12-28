// Package http adapts wallet-ledger's use cases to chi routes — same
// one job as example-orders' own http package: nothing else in this
// service imports chi or encodes/decodes JSON, and no use case knows
// it is being called over HTTP.
package http

import (
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"

	"github.com/ekiametis91/fintech-platform-kit/pkg/apierrors"
	"github.com/ekiametis91/fintech-platform-kit/pkg/money"
	"github.com/ekiametis91/fintech-platform-kit/services/wallet-ledger/internal/application/ports"
	"github.com/ekiametis91/fintech-platform-kit/services/wallet-ledger/internal/application/usecases"
	"github.com/ekiametis91/fintech-platform-kit/services/wallet-ledger/internal/domain"
	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
)

// Handler holds every use case this service exposes over HTTP.
type Handler struct {
	openWallet         *usecases.OpenWalletUseCase
	deposit            *usecases.DepositUseCase
	withdraw           *usecases.WithdrawUseCase
	transfer           *usecases.TransferUseCase
	getStatement       *usecases.GetStatementUseCase
	searchTransactions *usecases.SearchTransactionsUseCase
	logger             *slog.Logger
}

// NewHandler builds a Handler.
func NewHandler(
	openWallet *usecases.OpenWalletUseCase,
	deposit *usecases.DepositUseCase,
	withdraw *usecases.WithdrawUseCase,
	transfer *usecases.TransferUseCase,
	getStatement *usecases.GetStatementUseCase,
	searchTransactions *usecases.SearchTransactionsUseCase,
	logger *slog.Logger,
) *Handler {
	return &Handler{
		openWallet:         openWallet,
		deposit:            deposit,
		withdraw:           withdraw,
		transfer:           transfer,
		getStatement:       getStatement,
		searchTransactions: searchTransactions,
		logger:             logger,
	}
}

// Routes registers every endpoint onto r. authMiddleware is applied to
// every route that moves money or reads a wallet's own data — opening
// a wallet is the one call this demo leaves unauthenticated, the same
// way example-orders leaves order lookup unauthenticated.
func (h *Handler) Routes(r chi.Router, authMiddleware func(http.Handler) http.Handler) {
	r.Post("/wallets", h.handleOpenWallet)
	r.With(authMiddleware).Post("/wallets/{id}/deposits", h.handleDeposit)
	r.With(authMiddleware).Post("/wallets/{id}/withdrawals", h.handleWithdraw)
	r.With(authMiddleware).Post("/transfers", h.handleTransfer)
	r.With(authMiddleware).Get("/wallets/{id}/statement", h.handleGetStatement)
	r.With(authMiddleware).Get("/wallets/{id}/transactions", h.handleSearchTransactions)
}

type walletResponse struct {
	ID         string `json:"id"`
	OwnerID    string `json:"owner_id"`
	BalanceCts int64  `json:"balance_cents"`
	Currency   string `json:"currency"`
	Version    int64  `json:"version"`
}

func toWalletResponse(w *domain.Wallet) walletResponse {
	return walletResponse{
		ID:         w.ID.String(),
		OwnerID:    w.OwnerID,
		BalanceCts: w.Balance.Cents(),
		Currency:   string(w.Balance.Currency()),
		Version:    w.Version,
	}
}

func (h *Handler) handleOpenWallet(w http.ResponseWriter, r *http.Request) {
	var req struct {
		OwnerID  string `json:"owner_id"`
		Currency string `json:"currency"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		apierrors.WriteHTTP(w, apierrors.Validation("INVALID_BODY", "request body is not valid JSON"))
		return
	}
	if req.OwnerID == "" {
		apierrors.WriteHTTP(w, apierrors.Validation("MISSING_OWNER_ID", "owner_id is required"))
		return
	}
	if req.Currency == "" {
		apierrors.WriteHTTP(w, apierrors.Validation("MISSING_CURRENCY", "currency is required"))
		return
	}

	wallet, err := h.openWallet.Execute(r.Context(), req.OwnerID, money.Currency(req.Currency))
	if err != nil {
		h.logger.ErrorContext(r.Context(), "open wallet failed", "error", err)
		apierrors.WriteHTTP(w, apierrors.Internal(err))
		return
	}
	writeJSON(w, http.StatusCreated, toWalletResponse(wallet))
}

type amountRequest struct {
	IdempotencyKey string `json:"idempotency_key"`
	AmountCents    int64  `json:"amount_cents"`
	Currency       string `json:"currency"`
}

func (h *Handler) handleDeposit(w http.ResponseWriter, r *http.Request) {
	walletID, ok := h.parseWalletID(w, r)
	if !ok {
		return
	}

	var req amountRequest
	if !decodeAmountRequest(w, r, &req) {
		return
	}

	wallet, err := h.deposit.Execute(r.Context(), req.IdempotencyKey, walletID, money.FromCents(req.AmountCents, money.Currency(req.Currency)))
	if err != nil {
		apierrors.WriteHTTP(w, h.mapWalletError(r, "deposit failed", err))
		return
	}
	writeJSON(w, http.StatusOK, toWalletResponse(wallet))
}

func (h *Handler) handleWithdraw(w http.ResponseWriter, r *http.Request) {
	walletID, ok := h.parseWalletID(w, r)
	if !ok {
		return
	}

	var req amountRequest
	if !decodeAmountRequest(w, r, &req) {
		return
	}

	wallet, err := h.withdraw.Execute(r.Context(), req.IdempotencyKey, walletID, money.FromCents(req.AmountCents, money.Currency(req.Currency)))
	if err != nil {
		apierrors.WriteHTTP(w, h.mapWalletError(r, "withdraw failed", err))
		return
	}
	writeJSON(w, http.StatusOK, toWalletResponse(wallet))
}

func (h *Handler) handleTransfer(w http.ResponseWriter, r *http.Request) {
	var req struct {
		IdempotencyKey string `json:"idempotency_key"`
		FromWalletID   string `json:"from_wallet_id"`
		ToWalletID     string `json:"to_wallet_id"`
		AmountCents    int64  `json:"amount_cents"`
		Currency       string `json:"currency"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		apierrors.WriteHTTP(w, apierrors.Validation("INVALID_BODY", "request body is not valid JSON"))
		return
	}
	if req.IdempotencyKey == "" {
		apierrors.WriteHTTP(w, apierrors.Validation("MISSING_IDEMPOTENCY_KEY", "idempotency_key is required"))
		return
	}
	fromID, err := uuid.Parse(req.FromWalletID)
	if err != nil {
		apierrors.WriteHTTP(w, apierrors.Validation("INVALID_FROM_WALLET_ID", "from_wallet_id is not a valid UUID"))
		return
	}
	toID, err := uuid.Parse(req.ToWalletID)
	if err != nil {
		apierrors.WriteHTTP(w, apierrors.Validation("INVALID_TO_WALLET_ID", "to_wallet_id is not a valid UUID"))
		return
	}

	amount := money.FromCents(req.AmountCents, money.Currency(req.Currency))
	if err := h.transfer.Execute(r.Context(), req.IdempotencyKey, fromID, toID, amount); err != nil {
		apierrors.WriteHTTP(w, h.mapWalletError(r, "transfer failed", err))
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) handleGetStatement(w http.ResponseWriter, r *http.Request) {
	walletID, ok := h.parseWalletID(w, r)
	if !ok {
		return
	}

	entries, err := h.getStatement.Execute(r.Context(), walletID)
	if err != nil {
		h.logger.ErrorContext(r.Context(), "get statement failed", "error", err)
		apierrors.WriteHTTP(w, apierrors.Internal(err))
		return
	}

	type entryResponse struct {
		ID          string `json:"id"`
		Direction   string `json:"direction"`
		AmountCents int64  `json:"amount_cents"`
		Currency    string `json:"currency"`
		ReferenceID string `json:"reference_id"`
		Description string `json:"description"`
	}
	out := make([]entryResponse, 0, len(entries))
	for _, e := range entries {
		out = append(out, entryResponse{
			ID:          e.ID.String(),
			Direction:   string(e.Direction),
			AmountCents: e.Amount.Cents(),
			Currency:    string(e.Amount.Currency()),
			ReferenceID: e.ReferenceID,
			Description: e.Description,
		})
	}
	writeJSON(w, http.StatusOK, out)
}

func (h *Handler) handleSearchTransactions(w http.ResponseWriter, r *http.Request) {
	walletID, ok := h.parseWalletID(w, r)
	if !ok {
		return
	}

	filter := ports.TransactionSearchFilter{
		WalletID:    walletID,
		Direction:   r.URL.Query().Get("direction"),
		ReferenceID: r.URL.Query().Get("reference_id"),
	}

	views, err := h.searchTransactions.Execute(r.Context(), filter)
	if err != nil {
		h.logger.ErrorContext(r.Context(), "search transactions failed", "error", err)
		apierrors.WriteHTTP(w, apierrors.Internal(err))
		return
	}

	type transactionResponse struct {
		EntryID     string `json:"entry_id"`
		WalletID    string `json:"wallet_id"`
		OwnerID     string `json:"owner_id"`
		Direction   string `json:"direction"`
		AmountCents int64  `json:"amount_cents"`
		Currency    string `json:"currency"`
		ReferenceID string `json:"reference_id"`
		Description string `json:"description"`
	}

	response := make([]transactionResponse, len(views))
	for i, v := range views {
		response[i] = transactionResponse{
			EntryID:     v.EntryID.String(),
			WalletID:    v.WalletID.String(),
			OwnerID:     v.OwnerID,
			Direction:   v.Direction,
			AmountCents: v.AmountCents,
			Currency:    v.Currency,
			ReferenceID: v.ReferenceID,
			Description: v.Description,
		}
	}
	writeJSON(w, http.StatusOK, response)
}

func (h *Handler) parseWalletID(w http.ResponseWriter, r *http.Request) (uuid.UUID, bool) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		apierrors.WriteHTTP(w, apierrors.Validation("INVALID_WALLET_ID", "wallet id is not a valid UUID"))
		return uuid.UUID{}, false
	}
	return id, true
}

func decodeAmountRequest(w http.ResponseWriter, r *http.Request, req *amountRequest) bool {
	if err := json.NewDecoder(r.Body).Decode(req); err != nil {
		apierrors.WriteHTTP(w, apierrors.Validation("INVALID_BODY", "request body is not valid JSON"))
		return false
	}
	if req.IdempotencyKey == "" {
		apierrors.WriteHTTP(w, apierrors.Validation("MISSING_IDEMPOTENCY_KEY", "idempotency_key is required"))
		return false
	}
	return true
}

// mapWalletError is this service's one small catalog, covering every
// error Deposit/Withdraw/Transfer can return, in one place — the same
// "named catalog, static messages, business vs internal split"
// pattern example-orders' handler uses, extended here with Conflict
// (insufficient funds — the operation cannot proceed given the
// wallet's current state) and Forbidden (the fraud check denied it).
func (h *Handler) mapWalletError(r *http.Request, logMsg string, err error) *apierrors.Error {
	if errors.Is(err, ports.ErrWalletNotFound) {
		return apierrors.NotFound("WALLET_NOT_FOUND", "wallet not found")
	}

	var insufficient *domain.InsufficientFundsError
	if errors.As(err, &insufficient) {
		return apierrors.Conflict("INSUFFICIENT_FUNDS", "wallet does not have enough funds for this operation")
	}

	var invalidAmount *domain.InvalidAmountError
	if errors.As(err, &invalidAmount) {
		return apierrors.Validation("INVALID_AMOUNT", "amount must be a positive number of cents")
	}

	var fraudDenied *usecases.FraudCheckDeniedError
	if errors.As(err, &fraudDenied) {
		return apierrors.Forbidden("WITHDRAWAL_DENIED", "this withdrawal was not approved")
	}

	h.logger.ErrorContext(r.Context(), logMsg, "error", err)
	return apierrors.Internal(err)
}

func writeJSON(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(body)
}
