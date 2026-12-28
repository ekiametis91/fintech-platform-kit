import { ApolloClient, InMemoryCache, HttpLink } from "@apollo/client";

/**
 * Pinned to Apollo Client v3, not the newer v4: as of this writing
 * @graphql-codegen/typescript-react-apollo (the plugin that generates
 * src/generated/graphql.tsx's hooks) still imports useQuery/useMutation
 * and their option types from the top-level @apollo/client export,
 * which is exactly what v3 provides. v4 moved the React bindings to a
 * separate @apollo/client/react entry point and renamed several option
 * types (MutationHookOptions → gone, etc.); the codegen plugin hasn't
 * followed yet. Re-pin to v4 once it does — v3 is still maintained
 * upstream in the meantime.
 */

/**
 * Defaults to the BFF's own default port (apps/bff/src/server.ts).
 * In dev without a running BFF, src/mocks intercepts this same URL
 * via MSW — see main.tsx — so every screen here is built against
 * the real GraphQL contract either way.
 */
// startStandaloneServer answers every path at its root — no /graphql
// sub-route to match.
const BFF_URL = import.meta.env.VITE_BFF_URL ?? "http://localhost:4000";

export const apolloClient = new ApolloClient({
  link: new HttpLink({ uri: BFF_URL }),
  cache: new InMemoryCache(),
});
