import assert from "node:assert/strict";
import test from "node:test";
import { renderToStaticMarkup } from "react-dom/server";
import { MantineProvider } from "@mantine/core";
import { theme } from "../../../shared/theme/theme";
import { DeploymentStrategiesViewComponent } from "../ui/deployment-strategies.view";

test("DeploymentStrategiesViewComponent renders equal-height SectionCards and highlighted table headings", () => {
  const html = renderToStaticMarkup(
    <MantineProvider theme={theme}>
      <DeploymentStrategiesViewComponent
        token="test-token"
        baseUrl=""
        onSignIn={() => undefined}
        deployRuns={[]}
      />
    </MantineProvider>
  );
  assert.ok(html.includes("Rollout strategies"));
  assert.ok(html.includes("App rollouts"));
  assert.ok(html.includes("Create rollout plan"));
  assert.ok(html.includes("Start progressive rollout"));
  assert.ok(html.includes("Progressive rollouts"));
  assert.ok(html.includes("Enter workload and image manually"));
  assert.ok(html.includes("--bg-surface-elevated"));
  assert.ok(!html.includes("Application rollouts"));
});

test("DeploymentStrategiesViewComponent renders custom rollouts slot on defaultTab rollouts", () => {
  const html = renderToStaticMarkup(
    <MantineProvider theme={theme}>
      <DeploymentStrategiesViewComponent
        token="test-token"
        baseUrl=""
        onSignIn={() => undefined}
        deployRuns={[]}
        defaultTab="rollouts"
        rollouts={<div>Custom rollouts UI</div>}
      />
    </MantineProvider>
  );
  assert.ok(html.includes("Rollout strategies"));
  assert.ok(html.includes("App rollouts"));
  assert.ok(html.includes("Custom rollouts UI"));
  assert.ok(!html.includes("Create rollout plan"));
});

test("DeploymentStrategiesViewComponent falls back to AppRolloutsPanel when rollouts slot is omitted", () => {
  const html = renderToStaticMarkup(
    <MantineProvider theme={theme}>
      <DeploymentStrategiesViewComponent
        token="test-token"
        baseUrl=""
        onSignIn={() => undefined}
        deployRuns={[]}
        defaultTab="rollouts"
      />
    </MantineProvider>
  );
  assert.ok(html.includes("Application rollouts"));
});
