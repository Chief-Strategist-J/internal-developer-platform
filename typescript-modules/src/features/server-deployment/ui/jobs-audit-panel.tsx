"use client";

import { useState } from "react";
import { Badge, Code, Group, Paper, Stack, Tabs, Text } from "@mantine/core";
import { THEME_STATUS_COLOR, UI_SPACE } from "../../../shared/theme/theme";
import { AppButton } from "../../../shared/ui/action-button";
import { NoticeAlert } from "../../../shared/ui/problem-alert";
import { SectionHeader } from "../../../shared/ui/section-header";
import { RichTable, StatusPill, TwoLine } from "../../../shared/ui/rich-table";
import { ServerDeploymentOpsAdapter } from "../adapter/server-deployment.ops.adapter";
import { jobCanCancel, jobCanRetry, type Activity, type Job, type RemoteCommand } from "../models/server-deployment.discovery.model";
import { LogBox, statusColor } from "./status";
import { useOpsFeedback } from "./use-ops";

/** Operational jobs list/logs/events/cancel/retry and global remote command + monitoring change audit logs. */
export function JobsAuditPanel({ ops }: Readonly<{ ops: ServerDeploymentOpsAdapter }>) {
  const fb = useOpsFeedback();
  const [jobs, setJobs] = useState<readonly Job[]>([]);
  const [selected, setSelected] = useState<Job | null>(null);
  const [logs, setLogs] = useState<string | null>(null);
  const [events, setEvents] = useState<readonly Activity[]>([]);
  const [commands, setCommands] = useState<readonly RemoteCommand[]>([]);
  const [changes, setChanges] = useState<readonly Activity[]>([]);

  const loadJobs = () => fb.run("jobs", async () => setJobs((await ops.listJobs()).items));

  const jobDetail = selected && (
              <Paper withBorder p={UI_SPACE.lg}>
                <Stack gap={UI_SPACE.sm}>
                  <Group gap={UI_SPACE.sm} wrap="wrap">
                    <Text size="sm" fw={600}>Job</Text>
                    <Code>{selected.id}</Code>
                    <Badge color={statusColor(selected.status)}>{selected.status}</Badge>
                    <Badge color={THEME_STATUS_COLOR.neutral}>{selected.kind}</Badge>
                  </Group>
                  {selected.failure && <NoticeAlert notice={{ ok: false, text: selected.failure }} />}
                  <Group gap={UI_SPACE.sm} wrap="wrap">
                    <AppButton compact intent="secondary" loading={fb.busy["job-logs"]} onClick={() => void fb.run("job-logs", async () => setLogs((await ops.getJobLogs(selected.id)).log))}>Logs</AppButton>
                    <AppButton compact intent="secondary" loading={fb.busy["job-events"]} onClick={() => void fb.run("job-events", async () => setEvents((await ops.listJobEvents(selected.id)).items))}>Events</AppButton>
                    <AppButton compact intent="secondary" loading={fb.busy["job-cv"]} onClick={() => void fb.run("job-cv", () => ops.validateCancelJob(selected.id), "Cancel is valid.")}>Validate cancel</AppButton>
                    <AppButton compact intent="danger" disabled={!jobCanCancel(selected.status)} loading={fb.busy["job-c"]} confirmTitle="Cancel job" confirmLabel="Cancel job" confirmMessage={`Cancel running job ${selected.id}?`} onClick={() => void fb.run("job-c", async () => {
                      const next = await ops.cancelJob(selected.id);
                      setSelected(next);
                      setJobs((await ops.listJobs()).items);
                    }, "Job cancelled.")}>Cancel</AppButton>
                    <AppButton compact intent="secondary" loading={fb.busy["job-rv"]} onClick={() => void fb.run("job-rv", () => ops.validateRetryJob(selected.id), "Retry is valid.")}>Validate retry</AppButton>
                    <AppButton compact intent="secondary" disabled={!jobCanRetry(selected.status)} loading={fb.busy["job-r"]} onClick={() => void fb.run("job-r", async () => {
                      const next = await ops.retryJob(selected.id);
                      setSelected(next);
                      setJobs((await ops.listJobs()).items);
                    }, "Job retry queued.")}>Retry</AppButton>
                  </Group>
                  {logs !== null && <LogBox text={logs} />}
                  {events.length > 0 && (
                    <Stack gap={4}>
                      <Text size="sm" fw={600}>Events</Text>
                      {events.map((ev) => (
                        <Group key={ev.id} gap={UI_SPACE.sm} wrap="wrap">
                          <Badge color={THEME_STATUS_COLOR.neutral}>{ev.type}</Badge>
                          <Text size="xs" c="dimmed">{ev.actorId} · {new Date(ev.occurredAt).toLocaleString()}</Text>
                        </Group>
                      ))}
                    </Stack>
                  )}
                </Stack>
              </Paper>
  );

  return (
    <Stack gap={UI_SPACE.lg}>
      <SectionHeader title="Jobs &amp; Audit" subtitle="Track background jobs and review remote SSH commands and monitoring plan changes." />
      {fb.error && <NoticeAlert notice={{ ok: false, text: fb.error }} onClose={fb.clear} />}
      {fb.notice && <NoticeAlert notice={{ ok: true, text: fb.notice }} onClose={fb.clear} />}

      <Tabs defaultValue="jobs">
        <Tabs.List className="portal-tabs-list" mb="md">
          <Tabs.Tab value="jobs">Jobs</Tabs.Tab>
          <Tabs.Tab value="commands">Remote commands</Tabs.Tab>
          <Tabs.Tab value="changes">Monitoring changes</Tabs.Tab>
        </Tabs.List>

        <Tabs.Panel value="jobs" pt={UI_SPACE.sm}>
          <Stack gap={UI_SPACE.sm}>
            <Group gap={UI_SPACE.sm}>
              <AppButton compact intent="secondary" loading={fb.busy["jobs"]} onClick={() => void loadJobs()}>Load jobs</AppButton>
            </Group>
            <RichTable
              title="Jobs"
              rows={jobs}
              rowKey={(j) => j.id}
              group={(j) => ({ label: j.status, color: statusColor(j.status) })}
              empty="No jobs loaded."
              open={selected?.id}
              onToggle={(job, next) => {
                setLogs(null);
                setEvents([]);
                if (!next) setSelected(null);
                else void fb.run(`job:${job.id}`, async () => setSelected(await ops.getJob(job.id)));
              }}
              detail={() => jobDetail}
              columns={[
                { header: "Job", cell: (j) => <TwoLine title={j.kind} sub={j.id} /> },
                { header: "Status", cell: (j) => <StatusPill label={j.status} color={statusColor(j.status)} />, sort: (j) => j.status },
                { header: "Resource", cell: (j) => <Text size="xs">{j.resourceId}</Text> },
                { header: "Created", align: "right", cell: (j) => <Text size="xs">{new Date(j.createdAt).toLocaleString()}</Text>, sort: (j) => Date.parse(j.createdAt) }
              ]}
            />

          </Stack>
        </Tabs.Panel>

        <Tabs.Panel value="commands" pt={UI_SPACE.sm}>
          <Stack gap={UI_SPACE.sm}>
            <Group gap={UI_SPACE.sm}>
              <AppButton compact intent="secondary" loading={fb.busy["cmd"]} onClick={() => void fb.run("cmd", async () => setCommands((await ops.listRemoteCommands()).items))}>Load remote commands</AppButton>
            </Group>
            {commands.length === 0 && <Text size="sm" c="dimmed">No remote commands loaded.</Text>}
            {commands.map((cmd) => (
              <Group key={cmd.id} gap={UI_SPACE.sm} wrap="wrap">
                <Badge color={cmd.succeeded ? THEME_STATUS_COLOR.ok : THEME_STATUS_COLOR.danger}>{cmd.succeeded ? "OK" : "FAILED"}</Badge>
                <Code>{cmd.command}</Code>
                <Text size="xs" c="dimmed">{cmd.target} · {cmd.actorId} · {new Date(cmd.createdAt).toLocaleString()}</Text>
              </Group>
            ))}
          </Stack>
        </Tabs.Panel>

        <Tabs.Panel value="changes" pt={UI_SPACE.sm}>
          <Stack gap={UI_SPACE.sm}>
            <Group gap={UI_SPACE.sm}>
              <AppButton compact intent="secondary" loading={fb.busy["chg"]} onClick={() => void fb.run("chg", async () => setChanges((await ops.listMonitoringChanges()).items))}>Load monitoring changes</AppButton>
            </Group>
            {changes.length === 0 && <Text size="sm" c="dimmed">No monitoring changes loaded.</Text>}
            {changes.map((ev) => (
              <Group key={ev.id} gap={UI_SPACE.sm} wrap="wrap">
                <Badge color={THEME_STATUS_COLOR.neutral}>{ev.type}</Badge>
                <Text size="xs" c="dimmed">{ev.actorId} · {new Date(ev.occurredAt).toLocaleString()}</Text>
              </Group>
            ))}
          </Stack>
        </Tabs.Panel>
      </Tabs>
    </Stack>
  );
}
