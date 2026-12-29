/**
 * Role: App Router root error boundary reporting uncaught layout/root crashes to telemetry.
 * Blueprint: IF-03 / OB-33 / OB-34 / XIII.2 (records error in `useEffect` and passes active trace reference to `RenderError`).
 * Invariants: Brings its own html/body/theme wrapper since it replaces the root layout; never exposes raw error messages.
 */

"use client";

import "@mantine/core/styles.css";
import "../shared/theme/globals.css";
import { useEffect } from "react";
import { mantineHtmlProps } from "@mantine/core";
import {
  activeTraceId,
  getLastTraceId,
  recordClientError,
} from "../infra/observability/instrument/browser";
import { fontClassNames } from "../shared/theme/fonts";
import { ThemeProvider } from "../shared/theme/provider";
import { RenderError } from "../shared/ui/render-error";

export default function GlobalError({ error, reset }: Readonly<{ error: Error; reset: () => void }>) {
  useEffect(() => {
    recordClientError(error, { boundary: "app.global_error" });
  }, [error]);

  const traceId = getLastTraceId() ?? activeTraceId();
  return (
    <html lang="en" className={fontClassNames} {...mantineHtmlProps}>
      <body>
        <ThemeProvider>
          <RenderError reset={reset} traceId={traceId} />
        </ThemeProvider>
      </body>
    </html>
  );
}
