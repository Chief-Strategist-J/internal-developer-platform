import assert from "node:assert/strict";
import test from "node:test";
import React from "react";
import { renderToStaticMarkup } from "react-dom/server";
import { MantineProvider } from "@mantine/core";
import ErrorPage from "../../app/error";

test("the app error boundary shows an alert with a retry control", () => {
  const html = renderToStaticMarkup(
    <MantineProvider>
      <ErrorPage error={new Error("boom")} reset={() => undefined} />
    </MantineProvider>
  );
  assert.ok(html.includes('role="alert"'));
  assert.ok(html.includes("Try again"));
  assert.ok(!html.includes("boom"));
});
