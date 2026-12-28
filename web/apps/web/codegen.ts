import type { CodegenConfig } from "@graphql-codegen/cli";

/**
 * Reads schema.graphql directly — no running BFF needed (that's the
 * whole point of committing the schema first; see ADR 0012 and
 * web/packages/graphql-schema). Generates one typed React hook per
 * operation in src/graphql/*.graphql.
 */
const config: CodegenConfig = {
  schema: "../../packages/graphql-schema/schema.graphql",
  documents: "src/graphql/**/*.graphql",
  generates: {
    "src/generated/graphql.tsx": {
      plugins: ["typescript-operations", "typescript-react-apollo"],
      config: {
        withHooks: true,
        // Every ID in this schema is a Go string (order/wallet/ledger
        // entry ids) — never a number — so there is no reason to let
        // the generated types carry graphql-js's default `string |
        // number` for the ID scalar.
        scalars: { ID: "string" },
        // Without this, every [Type!]! variable is typed as `Type |
        // Type[]` (GraphQL's single-value-to-list coercion) instead
        // of plain `Type[]`, which this generated code never relies on.
        arrayInputCoercion: false,
      },
    },
  },
};

export default config;
