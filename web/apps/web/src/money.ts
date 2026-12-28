/**
 * Formats the wire's {cents, currency} shape (ADR 0010's money rule,
 * carried all the way to GraphQL's Money type) as a display string —
 * the one place this frontend converts cents to a decimal amount, so
 * it's the one place that can round wrong.
 */
export function formatMoney(money: { cents: number; currency: string }): string {
  return new Intl.NumberFormat(undefined, {
    style: "currency",
    currency: money.currency,
  }).format(money.cents / 100);
}
