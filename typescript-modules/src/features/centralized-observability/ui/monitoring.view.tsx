/**
 * Blueprint: Monitoring workspace covering overview, integrations, alerts (acknowledge/silence), PromQL query, hosts/networks/targets/dashboards, cloud reads, coverage, recommendations, and retention.
 * Invariants: silencing an alert requires confirmation; mutations carry Idempotency-Key via the adapter.
 */
"use client";

import { useCallback, useEffect, useState } from "react";
import { Badge, Card, Code, Group, ScrollArea, SimpleGrid, Stack, Tabs, Text, Title } from "@mantine/core";
import type { ProblemDetails } from "../../../shared/errors/problem";
import { UI_SPACE } from "../../../shared/theme/theme";
import { AppButton } from "../../../shared/ui/action-button";
import { Disclosure } from "../../../shared/ui/disclosure";
import { AppNumberInput, AppSelect, AppTagsInput, AppTextInput } from "../../../shared/ui/inputs";
import { NoticeAlert, ProblemAlert } from "../../../shared/ui/problem-alert";
import { TableSkeleton } from "../../../shared/ui/shimmer";
import { problemOf } from "../adapter/http";
import {
  acknowledgeAlert,
  getAlert,
  getCloudData,
  getDataRetention,
  getHostMetrics,
  getIntegrationHealth,
  getMonitoringCoverage,
  getMonitoringOverview,
  getMonitoringRecommendations,
  getNetworkMetrics,
  getServerCoverage,
  listAlerts,
  listIntegrations,
  listMonitoringDashboards,
  listNetworks,
  listTargets,
  patchDataRetention,
  queryMetric,
  silenceAlert
} from "../adapter/monitoring-ops.adapter";
import {
  CLOUD_KINDS,
  validateRetentionRequest,
  validateSilenceRequest,
  type MonitoringAlert,
  type MonitoringOverview,
  type SourceHealth,
  type SourceStatus
} from "../models/monitoring-ops.model";

type Props = Readonly<{ token: string; baseUrl: string }>;

function JsonBox({ data }: Readonly<{ data: unknown }>) {
  return (
    <ScrollArea.Autosize mah={360}>
      <Code block>{JSON.stringify(data, null, 2)}</Code>
    </ScrollArea.Autosize>
  );
}

function OverviewPanel({ baseUrl, token }: Props) {
  const [overview, setOverview] = useState<MonitoringOverview>();
  const [integrations, setIntegrations] = useState<SourceStatus[]>([]);
  const [healthMap, setHealthMap] = useState<Record<string, SourceHealth>>({});
  const [error, setError] = useState<ProblemDetails>();

  const load = useCallback(async () => {
    try {
      const [ov, list] = await Promise.all([
        getMonitoringOverview(baseUrl, token),
        listIntegrations(baseUrl, token)
      ]);
      setOverview(ov);
      setIntegrations(list);
      setError(undefined);
    } catch (e) {
      setError(problemOf(e));
    }
  }, [baseUrl, token]);

  useEffect(() => { void load(); }, [load]);

  const checkHealth = async (id: string) => {
    try {
      const health = await getIntegrationHealth(baseUrl, token, id);
      setHealthMap((prev) => ({ ...prev, [id]: health }));
    } catch (e) {
      setError(problemOf(e));
    }
  };

  return (
    <Stack gap={UI_SPACE.lg}>
      <Group justify="flex-end">
        <AppButton compact intent="secondary" onClick={() => void load()}>Refresh</AppButton>
      </Group>
      {error && <ProblemAlert problem={error} onRetry={() => void load()} />}
      {overview && (
        <SimpleGrid cols={{ base: 1, sm: 3 }}>
          <Card withBorder><Text size="xs" c="dimmed">Active alerts</Text><Text size="xl" fw={600}>{overview.activeAlerts ?? "—"}</Text></Card>
          <Card withBorder><Text size="xs" c="dimmed">Targets up</Text><Text size="xl" fw={600}>{overview.targetsUp ?? "—"}</Text></Card>
          <Card withBorder><Text size="xs" c="dimmed">Targets down</Text><Text size="xl" fw={600}>{overview.targetsDown ?? "—"}</Text></Card>
        </SimpleGrid>
      )}
      <Card withBorder>
        <Stack gap={UI_SPACE.sm}>
          <Title order={5}>Integrations</Title>
          {integrations.length === 0 && <Text size="sm" c="dimmed">No integrations reported.</Text>}
          {integrations.map((item) => (
            <Group key={item.source} justify="space-between">
              <Group gap={UI_SPACE.sm}>
                <Text fw={500}>{item.source}</Text>
                <Badge variant="dot" color={item.configured ? "green" : "gray"}>{item.configured ? "Configured" : "Not configured"}</Badge>
                {healthMap[item.source] && <Badge variant="light">{healthMap[item.source]!.status}</Badge>}
              </Group>
              <AppButton compact intent="secondary" onClick={() => void checkHealth(item.source)}>Check health</AppButton>
            </Group>
          ))}
        </Stack>
      </Card>
    </Stack>
  );
}

