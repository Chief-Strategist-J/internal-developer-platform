"use client";

import React from "react";
import { RenderError } from "../shared/ui/render-error";

export default function ErrorPage({ reset }: Readonly<{ error: Error; reset: () => void }>) {
  return <RenderError reset={reset} />;
}
