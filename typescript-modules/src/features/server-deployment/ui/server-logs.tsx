"use client";

import { Group, Stack, Text } from "@mantine/core";
import { UI_SPACE } from "../../../shared/theme/theme";
import { AppButton } from "../../../shared/ui/action-button";
import { AppSelect, AppTextInput } from "../../../shared/ui/inputs";
import { NoticeAlert } from "../../../shared/ui/problem-alert";
import type { ServerDeploymentController } from "../controller/server-deployment.controller";
import { EMPTY_LOG_VIEW } from "../models/server-deployment.model";
import type { ServerDeploymentState } from "../state/server-deployment.state";
import { LogBox } from "./status";

/** The temporary copy of one server's logs: pick a container, search, read older lines. */
export function ServerLogs({ state, controller, serverId, collecting }: Readonly<{ state: ServerDeploymentState; controller: ServerDeploymentController; serverId: string; collecting: boolean }>) {
  const view = state.logs[serverId] ?? EMPTY_LOG_VIEW;
  const busy = state.busy[`logs:${serverId}`];
  const error = state.errors[`logs:${serverId}`];
  const lines = view.page?.items ?? [];
  return (
    <Stack gap={UI_SPACE.sm}>
      <Group align="flex-end" wrap="wrap" gap={UI_SPACE.sm}>
        <AppSelect label="From" clearable placeholder="All containers" data={view.page?.sources ?? []} value={view.source || null} onChange={(v) => controller.editLogs(serverId, { source: v ?? "" })} />
        <AppTextInput label="Contains" value={view.text} onChange={(e) => controller.editLogs(serverId, { text: e.currentTarget.value })} />
        <AppButton intent="secondary" loading={busy} onClick={() => void controller.readLogs(serverId)}>Show</AppButton>
      </Group>
      {error && <NoticeAlert notice={{ ok: false, text: error }} />}
      {view.page && lines.length === 0 && <Text size="sm" c="dimmed">{collecting ? "No lines yet. New lines are copied every few seconds." : "Tick Collect logs to start copying."}</Text>}
      {lines.length > 0 && <LogBox text={lines.map((l) => `${new Date(l.at).toLocaleTimeString()}  ${l.source}  ${l.line}`).join("\n")} />}
      {view.page?.nextCursor && <AppButton compact intent="subtle" loading={busy} onClick={() => void controller.readLogs(serverId, view.page?.nextCursor)}>Load older</AppButton>}
    </Stack>
  );
}