function AlertRow({ alert, baseUrl, token, onChanged }: Props & Readonly<{ alert: MonitoringAlert; onChanged: () => Promise<void> }>) {
  const [comment, setComment] = useState("");
  const [endsAt, setEndsAt] = useState("");
  const [detail, setDetail] = useState<MonitoringAlert>();
  const [notice, setNotice] = useState("");
  const [error, setError] = useState<ProblemDetails>();
  const [busy, setBusy] = useState(false);

  const run = async (fn: () => Promise<unknown>, okText?: string) => {
    setBusy(true);
    setError(undefined);
    setNotice("");
    try {
      await fn();
      if (okText) setNotice(okText);
      await onChanged();
    } catch (e) {
      setError(problemOf(e));
    }
    setBusy(false);
  };

  const silence = () => {
    const req = { endsAt: endsAt.trim(), comment: comment.trim() };
    const invalid = validateSilenceRequest(req);
    if (invalid) {
      setError({ title: "Invalid silence request", detail: invalid });
      return;
    }
    void run(() => silenceAlert(baseUrl, token, alert.id, req), "Alert silenced.");
  };

  return (
    <Card withBorder>
      <Stack gap={UI_SPACE.sm}>
        <Group justify="space-between">
          <Group gap={UI_SPACE.sm}>
            <Text fw={600}>{alert.name}</Text>
            <Badge color={alert.severity === "critical" ? "red" : "yellow"}>{alert.severity}</Badge>
            <Badge variant="light">{alert.state}</Badge>
          </Group>
          <AppButton compact intent="secondary" loading={busy} onClick={() => void run(async () => setDetail(await getAlert(baseUrl, token, alert.id)))}>Details</AppButton>
        </Group>
        <Text size="xs" c="dimmed" ff="monospace">{alert.id} · started {alert.startsAt}</Text>
        <Disclosure label="Acknowledge or silence">
          <Stack gap={UI_SPACE.sm}>
            <AppTextInput label="Comment" value={comment} onChange={(e) => setComment(e.currentTarget.value)} />
            <AppTextInput label="Silence until (RFC3339)" placeholder="2026-12-31T23:59:59Z" value={endsAt} onChange={(e) => setEndsAt(e.currentTarget.value)} />
            <Group gap={UI_SPACE.sm}>
              <AppButton compact loading={busy} onClick={() => void run(() => acknowledgeAlert(baseUrl, token, alert.id, { comment }), "Alert acknowledged.")}>Acknowledge</AppButton>
              <AppButton
                compact
                intent="danger"
                disabled={busy}
                confirmTitle="Silence alert"
                confirmLabel="Silence"
                confirmMessage={`Suppress notifications for "${alert.name}" until ${endsAt || "(enter timestamp)"}?`}
                onClick={silence}
              >
                Silence
              </AppButton>
            </Group>
          </Stack>
        </Disclosure>
        {notice && <NoticeAlert notice={{ ok: true, text: notice }} onClose={() => setNotice("")} />}
        {error && <ProblemAlert problem={error} />}
        {detail && <JsonBox data={detail} />}
      </Stack>
    </Card>
  );
}

