import type { BffContext } from "../context.js";
import { toGraphQLOrder } from "./mappers.js";

interface OrderItemInput {
  sku: string;
  quantity: number;
  unitPriceCents: number;
  currency: string;
}

interface CreateOrderInput {
  idempotencyKey: string;
  customerId: string;
  walletId?: string | null;
  items: OrderItemInput[];
}

export const orderQueries = {
  order: async (_parent: unknown, args: { id: string }, ctx: BffContext) => {
    const order = await ctx.orderLoader.load(args.id);
    return order ? toGraphQLOrder(order) : null;
  },

  // Batched through ctx.orderLoader — see ADR 0012 and
  // loaders/order-loader.ts for why this is N parallel GetOrder calls,
  // not one bulk call.
  orders: async (_parent: unknown, args: { ids: string[] }, ctx: BffContext) => {
    const orders = await ctx.orderLoader.loadMany(args.ids);
    return orders.map((order) => {
      if (order instanceof Error) throw order;
      return order ? toGraphQLOrder(order) : null;
    });
  },
};

export const orderMutations = {
  createOrder: async (_parent: unknown, args: { input: CreateOrderInput }, ctx: BffContext) => {
    const { input } = args;
    const response = await ctx.ordersClient.createOrder({
      idempotencyKey: input.idempotencyKey,
      customerId: input.customerId,
      walletId: input.walletId ?? "",
      items: input.items.map((item) => ({
        sku: item.sku,
        quantity: item.quantity,
        unitPriceCents: BigInt(item.unitPriceCents),
        currency: item.currency,
      })),
    });
    if (!response.order) {
      throw new Error("example-orders returned no order on CreateOrder");
    }
    return toGraphQLOrder(response.order);
  },
};
