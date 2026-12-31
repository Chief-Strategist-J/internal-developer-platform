"use client";

import { useState } from "react";
import { Badge, Code, Group, Paper, SimpleGrid, Stack, Text } from "@mantine/core";
import { THEME_STATUS_COLOR, UI_SPACE } from "../../../shared/theme/theme";
import { AppButton } from "../../../shared/ui/action-button";
import { Disclosure } from "../../../shared/ui/disclosure";
import { AppSelect, AppTextInput } from "../../../shared/ui/inputs";
import { NoticeAlert } from "../../../shared/ui/problem-alert";
import { ServerDeploymentOpsAdapter } from "../adapter/server-deployment.ops.adapter";
import {
  EMPTY_HEALTH_CHECK_FORM,
  HEALTH_CHECK_TYPES,
  healthCheckFormErrors,
  toSaveCheckRequest,
  type Application,
  type HealthCheck,
  type HealthCheckForm,
  type HealthCheckType
} from "../models/server-deployment.monitoring.model";
import { statusColor } from "./status";
import { useOpsFeedback } from "./use-ops";

/** Applications discovered on a server with processes, ports, log sources, dependencies, and health checks. */
export function ServerApplicationsPanel({
  ops,
  serverId
}: Readonly<{
  ops: ServerDeploymentOpsAdapter;
  serverId: string;
}>) {
  const fb = useOpsFeedback();
  const [apps, setApps] = useState<readonly Application[]>([]);
  const [selected, setSelected] = useState<Application | null>(null);
  const [processes, setProcesses] = useState<readonly string[] | null>(null);
  const [ports, setPorts] = useState<string | null>(null);
  const [logSources, setLogSources] = useState<readonly string[] | null>(null);
  const [technology, setTechnology] = useState<string | null>(null);
  const [dependencies, setDependencies] = useState<readonly string[] | null>(null);
  const [checks, setChecks] = useState<readonly HealthCheck[]>([]);
  const [form, setForm] = useState<HealthCheckForm>(EMPTY_HEALTH_CHECK_FORM);

  const formErrs = healthCheckFormErrors(form);
  const canSubmit = Boolean(selected) && Object.keys(formErrs).length === 0;

  return (
    <Disclosure label="Server applications & health checks">
      <Paper withBorder p={UI_SPACE.lg}>
        <Stack gap={UI_SPACE.sm}>
          {fb.error && <NoticeAlert notice={{ ok: false, text: fb.error }} onClose={fb.clear} />}
          {fb.notice && <NoticeAlert notice={{ ok: true, text: fb.notice }} onClose={fb.clear} />}
          <Group gap={UI_SPACE.sm}>
            <AppButton compact intent="secondary" loading={fb.busy["apps"]} onClick={() => void fb.run("apps", async () => setApps((await ops.listApplications(serverId)).items))}>Load applications</AppButton>
          </Group>
          {apps.length === 0 && <Text size="sm" c="dimmed">No server applications loaded.</Text>}
          {apps.map((app) => (
            <Group key={app.id} gap={UI_SPACE.sm} wrap="wrap">
              <Badge color={statusColor(app.status)}>{app.status}</Badge>
              <Text size="sm" fw={600}>{app.name}</Text>
              <Text size="xs" c="dimmed">{app.technology || app.source}</Text>
              <AppButton compact intent="subtle" loading={fb.busy[`app:${app.id}`]} onClick={() => void fb.run(`app:${app.id}`, async () => {
                setSelected(await ops.getApplication(serverId, app.id));
                setProcesses(null);
                setPorts(null);
                setLogSources(null);
                setTechnology(null);
                setDependencies(null);
                setChecks([]);
              })}>Inspect</AppButton>
            </Group>
          ))}
          {selected && (
            <Paper withBorder p={UI_SPACE.sm}>
              <Stack gap={UI_SPACE.sm}>
                <Group gap={UI_SPACE.sm} wrap="wrap">
                  <Text size="sm" fw={600}>{selected.name}</Text>
                  <Code>{selected.id}</Code>
                  <Badge color={THEME_STATUS_COLOR.neutral}>{selected.source}</Badge>
                </Group>
                <Group gap={UI_SPACE.sm} wrap="wrap">
                  <AppButton compact intent="secondary" loading={fb.busy["proc"]} onClick={() => void fb.run("proc", async () => setProcesses(await ops.getApplicationProcesses(serverId, selected.id)))}>Processes</AppButton>
                  <AppButton compact intent="secondary" loading={fb.busy["ports"]} onClick={() => void fb.run("ports", async () => setPorts((await ops.getApplicationPorts(serverId, selected.id)).ports))}>Ports</AppButton>
                  <AppButton compact intent="secondary" loading={fb.busy["logs"]} onClick={() => void fb.run("logs", async () => setLogSources(await ops.getApplicationLogSources(serverId, selected.id)))}>Log sources</AppButton>
                  <AppButton compact intent="secondary" loading={fb.busy["tech"]} onClick={() => void fb.run("tech", async () => setTechnology((await ops.getApplicationTechnology(serverId, selected.id)).technology))}>Technology</AppButton>
                  <AppButton compact intent="secondary" loading={fb.busy["deps"]} onClick={() => void fb.run("deps", async () => setDependencies(await ops.getApplicationDependencies(serverId, selected.id)))}>Dependencies</AppButton>
                  <AppButton compact intent="secondary" loading={fb.busy["hc-list"]} onClick={() => void fb.run("hc-list", async () => setChecks((await ops.listHealthChecks(serverId, selected.id)).items))}>Health checks</AppButton>
                </Group>
                {processes !== null && <Text size="sm">Processes: {processes.join(", ") || "none"}</Text>}
                {ports !== null && <Text size="sm">Ports: {ports || "none"}</Text>}
                {logSources !== null && <Text size="sm">Log sources: {logSources.join(", ") || "none"}</Text>}
                {technology !== null && <Text size="sm">Technology: {technology || "unknown"}</Text>}
                {dependencies !== null && <Text size="sm">Dependencies: {dependencies.join(", ") || "none"}</Text>}
                {checks.length > 0 && (
                  <Stack gap={4}>
                    <Text size="sm" fw={600}>Configured health checks</Text>
                    {checks.map((c) => (
                      <Group key={c.id} gap={UI_SPACE.sm} wrap="wrap">
                        <Badge color={THEME_STATUS_COLOR.info}>{c.type}</Badge>
                        <Code>{c.target}</Code>
                        <Text size="xs" c="dimmed">period {c.periodSeconds}s · timeout {c.timeoutSeconds}s · fail {c.failureThreshold} · ok {c.successThreshold}</Text>
                      </Group>
                    ))}
                  </Stack>
                )}
                <SimpleGrid cols={{ base: 1, sm: 3 }}>
                  <AppSelect label="Check type" allowDeselect={false} data={[...HEALTH_CHECK_TYPES]} value={form.type} onChange={(v) => setForm({ ...form, type: (v ?? "http") as HealthCheckType })} />
                  <AppTextInput label="Target" placeholder="http://127.0.0.1:8080/health" value={form.target} error={form.target ? formErrs.target : undefined} onChange={(e) => setForm({ ...form, target: e.currentTarget.value })} />
                  <AppTextInput label="Period (s)" value={form.periodSeconds} error={form.periodSeconds ? formErrs.periodSeconds : undefined} onChange={(e) => setForm({ ...form, periodSeconds: e.currentTarget.value })} />
                  <AppTextInput label="Timeout (s)" value={form.timeoutSeconds} error={form.timeoutSeconds ? formErrs.timeoutSeconds : undefined} onChange={(e) => setForm({ ...form, timeoutSeconds: e.currentTarget.value })} />
                  <AppTextInput label="Failure threshold" value={form.failureThreshold} error={form.failureThreshold ? formErrs.failureThreshold : undefined} onChange={(e) => setForm({ ...form, failureThreshold: e.currentTarget.value })} />
                  <AppTextInput label="Success threshold" value={form.successThreshold} error={form.successThreshold ? formErrs.successThreshold : undefined} onChange={(e) => setForm({ ...form, successThreshold: e.currentTarget.value })} />
                </SimpleGrid>
                <Group gap={UI_SPACE.sm} wrap="wrap">
                  <AppButton compact intent="secondary" disabled={!canSubmit} loading={fb.busy["hc-val"]} onClick={() => void fb.run("hc-val", () => ops.validateHealthCheck(serverId, selected.id, toSaveCheckRequest(form)), "Health check is valid.")}>Validate check</AppButton>
                  <AppButton compact disabled={!canSubmit} loading={fb.busy["hc-save"]} onClick={() => void fb.run("hc-save", async () => {
                    await ops.createHealthCheck(serverId, selected.id, toSaveCheckRequest(form));
                    setForm(EMPTY_HEALTH_CHECK_FORM);
                    setChecks((await ops.listHealthChecks(serverId, selected.id)).items);
                  }, "Health check created.")}>Add health check</AppButton>
                </Group>
              </Stack>
            </Paper>
          )}
        </Stack>
      </Paper>
    </Disclosure>
  );
}
