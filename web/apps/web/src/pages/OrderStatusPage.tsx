import { useState } from "react";
import { useOrdersByIdsLazyQuery } from "../generated/graphql.js";
import { formatMoney } from "../money.js";

export function OrderStatusPage() {
  const [idsInput, setIdsInput] = useState("");
  const [fetchOrders, { data, loading, error }] = useOrdersByIdsLazyQuery();

  function handleSubmit(event: React.FormEvent) {
    event.preventDefault();
    const ids = idsInput
      .split(",")
      .map((id) => id.trim())
      .filter(Boolean);
    fetchOrders({ variables: { ids } }).catch(() => {
      /* surfaced through the `error` state below, not here */
    });
  }

  return (
    <section>
      <h1>Order status</h1>
      <p>
        One <code>Query.orders(ids: [...])</code> request for every id typed below —
        the BFF's <code>DataLoader</code> turns that into N parallel
        example-orders.GetOrder calls, de-duplicating any id listed twice (ADR
        0012).
      </p>
      <form onSubmit={handleSubmit} style={{ display: "flex", gap: 8 }}>
        <input
          style={{ flex: 1 }}
          placeholder="order-1, order-2, order-1"
          value={idsInput}
          onChange={(e) => setIdsInput(e.target.value)}
        />
        <button type="submit" disabled={loading}>
          {loading ? "Looking up…" : "Look up"}
        </button>
      </form>

      {error && <p role="alert">Failed: {error.message}</p>}
      <ul>
        {data?.orders.map((order, index) =>
          // Keyed by position, not order.id: the same id can be typed
          // twice on purpose (de-duplication happens in the BFF's
          // DataLoader, not in how many rows this list shows), so
          // order.id alone is not a safe React key here.
          order ? (
            <li key={index}>
              <strong>{order.id}</strong> — {order.status} — {formatMoney(order.total)}
              {order.walletId && ` — paid from wallet ${order.walletId}`}
            </li>
          ) : (
            <li key={index} style={{ color: "gray" }}>
              (not found)
            </li>
          ),
        )}
      </ul>
    </section>
  );
}
