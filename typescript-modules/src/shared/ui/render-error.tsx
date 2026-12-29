/**
 * Role: Pure shared UI alert rendered by App Router error boundaries with retry action and optional trace reference.
 * Blueprint: L-01 / G-06 / OB-34 (pure `shared/` component; zero `infra/` imports, zero IO, zero mutable state).
 * Invariants: Never renders raw exception messages; forwards optional `traceId` to `ProblemAlert` when supplied.
 */

"use client";

import { AppButton } from "./action-button";
import { ProblemAlert } from "./problem-alert";

const RENDER_ERROR_COPY = {
  title: "This page could not be displayed",
  detail: "Something went wrong while drawing the portal. Try again, or reload the page if it keeps happening.",
  retry: "Try again",
} as const;

export function RenderError({
  reset,
  traceId,
}: Readonly<{ reset: () => void; traceId?: string }>) {
  return (
    <ProblemAlert
      problem={{
        title: RENDER_ERROR_COPY.title,
        detail: RENDER_ERROR_COPY.detail,
        ...(traceId ? { traceId } : {}),
      }}
      actions={<AppButton intent="secondary" size="xs" onClick={reset}>{RENDER_ERROR_COPY.retry}</AppButton>}
    />
  );
}
