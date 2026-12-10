import "@mantine/core/styles.css";
import "@xyflow/react/dist/style.css";
import "../shared/theme/globals.css";
import type { Metadata } from "next";
import React from "react";
import { ColorSchemeScript, mantineHtmlProps } from "@mantine/core";
import { ThemeProvider } from "../shared/theme/provider";

export const metadata: Metadata = {
  title: "Internal Developer Platform | Developer Portal",
  description: "Enterprise self-service engineering portal and service catalog"
};

export default function RootLayout({ children }: { children: React.ReactNode }) {
  return (
    <html lang="en" {...mantineHtmlProps}>
      <head>
        <meta name="viewport" content="width=device-width, initial-scale=1" />
        <ColorSchemeScript defaultColorScheme="light" />
        <link href="https://fonts.googleapis.com/css2?family=Inter:wght@400;500;600;700&family=JetBrains+Mono:wght@400;500&display=swap" rel="stylesheet" />
      </head>
      <body>
        <ThemeProvider>{children}</ThemeProvider>
      </body>
    </html>
  );
}
