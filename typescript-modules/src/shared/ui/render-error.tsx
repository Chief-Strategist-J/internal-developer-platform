"use client";

import React from "react";
import { AppButton } from "./action-button";
import { ProblemAlert } from "./problem-alert";

const RENDER_ERROR_COPY = {
  title: "This page could not be displayed",
  detail: "Something went wrong while drawing the portal. Try again, or reload the page if it keeps happening.",
  retry: "Try again"
} as const;

export function RenderError({ reset }: Readonly<{ reset: () => void }>) {
  return (
    <ProblemAlert
      problem={{ title: RENDER_ERROR_COPY.title, detail: RENDER_ERROR_COPY.detail }}
      actions={<AppButton intent="secondary" size="xs" onClick={reset}>{RENDER_ERROR_COPY.retry}</AppButton>}
    />
  );
}
