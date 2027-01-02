/**
 * Role: Pure shared UI alert rendered by App Router error boundaries with retry action and optional trace reference.
 * Blueprint: L-01 / G-06 / OB-34 (pure `shared/` component; zero `infra/` imports, zero IO, zero mutable state).
 * Invariants: Never renders raw exception messages; forwards optional `traceId` to `ProblemAlert` when supplied.
 */

"use client";

import React from "react";
import { Box, Center } from "@mantine/core";
import { UI_SPACE } from "../theme/theme";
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
    <Center mih="60vh" p={UI_SPACE.lg}>
      <Box w="100%" maw={640}>
        <ProblemAlert
          problem={{
            title: RENDER_ERROR_COPY.title,
            detail: RENDER_ERROR_COPY.detail,
            ...(traceId ? { traceId } : {}),
          }}
          actions={<AppButton intent="secondary" compact onClick={reset}>{RENDER_ERROR_COPY.retry}</AppButton>}
        />
      </Box>
    </Center>
  );
}

/** Keeps a feature that fails to draw inside its own area: the menu and the other screens stay usable. */
export class FeatureBoundary extends React.Component<Readonly<{ children: React.ReactNode; onError: (error: Error) => void }>, { failed: boolean }> {
  override state = { failed: false };
  static getDerivedStateFromError() {
    return { failed: true };
  }
  override componentDidCatch(error: Error) {
    this.props.onError(error);
  }
  override render() {
    return this.state.failed ? <RenderError reset={() => this.setState({ failed: false })} /> : this.props.children;
  }
}
