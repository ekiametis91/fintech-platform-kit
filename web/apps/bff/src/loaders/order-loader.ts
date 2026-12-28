import DataLoader from "dataloader";
import type { OrdersClient } from "../connect/orders-client.js";
import type { Order } from "../gen/orders/v1/orders_pb.js";

/**
 * Batches N example-orders.GetOrder calls into one tick — see ADR
 * 0012. There is no bulk GetOrders RPC, so the batch function is
 * `Promise.all` over N single calls: the value is per-request
 * de-duplication (DataLoader never issues the same id twice in one
 * request) and concurrent dispatch, not a single wire call.
 */
export function newOrderLoader(client: OrdersClient): DataLoader<string, Order | null> {
  return new DataLoader<string, Order | null>(async (ids) => {
    const results = await Promise.allSettled(ids.map((id) => client.getOrder({ id })));
    return results.map((result) => {
      if (result.status === "rejected") {
        return result.reason instanceof Error ? result.reason : new Error(String(result.reason));
      }
      return result.value.order ?? null;
    });
  });
}
