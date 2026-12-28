import { StrictMode } from "react";
import { createRoot } from "react-dom/client";
import { ApolloProvider } from "@apollo/client";
import { BrowserRouter } from "react-router";
import { apolloClient } from "./apollo-client.js";
import { App } from "./App.js";

/**
 * Mocks on by default in dev — see src/mocks/handlers.ts. Set
 * VITE_USE_MOCKS=false once a real BFF is running (apps/bff) to talk
 * to it instead; no screen's own code changes either way (ADR 0012).
 */
async function enableMocking() {
  if (import.meta.env.VITE_USE_MOCKS === "false") return;
  const { worker } = await import("./mocks/browser.js");
  return worker.start({ onUnhandledFrame: "bypass" });
}

enableMocking().then(() => {
  createRoot(document.getElementById("root")!).render(
    <StrictMode>
      <ApolloProvider client={apolloClient}>
        <BrowserRouter>
          <App />
        </BrowserRouter>
      </ApolloProvider>
    </StrictMode>,
  );
});
