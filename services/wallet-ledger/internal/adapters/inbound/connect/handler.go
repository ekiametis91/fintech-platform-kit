// Package connect adapts wallet-ledger's use cases to ConnectRPC — see
// example-orders' package of the same name for why this exists
// alongside, not instead of, the REST adapter (ADR 0010).
package connect

import (
	"context"
	"errors"
	"log/slog"

	connectrpc "connectrpc.com/connect"
	"github.com/ekiametis91/fintech-platform-kit/pkg/apierrors"
	"github.com/ekiametis91/fintech-platform-kit/pkg/money"
	walletv1 "github.com/ekiametis91/fintech-platform-kit/services/wallet-ledger/internal/adapters/inbound/connect/gen/wallet/v1"
	"github.com/ekiametis91/fintech-platform-kit/services/wallet-ledger/internal/adapters/inbound/connect/gen/wallet/v1/walletv1connect"
	"github.com/ekiametis91/fintech-platform-kit/services/wallet-ledger/internal/application/ports"
	"github.com/ekiametis91/fintech-platform-kit/services/wallet-ledger/internal/application/usecases"
	"github.com/ekiametis91/fintech-platform-kit/services/wallet-ledger/internal/domain"
	"github.com/google/uuid"
)

var _ walletv1connect.WalletServiceHandler = (*Handler)(nil)

// Handler implements walletv1connect.WalletServiceHandler over the
// exact same use cases internal/adapters/inbound/http.Handler does.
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

func (h *Handler) OpenWallet(ctx context.Context, req *connectrpc.Request[walletv1.OpenWalletRequest]) (*connectrpc.Response[walletv1.OpenWalletResponse], error) {
	msg := req.Msg
	if msg.OwnerId == "" {
		return nil, toConnectError(apierrors.Validation("MISSING_OWNER_ID", "owner_id is required"))
	}

	wallet, err := h.openWallet.Execute(ctx, msg.OwnerId, money.Currency(msg.Currency))
	if err != nil {
		h.logger.ErrorContext(ctx, "open wallet failed", "error", err)
		return nil, toConnectError(apierrors.Internal(err))
	}
	return connectrpc.NewResponse(&walletv1.OpenWalletResponse{Wallet: toProtoWallet(wallet)}), nil
}

func (h *Handler) Deposit(ctx context.Context, req *connectrpc.Request[walletv1.DepositRequest]) (*connectrpc.Response[walletv1.DepositResponse], error) {
	msg := req.Msg
	if msg.IdempotencyKey == "" {
		return nil, toConnectError(apierrors.Validation("MISSING_IDEMPOTENCY_KEY", "idempotency_key is required"))
	}
	walletID, err := uuid.Parse(msg.WalletId)
	if err != nil {
		return nil, toConnectError(apierrors.Validation("INVALID_WALLET_ID", "wallet id is not a valid UUID"))
	}

	wallet, err := h.deposit.Execute(ctx, msg.IdempotencyKey, walletID, money.FromCents(msg.AmountCents, money.Currency(msg.Currency)))
	if err != nil {
		return nil, toConnectError(h.mapWalletError(ctx, "deposit failed", err))
	}
	return connectrpc.NewResponse(&walletv1.DepositResponse{Wallet: toProtoWallet(wallet)}), nil
}

func (h *Handler) Withdraw(ctx context.Context, req *connectrpc.Request[walletv1.WithdrawRequest]) (*connectrpc.Response[walletv1.WithdrawResponse], error) {
	msg := req.Msg
	if msg.IdempotencyKey == "" {
		return nil, toConnectError(apierrors.Validation("MISSING_IDEMPOTENCY_KEY", "idempotency_key is required"))
	}
	walletID, err := uuid.Parse(msg.WalletId)
	if err != nil {
		return nil, toConnectError(apierrors.Validation("INVALID_WALLET_ID", "wallet id is not a valid UUID"))
	}

	wallet, err := h.withdraw.Execute(ctx, msg.IdempotencyKey, walletID, money.FromCents(msg.AmountCents, money.Currency(msg.Currency)))
	if err != nil {
		return nil, toConnectError(h.mapWalletError(ctx, "withdraw failed", err))
	}
	return connectrpc.NewResponse(&walletv1.WithdrawResponse{Wallet: toProtoWallet(wallet)}), nil
}

