"use client";

import { useState } from "react";
import { Stack } from "@mantine/core";
import { UI_SPACE } from "../../../shared/theme/theme";
import { DeploymentOrchestratorHttpAdapter, decodeRun } from "../adapter/deployment-orchestrator.adapter";
import { DeploymentOrchestratorController } from "../controller/deployment-orchestrator.controller";
import type { DeploymentRunModel } from "../models/deployment-orchestrator.model";
import { DeploymentOrchestratorState } from "../state/deployment-orchestrator.state";
import { BuildProcessPipeline } from "./build-process-pipeline";
import { RunDetails } from "./run-details";
import { RunRuntime } from "./run-runtime";

/** The existing run detail, opened from a row of the deployments history table. */
function DeploymentRowDetail({ row, token }: Readonly<{ row: Record<string, unknown>; token: string }>) {
  // Same-origin API, as in the app shell.
  const [controller] = useState(() => new DeploymentOrchestratorController(new DeploymentOrchestratorState(), new DeploymentOrchestratorHttpAdapter("")));
  const run = decodeRun(row as unknown as DeploymentRunModel);
  return (
    <Stack gap={UI_SPACE.lg}>
      <BuildProcessPipeline run={run} />
      <RunDetails run={run} />
      <RunRuntime run={run} controller={controller} token={token} />
    </Stack>
  );
}

export const DEPLOYMENT_ROWS = {
  columns: ["id", "service_name", "environment", "status", "failure_reason", "image_repository"],
  RowDetail: DeploymentRowDetail
} as const;
