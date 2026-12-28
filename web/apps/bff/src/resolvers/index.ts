import { orderMutations, orderQueries } from "./orders.js";
import { walletMutations, walletQueries } from "./wallet.js";

export const resolvers = {
  Query: {
    ...orderQueries,
    ...walletQueries,
  },
  Mutation: {
    ...orderMutations,
    ...walletMutations,
  },
};
