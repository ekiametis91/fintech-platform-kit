import type { BffContext } from "../context.js";
import { toGraphQLLedgerEntry, toGraphQLTransaction, toGraphQLWallet } from "./mappers.js";

interface OpenWalletInput {
  ownerId: string;
  currency: string;
}

interface DepositInput {
  idempotencyKey: string;
  walletId: string;
  amountCents: number;
  currency: string;
}

interface WithdrawInput {
  idempotencyKey: string;
  walletId: string;
  amountCents: number;
  currency: string;
}

interface TransferInput {
  idempotencyKey: string;
  fromWalletId: string;
  toWalletId: string;
  amountCents: number;
  currency: string;
}

export const walletQueries = {
  walletStatement: async (_parent: unknown, args: { walletId: string }, ctx: BffContext) => {
    const response = await ctx.walletClient.getStatement({ walletId: args.walletId });
    return response.entries.map(toGraphQLLedgerEntry);
  },

  searchTransactions: async (
    _parent: unknown,
    args: { walletId?: string | null; direction?: string | null; referenceId?: string | null },
    ctx: BffContext,
  ) => {
    const response = await ctx.walletClient.searchTransactions({
      walletId: args.walletId ?? "",
      direction: args.direction ? args.direction.toLowerCase() : "",
      referenceId: args.referenceId ?? "",
    });
    return response.transactions.map(toGraphQLTransaction);
  },
};

export const walletMutations = {
  openWallet: async (_parent: unknown, args: { input: OpenWalletInput }, ctx: BffContext) => {
    // OpenWalletRequest carries no idempotency_key on the wire — see
    // wallet.proto; opening a wallet is naturally idempotent on
    // (owner_id, currency) inside the use case itself.
    const response = await ctx.walletClient.openWallet({
      ownerId: args.input.ownerId,
      currency: args.input.currency,
    });
    if (!response.wallet) throw new Error("wallet-ledger returned no wallet on OpenWallet");
    return toGraphQLWallet(response.wallet);
  },

  deposit: async (_parent: unknown, args: { input: DepositInput }, ctx: BffContext) => {
    const response = await ctx.walletClient.deposit({
      idempotencyKey: args.input.idempotencyKey,
      walletId: args.input.walletId,
      amountCents: BigInt(args.input.amountCents),
      currency: args.input.currency,
    });
    if (!response.wallet) throw new Error("wallet-ledger returned no wallet on Deposit");
    return toGraphQLWallet(response.wallet);
  },

  withdraw: async (_parent: unknown, args: { input: WithdrawInput }, ctx: BffContext) => {
    const response = await ctx.walletClient.withdraw({
      idempotencyKey: args.input.idempotencyKey,
      walletId: args.input.walletId,
      amountCents: BigInt(args.input.amountCents),
      currency: args.input.currency,
    });
    if (!response.wallet) throw new Error("wallet-ledger returned no wallet on Withdraw");
    return toGraphQLWallet(response.wallet);
  },

  // wallet.v1.TransferResponse is empty — see schema.graphql's own
  // comment on Mutation.transfer. Reaching here without throwing is
  // the only signal of success this RPC gives.
  transfer: async (_parent: unknown, args: { input: TransferInput }, ctx: BffContext) => {
    await ctx.walletClient.transfer({
      idempotencyKey: args.input.idempotencyKey,
      fromWalletId: args.input.fromWalletId,
      toWalletId: args.input.toWalletId,
      amountCents: BigInt(args.input.amountCents),
      currency: args.input.currency,
    });
    return true;
  },
};
