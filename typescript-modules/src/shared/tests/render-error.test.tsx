/**
 * Role: SSR unit tests for the portal error boundary and `RenderError` alert component.
 * Blueprint: OB-34 (verifies alert role, retry action, suppressed raw error text, and trace ID rendering).
 * Invariants: Uses real React components and MantineProvider with zero mocks, stubs, or fakes.
 */

import assert from "node:assert/strict";
import test from "node:test";
import { renderToStaticMarkup } from "react-dom/server";
import { MantineProvider } from "@mantine/core";
import ErrorPage from "../../app/error";
import { RenderError } from "../ui/render-error";

test("the app error boundary shows an alert with a retry control", () => {
  const html = renderToStaticMarkup(
    <MantineProvider>
      <ErrorPage error={new Error("boom")} reset={() => undefined} />
    </MantineProvider>,
  );
  assert.ok(html.includes('role="alert"'));
  assert.ok(html.includes("Try again"));
  assert.ok(!html.includes("boom"));
});

test("render error displays the provided trace reference", () => {
  const traceId = "4bf92f3577b34da6a3ce929d0e0e4736";
  const html = renderToStaticMarkup(
    <MantineProvider>
      <RenderError reset={() => undefined} traceId={traceId} />
    </MantineProvider>,
  );
  assert.ok(html.includes('role="alert"'));
  assert.ok(html.includes(traceId));
});
