import { createClient, type Client } from "@connectrpc/connect";
import { createConnectTransport } from "@connectrpc/connect-node";
import { WalletService } from "../gen/wallet/v1/wallet_pb.js";

/**
 * wallet-ledger's ConnectRPC base URL — see orders-client.ts's own
 * comment on why this defaults to a host-exposed compose port.
 */
const WALLET_SERVICE_URL = process.env.WALLET_SERVICE_URL ?? "http://localhost:28381";

export function newWalletClient(): Client<typeof WalletService> {
  // wallet-ledger's cmd/api/main.go serves plain HTTP/1.1 too — see
  // orders-client.ts's own comment.
  const transport = createConnectTransport({ baseUrl: WALLET_SERVICE_URL, httpVersion: "1.1" });
  return createClient(WalletService, transport);
}

export type WalletClient = Client<typeof WalletService>;
