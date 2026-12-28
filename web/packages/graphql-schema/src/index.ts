import { readFileSync } from "node:fs";
import { fileURLToPath } from "node:url";
import { dirname, join } from "node:path";

const schemaPath = join(dirname(fileURLToPath(import.meta.url)), "..", "schema.graphql");

/**
 * The raw SDL — the one thing apps/bff and apps/web both read, so
 * there is exactly one copy of the contract, never a schema that
 * drifted between a server's own string literal and whatever codegen
 * last saw.
 */
export const typeDefs = readFileSync(schemaPath, "utf-8");
