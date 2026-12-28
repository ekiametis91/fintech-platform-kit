import { HttpResponse } from "msw";
import { graphql } from "msw/graphql";
import {
  CreateOrderDocument,
  OrdersByIdsDocument,
  OpenWalletDocument,
  DepositDocument,
  WithdrawDocument,
  TransferDocument,
  WalletStatementDocument,
  SearchTransactionsDocument,
  type LedgerDirection,
  type OrderStatus,
  type CreateOrderMutation,
  type CreateOrderMutationVariables,
  type OrdersByIdsQuery,
  type OrdersByIdsQueryVariables,
  type OpenWalletMutation,
  type OpenWalletMutationVariables,
  type DepositMutation,
  type DepositMutationVariables,
  type WithdrawMutation,
  type WithdrawMutationVariables,
  type TransferMutation,
  type TransferMutationVariables,
  type WalletStatementQuery,
  type WalletStatementQueryVariables,
  type SearchTransactionsQuery,
  type SearchTransactionsQueryVariables,
} from "../generated/graphql.js";

/**
 * A stand-in BFF for frontend-only development — every screen here
 * is built against these handlers until apps/bff has the matching
 * resolver wired to the real services. Same schema either way (ADR
 * 0012), so swapping this out for the real BFF later is deleting
 * main.tsx's worker.start() call, nothing in a screen's own code.
 */
const BFF_URL = "http://localhost:4000";
const api = graphql.link(BFF_URL);

interface MockOrder {
  id: string;
  customerId: string;
  walletId: string | null;
  status: OrderStatus;
  total: { cents: number; currency: string };
}

interface MockWallet {
  id: string;
  ownerId: string;
  balance: { cents: number; currency: string };
  version: number;
}

interface MockLedgerEntry {
  id: string;
  walletId: string;
  direction: LedgerDirection;
  amount: { cents: number; currency: string };
  referenceId: string;
  description: string;
}

const orders = new Map<string, MockOrder>();
const wallets = new Map<string, MockWallet>();
const ledger = new Map<string, MockLedgerEntry[]>();

let nextId = 1;
function newId(prefix: string): string {
  return `${prefix}-${nextId++}`;
}

export const handlers = [
  api.mutation<CreateOrderMutation, CreateOrderMutationVariables>(CreateOrderDocument, ({ variables }) => {
    const { input } = variables;
    const totalCents = input.items.reduce((sum, item) => sum + item.unitPriceCents * item.quantity, 0);
    const currency = input.items[0]?.currency ?? "BRL";
    const order: MockOrder = {
      id: newId("order"),
      customerId: input.customerId,
      walletId: input.walletId ?? null,
      status: "PENDING" as OrderStatus,
      total: { cents: totalCents, currency },
    };
    orders.set(order.id, order);
    return HttpResponse.json({ data: { createOrder: order } });
  }),

  api.query<OrdersByIdsQuery, OrdersByIdsQueryVariables>(OrdersByIdsDocument, ({ variables }) => {
    const result = variables.ids.map((id) => orders.get(id) ?? null);
    return HttpResponse.json({ data: { orders: result } });
  }),

  api.mutation<OpenWalletMutation, OpenWalletMutationVariables>(OpenWalletDocument, ({ variables }) => {
    const { input } = variables;
    const wallet: MockWallet = {
      id: newId("wallet"),
      ownerId: input.ownerId,
      balance: { cents: 0, currency: input.currency },
      version: 1,
    };
    wallets.set(wallet.id, wallet);
    ledger.set(wallet.id, []);
    return HttpResponse.json({ data: { openWallet: wallet } });
  }),

  api.mutation<DepositMutation, DepositMutationVariables>(DepositDocument, ({ variables }) => {
    const { input } = variables;
    const wallet = wallets.get(input.walletId);
    if (!wallet) {
      return HttpResponse.json({ errors: [{ message: "wallet not found" }] });
    }
    wallet.balance.cents += input.amountCents;
    wallet.version += 1;
    ledger.get(wallet.id)?.push({
      id: newId("entry"),
      walletId: wallet.id,
      direction: "CREDIT" as LedgerDirection,
      amount: { cents: input.amountCents, currency: input.currency },
      referenceId: input.idempotencyKey,
      description: "deposit",
    });
    return HttpResponse.json({ data: { deposit: wallet } });
  }),

  api.mutation<WithdrawMutation, WithdrawMutationVariables>(WithdrawDocument, ({ variables }) => {
    const { input } = variables;
    const wallet = wallets.get(input.walletId);
    if (!wallet) {
      return HttpResponse.json({ errors: [{ message: "wallet not found" }] });
    }
    if (wallet.balance.cents < input.amountCents) {
      return HttpResponse.json({ errors: [{ message: "INSUFFICIENT_FUNDS" }] });
    }
    wallet.balance.cents -= input.amountCents;
    wallet.version += 1;
    ledger.get(wallet.id)?.push({
      id: newId("entry"),
      walletId: wallet.id,
      direction: "DEBIT" as LedgerDirection,
      amount: { cents: input.amountCents, currency: input.currency },
      referenceId: input.idempotencyKey,
      description: "withdrawal",
    });
    return HttpResponse.json({ data: { withdraw: wallet } });
  }),

  api.mutation<TransferMutation, TransferMutationVariables>(TransferDocument, ({ variables }) => {
    const { input } = variables;
    const from = wallets.get(input.fromWalletId);
    const to = wallets.get(input.toWalletId);
    if (!from || !to) {
      return HttpResponse.json({ errors: [{ message: "wallet not found" }] });
    }
    if (from.balance.cents < input.amountCents) {
      return HttpResponse.json({ errors: [{ message: "INSUFFICIENT_FUNDS" }] });
    }
    from.balance.cents -= input.amountCents;
    from.version += 1;
    to.balance.cents += input.amountCents;
    to.version += 1;
    ledger.get(from.id)?.push({
      id: newId("entry"),
      walletId: from.id,
      direction: "DEBIT" as LedgerDirection,
      amount: { cents: input.amountCents, currency: input.currency },
      referenceId: input.idempotencyKey,
      description: `transfer to ${to.id}`,
    });
    ledger.get(to.id)?.push({
      id: newId("entry"),
      walletId: to.id,
      direction: "CREDIT" as LedgerDirection,
      amount: { cents: input.amountCents, currency: input.currency },
      referenceId: input.idempotencyKey,
      description: `transfer from ${from.id}`,
    });
    return HttpResponse.json({ data: { transfer: true } });
  }),

  api.query<WalletStatementQuery, WalletStatementQueryVariables>(WalletStatementDocument, ({ variables }) => {
    const entries = ledger.get(variables.walletId) ?? [];
    return HttpResponse.json({
      data: {
        walletStatement: entries.map(({ id, direction, amount, referenceId, description }) => ({
          id,
          direction,
          amount,
          referenceId,
          description,
        })),
      },
    });
  }),

  api.query<SearchTransactionsQuery, SearchTransactionsQueryVariables>(SearchTransactionsDocument, ({ variables }) => {
    const entries = (variables.walletId ? (ledger.get(variables.walletId) ?? []) : [...ledger.values()].flat()).filter(
      (entry) => !variables.direction || entry.direction === variables.direction,
    );
    return HttpResponse.json({
      data: {
        searchTransactions: entries.map((entry) => ({
          entryId: entry.id,
          walletId: entry.walletId,
          direction: entry.direction,
          amount: entry.amount,
          referenceId: entry.referenceId,
          description: entry.description,
        })),
      },
    });
  }),
];
