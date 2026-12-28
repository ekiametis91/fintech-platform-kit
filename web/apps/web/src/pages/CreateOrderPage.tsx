import { useState } from "react";
import { useCreateOrderMutation } from "../generated/graphql.js";
import { formatMoney } from "../money.js";

export function CreateOrderPage() {
  const [customerId, setCustomerId] = useState("customer-1");
  const [walletId, setWalletId] = useState("");
  const [sku, setSku] = useState("sku-widget");
  const [quantity, setQuantity] = useState(1);
  const [unitPriceCents, setUnitPriceCents] = useState(1999);
  const [currency, setCurrency] = useState("BRL");

  const [createOrder, { data, loading, error }] = useCreateOrderMutation();

  function handleSubmit(event: React.FormEvent) {
    event.preventDefault();
    createOrder({
      variables: {
        input: {
          idempotencyKey: crypto.randomUUID(),
          customerId,
          walletId: walletId || null,
          items: [{ sku, quantity, unitPriceCents, currency }],
        },
      },
    }).catch(() => {
      /* surfaced through the `error` state below, not here */
    });
  }

  return (
    <section>
      <h1>Create order</h1>
      <p>
        Calls <code>Mutation.createOrder</code>, which the BFF turns into one
        example-orders.CreateOrder ConnectRPC call. Leave "wallet id" empty for the
        original card-charge path, or set it to pay from a wallet-ledger balance
        (ADR 0011).
      </p>
      <form onSubmit={handleSubmit} style={{ display: "grid", gap: 8, maxWidth: 360 }}>
        <label>
          Customer id
          <input value={customerId} onChange={(e) => setCustomerId(e.target.value)} />
        </label>
        <label>
          Wallet id (optional)
          <input value={walletId} onChange={(e) => setWalletId(e.target.value)} placeholder="leave empty to pay by card" />
        </label>
        <label>
          SKU
          <input value={sku} onChange={(e) => setSku(e.target.value)} />
        </label>
        <label>
          Quantity
          <input type="number" min={1} value={quantity} onChange={(e) => setQuantity(Number(e.target.value))} />
        </label>
        <label>
          Unit price (cents)
          <input type="number" min={0} value={unitPriceCents} onChange={(e) => setUnitPriceCents(Number(e.target.value))} />
        </label>
        <label>
          Currency
          <input value={currency} onChange={(e) => setCurrency(e.target.value)} />
        </label>
        <button type="submit" disabled={loading}>
          {loading ? "Creating…" : "Create order"}
        </button>
      </form>

      {error && <p role="alert">Failed: {error.message}</p>}
      {data?.createOrder && (
        <div>
          <h2>Order created</h2>
          <p>
            <strong>{data.createOrder.id}</strong> — {data.createOrder.status} —{" "}
            {formatMoney(data.createOrder.total)}
          </p>
          <p>Copy this id into "Order status" to look it up.</p>
        </div>
      )}
    </section>
  );
}
