/**
 * Role: Next.js server instrumentation entrypoint registering OpenTelemetry and request error handling.
 * Blueprint: IF-02 / OB-03 / OB-60 / OB-110 (delegates all SDK setup to `infra/observability/instrument/server`).
 * Invariants: Zero direct `@opentelemetry/*` or `@vercel/otel` imports; skips Node SDK registration in Edge runtime.
 */

import type { Instrumentation } from "next";
import { handleRequestError, registerServerTelemetry } from "./infra/observability/instrument/server";

export function register(): void {
  // WHY: `server.ts` imports `node:crypto` and `@vercel/otel`, which are unavailable in the Edge runtime.
  if (process.env["NEXT_RUNTIME"] === "edge") {
    return;
  }
  registerServerTelemetry();
}

export const onRequestError: Instrumentation.onRequestError = (error, request, context): void => {
  handleRequestError(error, request, context);
};
