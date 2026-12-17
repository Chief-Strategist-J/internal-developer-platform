import assert from "node:assert/strict";
import test from "node:test";
import React from "react";
import { renderToStaticMarkup } from "react-dom/server";
import { MantineProvider } from "@mantine/core";
import { theme } from "../../../shared/theme/theme";
import { AutomatedRollbackViewComponent } from "../ui/automated-rollback.view";

test("AutomatedRollbackViewComponent renders highlighted SectionCards without duplicate Deployment heading", () => {
  const html = renderToStaticMarkup(
    <MantineProvider theme={theme}>
      <AutomatedRollbackViewComponent
        token=""
        baseUrl=""
        onSignIn={() => undefined}
        deployRuns={[]}
      />
    </MantineProvider>
  );
  assert.ok(html.includes("Select target deployment"));
  assert.ok(html.includes("Why, and when?"));
  assert.ok(html.includes("Rollout phase"));
  assert.ok(html.includes("--bg-surface-elevated"));
  assert.ok(!html.includes(">Deployment</h4>"));
});
