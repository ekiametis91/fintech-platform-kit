import type { Order as ProtoOrder } from "../gen/orders/v1/orders_pb.js";
import type { Wallet as ProtoWallet, LedgerEntry as ProtoLedgerEntry, Transaction as ProtoTransaction } from "../gen/wallet/v1/wallet_pb.js";

/**
 * Both services send status/direction as lowercase strings on the
 * wire (`domain.Status`/`domain.Direction` in Go) — the GraphQL enums
 * are the upper-cased mirror. Centralized here so a new value is one
 * line, not a hunt through every resolver that touches it.
 */
const ORDER_STATUS: Record<string, string> = {
  pending: "PENDING",
  confirmed: "CONFIRMED",
  failed: "FAILED",
};

const LEDGER_DIRECTION: Record<string, string> = {
  credit: "CREDIT",
  debit: "DEBIT",
};

export function toGraphQLOrder(order: ProtoOrder) {
  return {
    id: order.id,
    customerId: order.customerId,
    walletId: order.walletId === "" ? null : order.walletId,
    total: { cents: Number(order.totalCents), currency: order.currency },
    status: ORDER_STATUS[order.status] ?? order.status,
  };
}

export function toGraphQLWallet(wallet: ProtoWallet) {
  return {
    id: wallet.id,
    ownerId: wallet.ownerId,
    balance: { cents: Number(wallet.balanceCents), currency: wallet.currency },
    version: Number(wallet.version),
  };
}

export function toGraphQLLedgerEntry(entry: ProtoLedgerEntry) {
  return {
    id: entry.id,
    direction: LEDGER_DIRECTION[entry.direction] ?? entry.direction,
    amount: { cents: Number(entry.amountCents), currency: entry.currency },
    referenceId: entry.referenceId,
    description: entry.description,
  };
}

export function toGraphQLTransaction(tx: ProtoTransaction) {
  return {
    entryId: tx.entryId,
    walletId: tx.walletId,
    ownerId: tx.ownerId,
    direction: LEDGER_DIRECTION[tx.direction] ?? tx.direction,
    amount: { cents: Number(tx.amountCents), currency: tx.currency },
    referenceId: tx.referenceId,
    description: tx.description,
  };
}
