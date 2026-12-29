/**
 * Role: App Router segment error boundary reporting uncaught client render crashes to telemetry.
 * Blueprint: IF-03 / OB-33 / OB-34 / XIII.2 (records error in `useEffect` and passes active trace reference to `RenderError`).
 * Invariants: Never exposes raw error messages to the user; `traceId` stays optional before telemetry initializes.
 */

"use client";

import { useEffect } from "react";
import {
  activeTraceId,
  getLastTraceId,
  recordClientError,
} from "../infra/observability/instrument/browser";
import { RenderError } from "../shared/ui/render-error";

export default function ErrorPage({ error, reset }: Readonly<{ error: Error; reset: () => void }>) {
  useEffect(() => {
    recordClientError(error, { boundary: "app.error" });
  }, [error]);

  const traceId = getLastTraceId() ?? activeTraceId();
  return <RenderError reset={reset} traceId={traceId} />;
}
