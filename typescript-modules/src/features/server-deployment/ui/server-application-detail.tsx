"use client";

import { useCallback, useEffect, useState } from "react";
import { Code, Group, SimpleGrid, Stack, Text } from "@mantine/core";
import { THEME_STATUS_COLOR, UI_SPACE } from "../../../shared/theme/theme";
import { AppButton } from "../../../shared/ui/action-button";
import { Disclosure } from "../../../shared/ui/disclosure";
import { AppSelect, AppTextInput } from "../../../shared/ui/inputs";
import { NoticeAlert } from "../../../shared/ui/problem-alert";
import { DetailBlockSkeleton } from "../../../shared/ui/shimmer";
import { DetailCard, StatusPill } from "../../../shared/ui/rich-table";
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
import { useOpsFeedback } from "./use-ops";

function Lines({ items }: Readonly<{ items: readonly string[] | null }>) {
  if (items === null) return <DetailBlockSkeleton lines={1} />;
  if (items.length === 0) return <Text size="xs" c="dimmed">None found.</Text>;
  return <Stack gap={4}>{items.map((item) => <Text key={item} size="xs" style={{ overflowWrap: "anywhere" }}>{item}</Text>)}</Stack>;
}

/** One application's processes, ports, log sources, dependencies and health checks. */
export function ServerApplicationDetail({ ops, serverId, app }: Readonly<{ ops: ServerDeploymentOpsAdapter; serverId: string; app: Application }>) {
  const fb = useOpsFeedback();
  const { run } = fb;
  const [dependencies, setDependencies] = useState<readonly string[] | null>(null);
  const [checks, setChecks] = useState<readonly HealthCheck[] | null>(null);
  const [form, setForm] = useState<HealthCheckForm>(EMPTY_HEALTH_CHECK_FORM);
  const formErrs = healthCheckFormErrors(form);
  const canSubmit = Object.keys(formErrs).length === 0;

  const loadChecks = useCallback(async () => setChecks((await ops.listHealthChecks(serverId, app.id)).items), [ops, serverId, app.id]);

  useEffect(() => {
    void run("detail", async () => {
      setDependencies(await ops.getApplicationDependencies(serverId, app.id));
      await loadChecks();
    });
  }, [ops, serverId, app.id, run, loadChecks]);

  return (
    <Stack gap={UI_SPACE.sm}>
      {fb.error && <NoticeAlert notice={{ ok: false, text: fb.error }} onClose={fb.clear} />}
      {fb.notice && <NoticeAlert notice={{ ok: true, text: fb.notice }} onClose={fb.clear} />}
      <SimpleGrid cols={{ base: 1, md: 3 }}>
        <DetailCard title="Runtime" aside={app.source}>
          <Text size="xs">Technology: {app.technology || "unknown"}</Text>
          <Text size="xs" style={{ overflowWrap: "anywhere" }}>Ports: {app.ports || "none"}</Text>
          <Text size="xs" fw={600}>Processes</Text>
          <Lines items={app.processes} />
        </DetailCard>
        <DetailCard title="Log sources and dependencies">
          <Lines items={app.logSources} />
          <Text size="xs" fw={600}>Dependencies</Text>
          <Lines items={dependencies} />
        </DetailCard>
        <DetailCard title="Health checks" aside={checks?.length}>
          {checks === null && <DetailBlockSkeleton lines={1} />}
          {checks?.length === 0 && <Text size="xs" c="dimmed">No health checks configured.</Text>}
          {checks?.map((c) => (
            <Stack key={c.id} gap={4}>
              <Group gap={UI_SPACE.sm} wrap="wrap">
                <StatusPill label={c.type} color={THEME_STATUS_COLOR.info} />
                <Code>{c.target}</Code>
              </Group>
              <Text size="xs" c="dimmed">period {c.periodSeconds}s · timeout {c.timeoutSeconds}s · fail {c.failureThreshold} · ok {c.successThreshold}</Text>
            </Stack>
          ))}
        </DetailCard>
      </SimpleGrid>
      <Disclosure label="Add health check">
        <SimpleGrid cols={{ base: 1, sm: 3 }}>
          <AppSelect label="Check type" allowDeselect={false} data={[...HEALTH_CHECK_TYPES]} value={form.type} onChange={(v) => setForm({ ...form, type: (v ?? "http") as HealthCheckType })} />
          <AppTextInput label="Target" placeholder="http://127.0.0.1:8080/health" value={form.target} error={form.target ? formErrs.target : undefined} onChange={(e) => setForm({ ...form, target: e.currentTarget.value })} />
          <AppTextInput label="Period (s)" value={form.periodSeconds} error={form.periodSeconds ? formErrs.periodSeconds : undefined} onChange={(e) => setForm({ ...form, periodSeconds: e.currentTarget.value })} />
          <AppTextInput label="Timeout (s)" value={form.timeoutSeconds} error={form.timeoutSeconds ? formErrs.timeoutSeconds : undefined} onChange={(e) => setForm({ ...form, timeoutSeconds: e.currentTarget.value })} />
          <AppTextInput label="Failure threshold" value={form.failureThreshold} error={form.failureThreshold ? formErrs.failureThreshold : undefined} onChange={(e) => setForm({ ...form, failureThreshold: e.currentTarget.value })} />
          <AppTextInput label="Success threshold" value={form.successThreshold} error={form.successThreshold ? formErrs.successThreshold : undefined} onChange={(e) => setForm({ ...form, successThreshold: e.currentTarget.value })} />
        </SimpleGrid>
        <Group gap={UI_SPACE.sm} wrap="wrap">
          <AppButton compact intent="secondary" disabled={!canSubmit} loading={fb.busy["hc-val"]} onClick={() => void fb.run("hc-val", () => ops.validateHealthCheck(serverId, app.id, toSaveCheckRequest(form)), "Health check is valid.")}>Validate check</AppButton>
          <AppButton compact disabled={!canSubmit} loading={fb.busy["hc-save"]} onClick={() => void fb.run("hc-save", async () => {
            await ops.createHealthCheck(serverId, app.id, toSaveCheckRequest(form));
            setForm(EMPTY_HEALTH_CHECK_FORM);
            await loadChecks();
          }, "Health check created.")}>Add health check</AppButton>
        </Group>
      </Disclosure>
    </Stack>
  );
}