func (h *Handler) Transfer(ctx context.Context, req *connectrpc.Request[walletv1.TransferRequest]) (*connectrpc.Response[walletv1.TransferResponse], error) {
	msg := req.Msg
	if msg.IdempotencyKey == "" {
		return nil, toConnectError(apierrors.Validation("MISSING_IDEMPOTENCY_KEY", "idempotency_key is required"))
	}
	fromID, err := uuid.Parse(msg.FromWalletId)
	if err != nil {
		return nil, toConnectError(apierrors.Validation("INVALID_FROM_WALLET_ID", "from_wallet_id is not a valid UUID"))
	}
	toID, err := uuid.Parse(msg.ToWalletId)
	if err != nil {
		return nil, toConnectError(apierrors.Validation("INVALID_TO_WALLET_ID", "to_wallet_id is not a valid UUID"))
	}

	amount := money.FromCents(msg.AmountCents, money.Currency(msg.Currency))
	if err := h.transfer.Execute(ctx, msg.IdempotencyKey, fromID, toID, amount); err != nil {
		return nil, toConnectError(h.mapWalletError(ctx, "transfer failed", err))
	}
	return connectrpc.NewResponse(&walletv1.TransferResponse{}), nil
}

func (h *Handler) GetStatement(ctx context.Context, req *connectrpc.Request[walletv1.GetStatementRequest]) (*connectrpc.Response[walletv1.GetStatementResponse], error) {
	walletID, err := uuid.Parse(req.Msg.WalletId)
	if err != nil {
		return nil, toConnectError(apierrors.Validation("INVALID_WALLET_ID", "wallet id is not a valid UUID"))
	}

	entries, err := h.getStatement.Execute(ctx, walletID)
	if err != nil {
		h.logger.ErrorContext(ctx, "get statement failed", "error", err)
		return nil, toConnectError(apierrors.Internal(err))
	}

	out := make([]*walletv1.LedgerEntry, 0, len(entries))
	for _, e := range entries {
		out = append(out, &walletv1.LedgerEntry{
			Id:          e.ID.String(),
			Direction:   string(e.Direction),
			AmountCents: e.Amount.Cents(),
			Currency:    string(e.Amount.Currency()),
			ReferenceId: e.ReferenceID,
			Description: e.Description,
		})
	}
	return connectrpc.NewResponse(&walletv1.GetStatementResponse{Entries: out}), nil
}

func (h *Handler) SearchTransactions(ctx context.Context, req *connectrpc.Request[walletv1.SearchTransactionsRequest]) (*connectrpc.Response[walletv1.SearchTransactionsResponse], error) {
	msg := req.Msg
	walletID, err := uuid.Parse(msg.WalletId)
	if err != nil {
		return nil, toConnectError(apierrors.Validation("INVALID_WALLET_ID", "wallet id is not a valid UUID"))
	}

	filter := ports.TransactionSearchFilter{
		WalletID:    walletID,
		Direction:   msg.Direction,
		ReferenceID: msg.ReferenceId,
	}

	views, err := h.searchTransactions.Execute(ctx, filter)
	if err != nil {
		h.logger.ErrorContext(ctx, "search transactions failed", "error", err)
		return nil, toConnectError(apierrors.Internal(err))
	}

	out := make([]*walletv1.Transaction, 0, len(views))
	for _, v := range views {
		out = append(out, &walletv1.Transaction{
			EntryId:     v.EntryID.String(),
			WalletId:    v.WalletID.String(),
			OwnerId:     v.OwnerID,
			Direction:   v.Direction,
			AmountCents: v.AmountCents,
			Currency:    v.Currency,
			ReferenceId: v.ReferenceID,
			Description: v.Description,
		})
	}
	return connectrpc.NewResponse(&walletv1.SearchTransactionsResponse{Transactions: out}), nil
}

// mapWalletError mirrors internal/adapters/inbound/http.Handler's own
// method of the same name — see its comment on why the two catalogs
// are kept as separate, small switches rather than shared.
func (h *Handler) mapWalletError(ctx context.Context, logMsg string, err error) *apierrors.Error {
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

	h.logger.ErrorContext(ctx, logMsg, "error", err)
	return apierrors.Internal(err)
}

func toProtoWallet(w *domain.Wallet) *walletv1.Wallet {
	return &walletv1.Wallet{
		Id:           w.ID.String(),
		OwnerId:      w.OwnerID,
		BalanceCents: w.Balance.Cents(),
		Currency:     string(w.Balance.Currency()),
		Version:      w.Version,
	}
}
