"use client";

import { useCallback, useEffect, useState } from "react";
import { Group, Stack, Text } from "@mantine/core";
import { THEME_STATUS_COLOR, UI_SPACE } from "../../../shared/theme/theme";
import { AppButton } from "../../../shared/ui/action-button";
import { NoticeAlert } from "../../../shared/ui/problem-alert";
import { HourBars, RichTable, StatusPill, TwoLine, type RichColumn } from "../../../shared/ui/rich-table";
import { ServerDeploymentOpsAdapter } from "../adapter/server-deployment.ops.adapter";
import { TRUNCATED } from "../models/server-deployment.model";
import { applicationState, type Application, type LogActivity, type LogSummary } from "../models/server-deployment.monitoring.model";
import { ServerApplicationDetail } from "./server-application-detail";
import { ServerTopErrors } from "./server-top-errors";
import { useOpsFeedback } from "./use-ops";

const TONE = { Running: THEME_STATUS_COLOR.ok, Stopped: THEME_STATUS_COLOR.danger, Other: THEME_STATUS_COLOR.warn };
const stateOf = (app: Application) => {
  const label = applicationState(app.status);
  return { label, color: TONE[label] };
};

function columns(activity: (app: Application) => LogActivity | undefined): RichColumn<Application>[] {
  return [
    { header: "Application", cell: (a) => <TwoLine title={a.name} sub={`${a.source} · ${a.technology || "unknown"}`} />, sort: (a) => a.name },
    { header: "Status", cell: (a) => <Stack gap={4} align="flex-start"><StatusPill {...stateOf(a)} /><Text size="xs" c="dimmed">{a.status}</Text></Stack>, sort: (a) => stateOf(a).label },
    {
      header: "Log lines per hour",
      cell: (a) => {
        const found = activity(a);
        return found ? <HourBars values={found.hourly} label={`${a.name} log lines per hour`} /> : <Text size="xs" c="dimmed">No lines</Text>;
      }
    },
    { header: "Error lines", align: "right", cell: (a) => <Text size="sm" c={activity(a)?.errors ? THEME_STATUS_COLOR.danger : "dimmed"}>{activity(a)?.errors ?? "—"}</Text>, sort: (a) => activity(a)?.errors ?? -1 }
  ];
}

/** Applications discovered on a server; a row opens its runtime details and health checks. */
export function ServerApplicationsPanel({ ops, serverId }: Readonly<{ ops: ServerDeploymentOpsAdapter; serverId: string }>) {
  const fb = useOpsFeedback();
  const logs = useOpsFeedback();
  const [apps, setApps] = useState<readonly Application[]>([]);
  const [more, setMore] = useState(false);
  const [summary, setSummary] = useState<LogSummary | null>(null);
  const [open, setOpen] = useState<string>();
  const { run } = fb;
  const { run: runLogs } = logs;

  const load = useCallback(() => {
    void run("apps", async () => {
      const page = await ops.listApplications(serverId);
      setApps(page.items);
      setMore(Boolean(page.hasMore));
    });
    void runLogs("summary", async () => setSummary(await ops.getLogSummary(serverId)));
  }, [ops, serverId, run, runLogs]);

  useEffect(load, [load]);

  // Only containers have their own log source; services share the system journal.
  const activity = (app: Application) => (app.source === "container" ? summary?.sources.find((s) => s.source === app.name) : undefined);

  return (
    <Stack gap={UI_SPACE.sm}>
      {fb.error && <NoticeAlert notice={{ ok: false, text: fb.error }} onClose={fb.clear} />}
      {logs.error && <NoticeAlert notice={{ ok: false, text: logs.error }} onClose={logs.clear} />}
      <Group justify="flex-end">
        <AppButton compact intent="secondary" loading={fb.busy["apps"]} onClick={load}>Reload applications</AppButton>
      </Group>
      <RichTable
        title="Server applications"
        description={summary ? `Log counts since ${new Date(summary.since).toLocaleString()}. Services share the system journal, so they have none of their own.` : "Applications found by the latest discovery."}
        rows={apps}
        rowKey={(a) => a.id}
        group={stateOf}
        columns={columns(activity)}
        open={open}
        onToggle={(a, next) => setOpen(next ? a.id : undefined)}
        detail={(a) => <ServerApplicationDetail key={a.id} ops={ops} serverId={serverId} app={a} />}
        empty={fb.busy["apps"] ? "Loading applications…" : "No applications in the latest discovery."}
      />
      {more && <Text size="sm" c="dimmed">{TRUNCATED}</Text>}
      {summary && <ServerTopErrors ops={ops} serverId={serverId} summary={summary} />}
    </Stack>
  );
}
