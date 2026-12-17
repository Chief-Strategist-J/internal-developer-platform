import assert from "node:assert/strict";
import test from "node:test";
import React from "react";
import { renderToStaticMarkup } from "react-dom/server";
import { MantineProvider } from "@mantine/core";
import { DeploymentOrchestratorController } from "../controller/deployment-orchestrator.controller";
import type { DeploymentRunModel } from "../models/deployment-orchestrator.model";
import { DeploymentOrchestratorState } from "../state/deployment-orchestrator.state";
import { BuildProcessPipeline } from "../ui/build-process-pipeline";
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
    listDeployments: async () => ({ success: true, data: [active] })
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
});
