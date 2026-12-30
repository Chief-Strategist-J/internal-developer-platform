"use client";

import { useEffect } from "react";
import { Badge, Group, Stack, Text } from "@mantine/core";
import { UI_SPACE } from "../../../shared/theme/theme";
import { AppButton } from "../../../shared/ui/action-button";
import { NoticeAlert } from "../../../shared/ui/problem-alert";
import type { ServerDeploymentController } from "../controller/server-deployment.controller";
import { POLL_MS, TRUNCATED, setupRuntime } from "../models/server-deployment.model";
import type { ServerDeploymentState } from "../state/server-deployment.state";
import { LogBox, statusColor } from "./status";

/** Setup attempts of one server; the chosen one is polled while it runs, so its log is live. */
export function SetupRuns({ state, controller, serverId }: Readonly<{ state: ServerDeploymentState; controller: ServerDeploymentController; serverId: string }>) {
  const { runs, truncated, run } = state.history(serverId);
  const error = state.errors[`setup:${serverId}`];

  useEffect(() => {
    if (run?.status !== "RUNNING") return;
    const timer = setTimeout(() => void controller.pollSetup(serverId, run.id), POLL_MS);
    return () => clearTimeout(timer);
  }, [run, controller, serverId]);

  return (
    <Stack gap={UI_SPACE.sm}>
      {error && <NoticeAlert notice={{ ok: false, text: error }} />}
      {!error && runs.length === 0 && <Text size="sm" c="dimmed">No setup run yet.</Text>}
      {truncated && <Text size="sm" c="dimmed">{TRUNCATED}</Text>}
      {runs.map((r) => (
        <Group key={r.id} gap={UI_SPACE.sm} wrap="wrap">
          <Badge color={statusColor(r.status)}>{r.status}</Badge>
          <Text size="sm">{r.webServer} {setupRuntime(r)} {new Date(r.createdAt).toLocaleString()}</Text>
          <AppButton compact intent="subtle" onClick={() => void controller.loadHistory(serverId, r.id)}>Setup log</AppButton>
        </Group>
      ))}
      {run?.failure && <NoticeAlert notice={{ ok: false, text: run.failure }} />}
      {run && <LogBox text={run.log ?? ""} />}
    </Stack>
  );
}