function AlertsPanel({ baseUrl, token }: Props) {
  const [alerts, setAlerts] = useState<MonitoringAlert[]>();
  const [error, setError] = useState<ProblemDetails>();

  const load = useCallback(async () => {
    try {
      setAlerts(await listAlerts(baseUrl, token));
      setError(undefined);
    } catch (e) {
      setError(problemOf(e));
    }
  }, [baseUrl, token]);

  useEffect(() => { void load(); }, [load]);

  return (
    <Stack gap={UI_SPACE.sm}>
      <Group justify="flex-end"><AppButton compact intent="secondary" onClick={() => void load()}>Refresh</AppButton></Group>
      {error && <ProblemAlert problem={error} onRetry={() => void load()} />}
      {!alerts && !error && <TableSkeleton rows={3} columns={3} />}
      {alerts?.length === 0 && <Text size="sm" c="dimmed">No active alerts. Alerts appear here when a rule fires.</Text>}
      {alerts?.map((alert) => <AlertRow key={alert.id} alert={alert} baseUrl={baseUrl} token={token} onChanged={load} />)}
    </Stack>
  );
}

function QueryAndInventoryPanel({ baseUrl, token }: Props) {
  const [metric, setMetric] = useState("");
  const [hostId, setHostId] = useState("");
  const [networkId, setNetworkId] = useState("");
  const [from, setFrom] = useState("");
  const [to, setTo] = useState("");
  const [stepSeconds, setStepSeconds] = useState<number | string>("");
  const [result, setResult] = useState<{ label: string; data: unknown }>();
  const [error, setError] = useState<ProblemDetails>();
  const [busy, setBusy] = useState(false);

  const step = typeof stepSeconds === "number" ? stepSeconds : undefined;

  const run = async (label: string, fn: () => Promise<unknown>) => {
    setBusy(true);
    setError(undefined);
    try {
      setResult({ label, data: await fn() });
    } catch (e) {
      setError(problemOf(e));
    }
    setBusy(false);
  };

  return (
    <Stack gap={UI_SPACE.lg}>
      <Card withBorder>
        <Stack gap={UI_SPACE.sm}>
          <Group grow wrap="wrap">
            <AppTextInput label="Metric name" value={metric} onChange={(e) => setMetric(e.currentTarget.value)} />
            <AppTextInput label="From (RFC3339)" value={from} onChange={(e) => setFrom(e.currentTarget.value)} />
            <AppTextInput label="To (RFC3339)" value={to} onChange={(e) => setTo(e.currentTarget.value)} />
            <AppNumberInput label="Step (seconds)" min={1} value={stepSeconds} onChange={setStepSeconds} />
          </Group>
          <Group gap={UI_SPACE.sm} wrap="wrap">
            <AppButton compact loading={busy} disabled={!metric.trim()} onClick={() => void run("Metric query", () => queryMetric(baseUrl, token, { metric, from, to, stepSeconds: step }))}>Query metric</AppButton>
            <AppButton compact intent="secondary" loading={busy} onClick={() => void run("Dashboards", () => listMonitoringDashboards(baseUrl, token))}>Dashboards</AppButton>
            <AppButton compact intent="secondary" loading={busy} onClick={() => void run("Targets", () => listTargets(baseUrl, token))}>Targets</AppButton>
            <AppButton compact intent="secondary" loading={busy} onClick={() => void run("Networks", () => listNetworks(baseUrl, token))}>Networks</AppButton>
          </Group>
          <Group align="flex-end" gap={UI_SPACE.sm} wrap="wrap">
            <AppTextInput label="Host ID" value={hostId} onChange={(e) => setHostId(e.currentTarget.value)} />
            <AppButton compact intent="secondary" loading={busy} disabled={!hostId.trim()} onClick={() => void run(`Host metrics: ${hostId}`, () => getHostMetrics(baseUrl, token, hostId.trim(), { from, to, stepSeconds: step }))}>Host metrics</AppButton>
            <AppTextInput label="Network ID" value={networkId} onChange={(e) => setNetworkId(e.currentTarget.value)} />
            <AppButton compact intent="secondary" loading={busy} disabled={!networkId.trim()} onClick={() => void run(`Network metrics: ${networkId}`, () => getNetworkMetrics(baseUrl, token, networkId.trim(), { from, to, stepSeconds: step }))}>Network metrics</AppButton>
          </Group>
        </Stack>
      </Card>
      {error && <ProblemAlert problem={error} />}
      {result && <Card withBorder><Stack gap={UI_SPACE.sm}><Title order={5}>{result.label}</Title><JsonBox data={result.data} /></Stack></Card>}
    </Stack>
  );
}

