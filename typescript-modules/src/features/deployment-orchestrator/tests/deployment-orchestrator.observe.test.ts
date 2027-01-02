import assert from "node:assert/strict";
import { test } from "node:test";
import { observe } from "../../../app/observe";
import { DeploymentOrchestratorHttpAdapter } from "../adapter/deployment-orchestrator.adapter";
import { DeploymentOrchestratorController } from "../controller/deployment-orchestrator.controller";
import { DeploymentOrchestratorState } from "../state/deployment-orchestrator.state";

test("the portal can observe the deployment controller, getters included", () => {
  const controller = new DeploymentOrchestratorController(new DeploymentOrchestratorState(), new DeploymentOrchestratorHttpAdapter(""));
  assert.doesNotThrow(() => observe(controller, () => {}));
  assert.equal(typeof controller.decisions, "object");
});
