import DataLoader from "dataloader";
import { newOrdersClient, type OrdersClient } from "./connect/orders-client.js";
import { newWalletClient, type WalletClient } from "./connect/wallet-client.js";
import { newOrderLoader } from "./loaders/order-loader.js";
import type { Order } from "./gen/orders/v1/orders_pb.js";

/**
 * Built fresh per GraphQL request (Apollo Server's `context` option
 * runs once per request) — a test swaps in a stub `OrdersClient`/
 * `WalletClient` without touching any module-level state, and a
 * DataLoader's per-request cache never leaks across requests.
 */
export interface BffContext {
  ordersClient: OrdersClient;
  walletClient: WalletClient;
  orderLoader: DataLoader<string, Order | null>;
}

export function createContext(): BffContext {
  const ordersClient = newOrdersClient();
  const walletClient = newWalletClient();
  return {
    ordersClient,
    walletClient,
    orderLoader: newOrderLoader(ordersClient),
  };
}
