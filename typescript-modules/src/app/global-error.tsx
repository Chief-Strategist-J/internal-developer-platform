"use client";

import "@mantine/core/styles.css";
import "../shared/theme/globals.css";
import React from "react";
import { mantineHtmlProps } from "@mantine/core";
import { fontClassNames } from "../shared/theme/fonts";
import { ThemeProvider } from "../shared/theme/provider";
import { RenderError } from "../shared/ui/render-error";

// Replaces the root layout, so it must bring its own document, styles and theme.
export default function GlobalError({ reset }: Readonly<{ error: Error; reset: () => void }>) {
  return (
    <html lang="en" className={fontClassNames} {...mantineHtmlProps}>
      <body>
        <ThemeProvider>
          <RenderError reset={reset} />
        </ThemeProvider>
      </body>
    </html>
  );
}
