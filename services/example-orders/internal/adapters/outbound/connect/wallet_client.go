// Package connect (outbound) is this service's one piece of client
// code that calls another service directly — wallet-ledger, over
// ConnectRPC (ADR 0010), for internal/reconcile's operational sweep
// (ADR 0011). Nothing else in example-orders imports this package:
// every use case on the hot path only ever reacts to events, never
// calls out.
package connect

import (
	"context"
	"fmt"

	connectrpc "connectrpc.com/connect"
	walletv1 "github.com/ekiametis91/fintech-platform-kit/services/example-orders/internal/adapters/outbound/connect/gen/wallet/v1"
	"github.com/ekiametis91/fintech-platform-kit/services/example-orders/internal/adapters/outbound/connect/gen/wallet/v1/walletv1connect"
	"github.com/ekiametis91/fintech-platform-kit/services/example-orders/internal/application/ports"
)

var _ ports.WalletSettlementClient = (*WalletClient)(nil)

// WalletClient is a real ports.WalletSettlementClient backed by
// wallet-ledger's generated ConnectRPC client. token is minted once,
// at construction — a short-lived access token this service issues
// for itself, with wallet-ledger's own issuer string, the same way
// this codebase's own tests mint cross-service tokens (see e.g.
// services/wallet-ledger/internal/adapters/inbound/connect/handler_test.go) —
// refreshing it is not implemented here on purpose; a real deployment
// would mint a fresh one per sweep, or per call, instead of one that
// outlives the process. See internal/reconcile/README or ADR 0011 for
// why this is the one place in this kit a service holds a credential
// for another.
type WalletClient struct {
	client walletv1connect.WalletServiceClient
	token  string
}

// NewWalletClient builds a WalletClient. baseURL is wallet-ledger's
// own address (e.g. "http://wallet-ledger-api:8081" in Compose).
func NewWalletClient(httpClient connectrpc.HTTPClient, baseURL, token string) *WalletClient {
	return &WalletClient{
		client: walletv1connect.NewWalletServiceClient(httpClient, baseURL),
		token:  token,
	}
}

func (c *WalletClient) Withdraw(ctx context.Context, idempotencyKey, walletID string, totalCents int64, currency string) (bool, error) {
	req := connectrpc.NewRequest(&walletv1.WithdrawRequest{
		IdempotencyKey: idempotencyKey,
		WalletId:       walletID,
		AmountCents:    totalCents,
		Currency:       currency,
	})
	req.Header().Set("Authorization", "Bearer "+c.token)

	_, err := c.client.Withdraw(ctx, req)
	if err == nil {
		return true, nil
	}

	// A business-level rejection is this call succeeding at answering
	// "can this order be paid for" — never an error to the reconciler.
	// Anything else (unreachable, internal, unauthenticated because
	// this service's own token expired) is: the reconciler retries it
	// on the next sweep instead of settling the order on a guess.
	switch connectrpc.CodeOf(err) {
	case connectrpc.CodeFailedPrecondition, connectrpc.CodeNotFound, connectrpc.CodeInvalidArgument, connectrpc.CodePermissionDenied:
		return false, nil
	default:
		return false, fmt.Errorf("connect: withdraw: %w", err)
	}
}
