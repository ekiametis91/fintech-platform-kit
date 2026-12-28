import { createClient, type Client } from "@connectrpc/connect";
import { createConnectTransport } from "@connectrpc/connect-node";
import { OrdersService } from "../gen/orders/v1/orders_pb.js";

/**
 * example-orders' ConnectRPC base URL. Defaults to the host-exposed
 * port of docker-compose.yml's `example-orders-api` service, since
 * the BFF runs on the host via `pnpm dev`, not inside the compose
 * network, until it gets its own service entry there.
 */
const ORDERS_SERVICE_URL = process.env.ORDERS_SERVICE_URL ?? "http://localhost:28380";

export function newOrdersClient(): Client<typeof OrdersService> {
  // example-orders' cmd/api/main.go serves plain http.ListenAndServe
  // (HTTP/1.1, no h2c) — the Connect protocol works over either, but
  // the transport has to be told which one it's dialing.
  const transport = createConnectTransport({ baseUrl: ORDERS_SERVICE_URL, httpVersion: "1.1" });
  return createClient(OrdersService, transport);
}

export type OrdersClient = Client<typeof OrdersService>;