function CloudPanel({ baseUrl, token }: Props) {
  const [connectionId, setConnectionId] = useState("");
  const [kind, setKind] = useState<string>("metrics");
  const [region, setRegion] = useState("");
  const [namespace, setNamespace] = useState("");
  const [metric, setMetric] = useState("");
  const [dimensions, setDimensions] = useState<string[]>([]);
  const [filter, setFilter] = useState("");
  const [logGroup, setLogGroup] = useState("");
  const [targetGroupArn, setTargetGroupArn] = useState("");
  const [pageToken, setPageToken] = useState("");
  const [result, setResult] = useState<unknown>();
  const [error, setError] = useState<ProblemDetails>();
  const [busy, setBusy] = useState(false);

  const run = async () => {
    setBusy(true);
    setError(undefined);
    try {
      setResult(await getCloudData(baseUrl, token, connectionId.trim(), kind, { region, namespace, metric, dimensions, filter, logGroup, targetGroupArn, pageToken }));
    } catch (e) {
      setError(problemOf(e));
    }
    setBusy(false);
  };

  return (
    <Stack gap={UI_SPACE.lg}>
      <Card withBorder>
        <form onSubmit={(e) => { e.preventDefault(); void run(); }}>
          <Stack gap={UI_SPACE.sm}>
            <Group grow wrap="wrap">
              <AppTextInput label="Connection ID" required value={connectionId} onChange={(e) => setConnectionId(e.currentTarget.value)} />
              <AppSelect label="Kind" data={[...CLOUD_KINDS]} value={kind} onChange={(v) => v && setKind(v)} />
              <AppTextInput label="Region" value={region} onChange={(e) => setRegion(e.currentTarget.value)} />
            </Group>
            <Group grow wrap="wrap">
              <AppTextInput label="Namespace" value={namespace} onChange={(e) => setNamespace(e.currentTarget.value)} />
              <AppTextInput label="Metric" value={metric} onChange={(e) => setMetric(e.currentTarget.value)} />
              <AppTextInput label="Filter" value={filter} onChange={(e) => setFilter(e.currentTarget.value)} />
            </Group>
            <Group grow wrap="wrap">
              <AppTextInput label="Log group" value={logGroup} onChange={(e) => setLogGroup(e.currentTarget.value)} />
              <AppTextInput label="Target group ARN" value={targetGroupArn} onChange={(e) => setTargetGroupArn(e.currentTarget.value)} />
              <AppTextInput label="Page token" value={pageToken} onChange={(e) => setPageToken(e.currentTarget.value)} />
            </Group>
            <AppTagsInput label="Dimensions (repeatable)" value={dimensions} onChange={setDimensions} />
            <Group><AppButton compact type="submit" loading={busy} disabled={!connectionId.trim()}>Query cloud</AppButton></Group>
          </Stack>
        </form>
      </Card>
      {error && <ProblemAlert problem={error} />}
      {result !== undefined && <Card withBorder><JsonBox data={result} /></Card>}
    </Stack>
  );
}

