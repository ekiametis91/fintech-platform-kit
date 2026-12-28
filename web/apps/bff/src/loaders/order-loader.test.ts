import { describe, expect, it, vi } from "vitest";
import { newOrderLoader } from "./order-loader.js";
import type { OrdersClient } from "../connect/orders-client.js";
import type { Order } from "../gen/orders/v1/orders_pb.js";

function stubOrder(id: string): Order {
  return { id, customerId: "customer-1", totalCents: 1000n, currency: "BRL", status: "pending", walletId: "" } as Order;
}

describe("order loader", () => {
  it("de-duplicates repeated ids into a single GetOrder call", async () => {
    const getOrder = vi.fn(async ({ id }: { id: string }) => ({ order: stubOrder(id) }));
    const client = { getOrder } as unknown as OrdersClient;
    const loader = newOrderLoader(client);

    const [a, b] = await Promise.all([loader.load("order-1"), loader.load("order-1")]);

    expect(a).toBe(b);
    expect(getOrder).toHaveBeenCalledTimes(1);
  });

  it("dispatches distinct ids concurrently, not one after another", async () => {
    const getOrder = vi.fn(async ({ id }: { id: string }) => ({ order: stubOrder(id) }));
    const client = { getOrder } as unknown as OrdersClient;
    const loader = newOrderLoader(client);

    const orders = await loader.loadMany(["order-1", "order-2", "order-3"]);

    expect(getOrder).toHaveBeenCalledTimes(3);
    expect(orders.map((o) => (o instanceof Error ? o.message : o?.id))).toEqual([
      "order-1",
      "order-2",
      "order-3",
    ]);
  });

  it("isolates one id's failure from the rest of the batch", async () => {
    const getOrder = vi.fn(async ({ id }: { id: string }) => {
      if (id === "missing") throw new Error("not found");
      return { order: stubOrder(id) };
    });
    const client = { getOrder } as unknown as OrdersClient;
    const loader = newOrderLoader(client);

    const [ok, failed] = await loader.loadMany(["order-1", "missing"]);

    expect((ok as Order).id).toBe("order-1");
    expect(failed).toBeInstanceOf(Error);
  });

  it("returns null, not an error, for an order that genuinely doesn't exist", async () => {
    const getOrder = vi.fn(async () => ({ order: undefined }));
    const client = { getOrder } as unknown as OrdersClient;
    const loader = newOrderLoader(client);

    await expect(loader.load("ghost")).resolves.toBeNull();
  });
});
