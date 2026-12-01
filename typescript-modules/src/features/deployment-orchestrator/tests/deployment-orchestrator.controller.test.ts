import assert from "node:assert/strict";
import test from "node:test";
import { ok, err } from "../../../shared/client-kernel/index";
import { DeploymentOrchestratorApiPort } from "../adapter/deployment-orchestrator.adapter";
import { DeploymentOrchestratorController } from "../controller/deployment-orchestrator.controller";
import { DeploymentOrchestratorState } from "../state/deployment-orchestrator.state";

test("DeploymentOrchestratorController: stores activeRun on successful trigger", async () => {
  const state = new DeploymentOrchestratorState();
  const fakeApi: DeploymentOrchestratorApiPort = {
    triggerDeployment: async (input) => ok({
      id: "drun_01",
      tenant_id: input.tenant_id,
      service_name: input.service_name,
      namespace: "staging",
      environment: input.environment,
      image_repository: input.image_repository,
      image_digest: input.image_digest,
      port: 8080,
      replicas: 2,
      strategy: "rolling",
      status: "READY",
      endpoint_url: "https://demo-orders-service.staging.idp.internal:8080",
      stages: [{ stage: "image-security", status: "PASSED", duration_ms: 5 }],
      created_at: "2026-12-01T18:00:00Z",
      updated_at: "2026-12-01T18:00:01Z"
    }),
    listDeployments: async () => ok([]),
    getDeploymentById: async () => err(new Error("not found"))
  };

  const controller = new DeploymentOrchestratorController(state, fakeApi);
  const run = await controller.triggerDeployment({
    tenant_id: "default",
    service_name: "demo-orders-service",
    environment: "staging",
    image_repository: "ghcr.io/org/demo-orders-service",
    image_digest: "sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
  }, "tok");

  assert.equal(run?.status, "READY");
  assert.equal(state.activeRun?.id, "drun_01");
  assert.equal(state.runs.length, 1);
});