function CoverageRetentionPanel({ baseUrl, token }: Props) {
  const [serverId, setServerId] = useState("");
  const [store, setStore] = useState("");
  const [componentId, setComponentId] = useState("");
  const [retentionTime, setRetentionTime] = useState("");
  const [result, setResult] = useState<{ label: string; data: unknown }>();
  const [notice, setNotice] = useState("");
  const [error, setError] = useState<ProblemDetails>();
  const [busy, setBusy] = useState(false);

  const run = async (label: string, fn: () => Promise<unknown>, okText?: string) => {
    setBusy(true);
    setError(undefined);
    setNotice("");
    try {
      setResult({ label, data: await fn() });
      if (okText) setNotice(okText);
    } catch (e) {
      setError(problemOf(e));
    }
    setBusy(false);
  };

  const submitRetention = () => {
    const req = { store: store.trim(), componentId: componentId.trim(), retentionTime: retentionTime.trim() };
    const invalid = validateRetentionRequest(req);
    if (invalid) {
      setError({ title: "Invalid retention request", detail: invalid });
      return;
    }
    void run("Retention plan", () => patchDataRetention(baseUrl, token, req), "Retention update accepted.");
  };

  return (
    <Stack gap={UI_SPACE.lg}>
      <Card withBorder>
        <Stack gap={UI_SPACE.sm}>
          <Group gap={UI_SPACE.sm} wrap="wrap">
            <AppButton compact intent="secondary" loading={busy} onClick={() => void run("Coverage", () => getMonitoringCoverage(baseUrl, token))}>Coverage</AppButton>
            <AppButton compact intent="secondary" loading={busy} onClick={() => void run("Recommendations", () => getMonitoringRecommendations(baseUrl, token))}>Recommendations</AppButton>
            <AppButton compact intent="secondary" loading={busy} onClick={() => void run("Data retention", () => getDataRetention(baseUrl, token))}>View retention</AppButton>
          </Group>
          <Group align="flex-end" gap={UI_SPACE.sm} wrap="wrap">
            <AppTextInput label="Server ID" value={serverId} onChange={(e) => setServerId(e.currentTarget.value)} />
            <AppButton compact intent="secondary" loading={busy} disabled={!serverId.trim()} onClick={() => void run(`Coverage: ${serverId}`, () => getServerCoverage(baseUrl, token, serverId.trim()))}>Server coverage</AppButton>
          </Group>
        </Stack>
      </Card>
      <Card withBorder>
        <form onSubmit={(e) => { e.preventDefault(); submitRetention(); }}>
          <Stack gap={UI_SPACE.sm}>
            <Title order={5}>Update data retention</Title>
            <Group grow wrap="wrap">
              <AppTextInput label="Store" required value={store} onChange={(e) => setStore(e.currentTarget.value)} />
              <AppTextInput label="Component ID" required value={componentId} onChange={(e) => setComponentId(e.currentTarget.value)} />
              <AppTextInput label="Retention time" placeholder="30d" required value={retentionTime} onChange={(e) => setRetentionTime(e.currentTarget.value)} />
            </Group>
            <Group><AppButton compact type="submit" loading={busy}>Apply retention</AppButton></Group>
          </Stack>
        </form>
      </Card>
      {notice && <NoticeAlert notice={{ ok: true, text: notice }} onClose={() => setNotice("")} />}
      {error && <ProblemAlert problem={error} />}
      {result && <Card withBorder><Stack gap={UI_SPACE.sm}><Title order={5}>{result.label}</Title><JsonBox data={result.data} /></Stack></Card>}
    </Stack>
  );
}

export function MonitoringView({ token, baseUrl }: Props) {
  return (
    <Stack gap={UI_SPACE.sm}>
      <Stack gap={2}>
        <Title order={4}>Platform monitoring</Title>
        <Text size="sm" c="dimmed">Platform metrics, alerts, coverage, and retention</Text>
      </Stack>
      <Tabs defaultValue="overview" keepMounted={false}>
        <Tabs.List className="portal-tabs-list" mb="md">
          <Tabs.Tab value="overview">Overview</Tabs.Tab>
          <Tabs.Tab value="alerts">Alerts</Tabs.Tab>
          <Tabs.Tab value="query">Metrics &amp; Query</Tabs.Tab>
          <Tabs.Tab value="cloud">Cloud</Tabs.Tab>
          <Tabs.Tab value="coverage">Coverage &amp; Retention</Tabs.Tab>
        </Tabs.List>
        <Tabs.Panel value="overview"><OverviewPanel baseUrl={baseUrl} token={token} /></Tabs.Panel>
        <Tabs.Panel value="alerts"><AlertsPanel baseUrl={baseUrl} token={token} /></Tabs.Panel>
        <Tabs.Panel value="query"><QueryAndInventoryPanel baseUrl={baseUrl} token={token} /></Tabs.Panel>
        <Tabs.Panel value="cloud"><CloudPanel baseUrl={baseUrl} token={token} /></Tabs.Panel>
        <Tabs.Panel value="coverage"><CoverageRetentionPanel baseUrl={baseUrl} token={token} /></Tabs.Panel>
      </Tabs>
    </Stack>
  );
}
