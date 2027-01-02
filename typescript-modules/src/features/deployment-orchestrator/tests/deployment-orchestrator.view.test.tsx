import assert from "node:assert/strict";
import test from "node:test";
import { renderToStaticMarkup } from "react-dom/server";
import { MantineProvider } from "@mantine/core";
import { theme } from "../../../shared/theme/theme";
import { DeploymentOrchestratorController } from "../controller/deployment-orchestrator.controller";
import type { DeploymentRunModel } from "../models/deployment-orchestrator.model";
import { DeploymentOrchestratorState } from "../state/deployment-orchestrator.state";
import { BuildProcessPipeline } from "../ui/build-process-pipeline";
import { PickList, StepHeader } from "../ui/app-deployment-steps";
import { DeploymentOrchestratorViewComponent } from "../ui/deployment-orchestrator.view";
import { RunDetails } from "../ui/run-details";

const sampleRun = (over: Partial<DeploymentRunModel>): DeploymentRunModel => ({
  id: "run-123",
  tenant_id: "default",
  service_name: "orders-api",
  namespace: "prod",
  environment: "production",
  image_repository: "ghcr.io/acme/orders-api",
  image_digest: "sha256:0123456789abcdef",
  port: 8080,
  replicas: 2,
  strategy: "rolling",
  status: "READY",
  stages: [],
  created_at: "2026-01-01T00:00:00Z",
  updated_at: "2026-01-01T00:01:05Z",
  ...over
});

test("BuildProcessPipeline renders 4 stages and local host CLI build details", () => {
  const html = renderToStaticMarkup(
    <MantineProvider>
      <BuildProcessPipeline
        run={sampleRun({
          build_mode: "local",
          dockerfile_path: "services/orders/Dockerfile",
          build_duration_ms: 12000,
          stages: [
            { stage: "image-security", status: "PASSED", duration_ms: 300 },
            { stage: "provision-and-rollout", status: "PASSED", duration_ms: 1500 }
          ]
        })}
      />
    </MantineProvider>
  );
  assert.ok(html.includes("1. Source &amp; Dockerfile"));
  assert.ok(html.includes("2. Image Build (Local)"));
  assert.ok(html.includes("3. Security &amp; Policy Gates"));
  assert.ok(html.includes("4. Cluster Deploy"));
  assert.ok(html.includes("idp deploy --service orders-api --env production --dockerfile services/orders/Dockerfile"));
  assert.ok(html.includes("12 s"));
});

test("RunDetails surfaces CI workflow dispatch, provider, timestamps and failure reason", () => {
  const html = renderToStaticMarkup(
    <MantineProvider>
      <RunDetails
        run={sampleRun({
          build_mode: "ci",
          build_provider: "github-actions",
          ci_run_id: "445566",
          ci_run_url: "https://github.com/acme/orders-api/actions/runs/445566",
          status: "FAILED",
          failure_reason: "ci workflow run did not succeed",
          stages: [
            { stage: "ci_dispatch", status: "PASSED", message: "workflow dispatched", started_at: "2026-01-01T00:00:01Z", finished_at: "2026-01-01T00:00:02Z", duration_ms: 1000 },
            { stage: "ci_build", status: "FAILED", message: "build step failed", started_at: "2026-01-01T00:00:02Z", finished_at: "2026-01-01T00:00:20Z", duration_ms: 18000 }
          ]
        })}
      />
    </MantineProvider>
  );
  assert.ok(html.includes("CI workflow dispatch"));
  assert.ok(html.includes("Run 445566"));
  assert.ok(html.includes("Github actions"));
  assert.ok(html.includes("19 s"));
  assert.ok(html.includes("build step failed"));
});

test("DeploymentOrchestratorViewComponent renders Deploy, Build & Run Process, and Run History tabs", () => {
  const state = new DeploymentOrchestratorState();
  const active = sampleRun({ id: "run-active", build_mode: "server", status: "PENDING" });
  state.activeRun = active;
  state.runs = [active];
  const controller = new DeploymentOrchestratorController(state, {
    triggerDeployment: async () => ({ success: true, data: active }),
    getDeploymentById: async () => ({ success: true, data: active }),
    rollbackDeployment: async () => ({ success: true, data: active }),
    listDeployments: async () => ({ success: true, data: [active] }),
    getBuildSettings: async () => ({ success: true, data: { version: 0, items: [], guides: [] } }),
    saveBuildSettings: async () => ({ success: true, data: { version: 1, items: [], guides: [] } }),
    getBuildOptions: async () => ({ success: true, data: { defaultMode: "server", options: [{ mode: "server", available: true, target: "local-host" }] } })
  });
  const html = renderToStaticMarkup(
    <MantineProvider>
      <DeploymentOrchestratorViewComponent state={state} controller={controller} token="" />
    </MantineProvider>
  );
  assert.ok(html.includes("Deploy"));
  assert.ok(html.includes("Build &amp; Run Process"));
  assert.ok(html.includes("Run History"));
  assert.ok(html.includes("View process &amp; details"));
  assert.ok(html.includes("run-active"));
  assert.ok(html.includes("Build &amp; Artifact"));
  assert.ok(html.includes("Target &amp; Rollout"));
});

test("BuildProcessPipeline uses theme olive color for RUNNING stage and RunDetails renders terminal log surface", () => {
  const html = renderToStaticMarkup(
    <MantineProvider theme={theme}>
      <BuildProcessPipeline
        run={sampleRun({
          build_mode: "server",
          status: "BUILDING",
          stages: [{ stage: "build", status: "RUNNING", started_at: "2026-01-01T00:00:02Z", duration_ms: 0 }]
        })}
      />
    </MantineProvider>
  );
  assert.ok(html.includes("var(--mantine-color-olive-6)"));
  assert.ok(!html.includes("--badge-color:var(--mantine-color-blue-"));

  const detailsHtml = renderToStaticMarkup(
    <MantineProvider theme={theme}>
      <RunDetails
        run={sampleRun({
          stages: [{ stage: "build", status: "FAILED", message: "step 1: building image", duration_ms: 4200 }]
        })}
      />
    </MantineProvider>
  );
  assert.ok(detailsHtml.includes("--bg-terminal"));
  assert.ok(detailsHtml.includes("step 1: building image"));
  assert.ok(detailsHtml.includes("<table"));
  assert.ok(!detailsHtml.includes('aria-label="Status"'));
});

test("application steps: later steps stay locked and an existing application shows as selected", () => {
  const html = renderToStaticMarkup(
    <MantineProvider>
      <StepHeader labels={["One", "Two", "Three"]} active={0} reached={1} done={[true, false, false]} onSelect={() => undefined} />
      <PickList title="Your applications" empty="None" selected="a" onPick={() => undefined} rows={[{ id: "a", name: "orders-api", detail: "" }]} />
    </MantineProvider>
  );
  assert.equal(html.match(/disabled=""/g)?.length, 1);
  assert.ok(html.includes("Locked"));
  assert.ok(html.includes("orders-api"));
  assert.ok(html.includes("Selected"));
});
