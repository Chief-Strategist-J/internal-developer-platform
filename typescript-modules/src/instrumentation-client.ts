/**
 * Role: Next.js 16.5 pre-hydration client instrumentation entrypoint.
 * Blueprint: IF-03 / OB-33 / OB-73 (delegates browser tracing, global error listeners, and fetch patching to `browser.ts`).
 * Invariants: Runs synchronously before hydration; telemetry failures never block rendering or navigation.
 */

import {
  initBrowserTelemetry,
  log,
  onRouterTransition,
} from "./infra/observability/instrument/browser";

try {
  initBrowserTelemetry();
} catch (err) {
  log("ERROR", "browser_telemetry_init_failed", {
    error_message: err instanceof Error ? err.message : String(err),
  });
}

export function onRouterTransitionStart(
  url: string,
  _navigationType: "push" | "replace" | "traverse",
): void {
  try {
    const fromPath = typeof window !== "undefined" ? window.location.pathname : "";
    onRouterTransition(fromPath, url);
  } catch (err) {
    log("WARN", "router_transition_trace_failed", {
      error_message: err instanceof Error ? err.message : String(err),
    });
  }
}
