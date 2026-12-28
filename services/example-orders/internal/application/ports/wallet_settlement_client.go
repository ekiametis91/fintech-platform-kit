package ports

import "context"

// WalletSettlementClient is internal/reconcile's one synchronous call
// out of this service, to wallet-ledger over ConnectRPC (ADR 0010) —
// used only for the operational sweep ADR 0011's own "Removing this"
// section does not cover: resolving a wallet-paid order whose
// settlement event never arrived at all, not merely late. Every use
// case on this service's hot path still only ever reacts to events;
// only the reconciliation job calls another service directly.
type WalletSettlementClient interface {
	// Withdraw attempts wallet-ledger's debit for the stuck order,
	// keyed by the exact same idempotency key the async settlement
	// consumer would have used — so this call is safe whether
	// wallet-ledger already processed the original OrderCreated event
	// or never received it at all. paid is true on success; paid is
	// false with a nil error for an expected business rejection
	// (insufficient funds, no such wallet, a fraud-check denial) — the
	// order failed either way, just as it would have asynchronously. A
	// non-nil error means try again on the next sweep, not "the order
	// failed."
	Withdraw(ctx context.Context, idempotencyKey, walletID string, totalCents int64, currency string) (paid bool, err error)
}
