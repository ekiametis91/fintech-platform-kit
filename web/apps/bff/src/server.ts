import { ApolloServer } from "@apollo/server";
import { startStandaloneServer } from "@apollo/server/standalone";
import { typeDefs } from "@fintech-kit/graphql-schema";
import { createContext, type BffContext } from "./context.js";
import { resolvers } from "./resolvers/index.js";

const server = new ApolloServer<BffContext>({ typeDefs, resolvers });

const port = Number(process.env.PORT ?? 4000);
const { url } = await startStandaloneServer(server, {
  listen: { port },
  context: async () => createContext(),
});

// eslint-disable-next-line no-console
console.log(`BFF ready at ${url}`);
