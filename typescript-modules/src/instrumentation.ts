/**
 * Role: Next.js server instrumentation entrypoint registering OpenTelemetry and request error handling.
 * Blueprint: IF-02 / OB-03 / OB-60 / OB-110 (delegates all SDK setup to `infra/observability/instrument/server`).
 * Invariants: Zero direct `@opentelemetry/*` or `@vercel/otel` imports; skips Node SDK registration in Edge runtime.
 */

import type { Instrumentation } from "next";

export async function register(): Promise<void> {
  // WHY: `server.ts` needs `node:crypto`; a static import would pull it into the Edge bundle.
  if (process.env["NEXT_RUNTIME"] === "nodejs") {
    const { registerServerTelemetry } = await import("./infra/observability/instrument/server");
    registerServerTelemetry();
  }
}

export const onRequestError: Instrumentation.onRequestError = async (error, request, context): Promise<void> => {
  if (process.env["NEXT_RUNTIME"] === "nodejs") {
    const { handleRequestError } = await import("./infra/observability/instrument/server");
    handleRequestError(error, request, context);
  }
};
