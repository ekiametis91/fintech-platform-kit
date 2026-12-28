import { describe, expect, it } from "vitest";
import { toGraphQLLedgerEntry, toGraphQLOrder, toGraphQLTransaction, toGraphQLWallet } from "./mappers.js";

describe("toGraphQLOrder", () => {
  it("maps the wire's lowercase status to the GraphQL enum", () => {
    const order = toGraphQLOrder({
      id: "o1",
      customerId: "c1",
      totalCents: 5000n,
      currency: "BRL",
      status: "confirmed",
      walletId: "",
    } as never);

    expect(order.status).toBe("CONFIRMED");
    expect(order.total).toEqual({ cents: 5000, currency: "BRL" });
  });

  it("treats an empty wallet_id as null, not an empty string", () => {
    const order = toGraphQLOrder({
      id: "o1",
      customerId: "c1",
      totalCents: 5000n,
      currency: "BRL",
      status: "pending",
      walletId: "",
    } as never);

    expect(order.walletId).toBeNull();
  });

  it("passes through a set wallet_id", () => {
    const order = toGraphQLOrder({
      id: "o1",
      customerId: "c1",
      totalCents: 5000n,
      currency: "BRL",
      status: "pending",
      walletId: "wallet-9",
    } as never);

    expect(order.walletId).toBe("wallet-9");
  });
});

describe("toGraphQLWallet", () => {
  it("converts int64 balance/version to GraphQL-safe numbers", () => {
    const wallet = toGraphQLWallet({
      id: "w1",
      ownerId: "owner-1",
      balanceCents: 12345n,
      currency: "BRL",
      version: 3n,
    } as never);

    expect(wallet.balance).toEqual({ cents: 12345, currency: "BRL" });
    expect(wallet.version).toBe(3);
  });
});

describe("toGraphQLLedgerEntry / toGraphQLTransaction", () => {
  it("upper-cases the ledger direction", () => {
    const entry = toGraphQLLedgerEntry({
      id: "e1",
      direction: "debit",
      amountCents: 500n,
      currency: "BRL",
      referenceId: "ref-1",
      description: "withdrawal",
    } as never);

    expect(entry.direction).toBe("DEBIT");
  });

  it("carries an unrecognized direction through unchanged rather than silently dropping it", () => {
    const tx = toGraphQLTransaction({
      entryId: "e1",
      walletId: "w1",
      ownerId: "owner-1",
      direction: "unknown-direction",
      amountCents: 500n,
      currency: "BRL",
      referenceId: "ref-1",
      description: "",
    } as never);

    expect(tx.direction).toBe("unknown-direction");
  });
});
