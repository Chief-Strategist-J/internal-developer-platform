"use client";

import { useCallback, useEffect, useState } from "react";
import { Badge, Group, Stack, Text } from "@mantine/core";
import { UI_SPACE } from "../../../shared/theme/theme";
import { AppButton } from "../../../shared/ui/action-button";
import { NoticeAlert } from "../../../shared/ui/problem-alert";
import { ServerDeploymentHttpAdapter } from "../adapter/server-deployment.adapter";
import { PATHS, POLL_MS, type SetupRun } from "../models/server-deployment.model";
import { LogBox, statusColor } from "./status";

/** Setup attempts of one server; the chosen one is polled while it runs, so its log is live. */
export function SetupRuns({ api, serverId, latest, onFinished }: Readonly<{ api: ServerDeploymentHttpAdapter; serverId: string; latest?: string; onFinished: () => void }>) {
  const [runs, setRuns] = useState<SetupRun[]>([]);
  const [run, setRun] = useState<SetupRun | null>(null);
  const [error, setError] = useState("");
  const root = `${PATHS.servers}/${encodeURIComponent(serverId)}/setup-runs`;

  const load = useCallback(async (runId?: string) => {
    setError("");
    const rows = await api.list<SetupRun>(root);
    setRuns(rows);
    const id = runId ?? rows[0]?.id;
    const next = id ? await api.read<SetupRun>(`${root}/${encodeURIComponent(id)}`) : null;
    setRun(next);
    return next;
  }, [api, root]);
  const fail = useCallback((e: Error) => setError(e.message), []);

  useEffect(() => { void load(latest).catch(fail); }, [load, latest, fail]);
  useEffect(() => {
    if (run?.status !== "RUNNING") return;
    const timer = setTimeout(() => void load(run.id).then((next) => { if (next?.status !== "RUNNING") onFinished(); }).catch(fail), POLL_MS);
    return () => clearTimeout(timer);
  }, [run, load, onFinished, fail]);

  return (
    <Stack gap={UI_SPACE.sm}>
      {error && <NoticeAlert notice={{ ok: false, text: error }} />}
      {!error && runs.length === 0 && <Text size="sm" c="dimmed">No setup run yet.</Text>}
      {runs.map((r) => (
        <Group key={r.id} gap={UI_SPACE.sm} wrap="wrap">
          <Badge color={statusColor(r.status)}>{r.status}</Badge>
          <Text size="sm">{r.webServer} {new Date(r.createdAt).toLocaleString()}</Text>
          <AppButton compact intent="subtle" onClick={() => void load(r.id).catch(fail)}>Setup log</AppButton>
        </Group>
      ))}
      {run?.failure && <NoticeAlert notice={{ ok: false, text: run.failure }} />}
      {run && <LogBox text={run.log ?? ""} />}
    </Stack>
  );
}
