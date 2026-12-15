import "@mantine/core/styles.css";
import "../shared/theme/globals.css";
import type { Metadata } from "next";
import React from "react";
import { ColorSchemeScript, mantineHtmlProps } from "@mantine/core";
import { fontClassNames } from "../shared/theme/fonts";
import { ThemeProvider } from "../shared/theme/provider";

export const metadata: Metadata = {
  title: "Internal Developer Platform | Developer Portal",
  description: "Enterprise self-service engineering portal and service catalog"
};

export default function RootLayout({ children }: { children: React.ReactNode }) {
  return (
    <html lang="en" className={fontClassNames} {...mantineHtmlProps}>
      <head>
        <meta name="viewport" content="width=device-width, initial-scale=1" />
        <ColorSchemeScript defaultColorScheme="light" />
      </head>
      <body>
        <ThemeProvider>{children}</ThemeProvider>
      </body>
    </html>
  );
}
