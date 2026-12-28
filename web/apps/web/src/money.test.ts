import { describe, expect, it } from "vitest";
import { formatMoney } from "./money.js";

describe("formatMoney", () => {
  it("converts cents to a decimal amount in the given currency", () => {
    expect(formatMoney({ cents: 150000, currency: "BRL" })).toBe(
      new Intl.NumberFormat(undefined, { style: "currency", currency: "BRL" }).format(1500),
    );
  });

  it("never drops the cents (a common off-by-one-hundred bug)", () => {
    expect(formatMoney({ cents: 1, currency: "USD" })).toBe(
      new Intl.NumberFormat(undefined, { style: "currency", currency: "USD" }).format(0.01),
    );
  });

  it("handles zero", () => {
    expect(formatMoney({ cents: 0, currency: "BRL" })).toBe(
      new Intl.NumberFormat(undefined, { style: "currency", currency: "BRL" }).format(0),
    );
  });
});
