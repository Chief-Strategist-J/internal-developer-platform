/**
 * Blueprint: Health monitoring checks, entity health lookups, diagnostic investigations, and root cause impact views.
 * Invariants: patching checks sends numeric If-Match version; mutations carry Idempotency-Key via the adapter.
 */
"use client";

import { useCallback, useEffect, useState, type ReactNode } from "react";
import { Badge, Card, Code, Group, ScrollArea, Stack, Tabs, Text, Title } from "@mantine/core";
import type { ProblemDetails } from "../../../shared/errors/problem";
import { UI_SPACE } from "../../../shared/theme/theme";
import { AppButton } from "../../../shared/ui/action-button";
import { Disclosure } from "../../../shared/ui/disclosure";
import { AppNumberInput, AppSelect, AppSwitch, AppTextarea, AppTextInput } from "../../../shared/ui/inputs";
import { NoticeAlert, ProblemAlert } from "../../../shared/ui/problem-alert";
import {
  createHealthCheck,
  getDependencyHealth,
  getDependencyImpact,
  getHealthCheck,
  getInvestigation,
  getServerHealth,
  getServiceHealth,
  listHealthCheckResults,
  listHealthChecks,
  listInvestigationEvidence,
  listInvestigationRecommendations,
  listInvestigations,
  listInvestigationTimeline,
  listRootCauses,
  patchHealthCheck,
  recheckInvestigation,
  startInvestigation,
  submitInvestigationFeedback
} from "../adapter/health-diagnostics.adapter";
import { problemOf } from "../adapter/http";
import {
  CHECK_TYPES,
  validateHealthCheckSpec,
  validateInvestigationSpec,
  type HealthCheckResource,
  type HealthCheckSpec,
  type InvestigationResource
} from "../models/health-diagnostics.model";
import { TableSkeleton } from "../../../shared/ui/shimmer";

type Props = Readonly<{ token: string; baseUrl: string }>;
export type HealthDiagnosticsViewProps = Readonly<{ token: string; baseUrl: string; platformHealth?: ReactNode }>;

function JsonBox({ data }: Readonly<{ data: unknown }>) {
  return (
    <ScrollArea.Autosize mah={360}>
      <Code block>{JSON.stringify(data, null, 2)}</Code>
    </ScrollArea.Autosize>
  );
}

function HealthCheckRow({ item, baseUrl, token, onChanged }: Props & Readonly<{ item: HealthCheckResource; onChanged: () => Promise<void> }>) {
  const [name, setName] = useState(item.spec.name);
  const [target, setTarget] = useState(item.spec.target);
  const [periodSeconds, setPeriodSeconds] = useState<number | string>(item.spec.periodSeconds);
  const [timeoutSeconds, setTimeoutSeconds] = useState<number | string>(item.spec.timeoutSeconds);
  const [output, setOutput] = useState<{ label: string; data: unknown }>();
  const [error, setError] = useState<ProblemDetails>();
  const [busy, setBusy] = useState(false);

  const run = async (label: string, fn: () => Promise<unknown>, refresh = false) => {
    setBusy(true);
    setError(undefined);
    try {
      setOutput({ label, data: await fn() });
      if (refresh) await onChanged();
    } catch (e) {
      setError(problemOf(e));
    }
    setBusy(false);
  };

  return (
    <Card withBorder>
      <Stack gap={UI_SPACE.sm}>
        <Group justify="space-between">
          <Group gap={UI_SPACE.sm}>
            <Text fw={600}>{item.spec.name}</Text>
            <Badge variant="light">{item.spec.type}</Badge>
            <Badge variant="dot" color={item.status.state === "healthy" ? "green" : "gray"}>{item.status.state}</Badge>
            <Text size="xs" c="dimmed">v{item.version}</Text>
          </Group>
          <Group gap={UI_SPACE.sm}>
            <AppButton compact intent="secondary" loading={busy} onClick={() => void run("Check detail", () => getHealthCheck(baseUrl, token, item.id))}>Inspect</AppButton>
            <AppButton compact intent="secondary" loading={busy} onClick={() => void run("Check results", () => listHealthCheckResults(baseUrl, token, item.id))}>Results</AppButton>
          </Group>
        </Group>
        <Text size="xs" c="dimmed" ff="monospace">{item.id} · {item.spec.target}</Text>
        <Disclosure label="Edit check">
          <form onSubmit={(e) => {
            e.preventDefault();
            void run("Updated check", () => patchHealthCheck(baseUrl, token, item.id, item.version, {
              name,
              target,
              periodSeconds: typeof periodSeconds === "number" ? periodSeconds : undefined,
              timeoutSeconds: typeof timeoutSeconds === "number" ? timeoutSeconds : undefined
            }), true);
          }}>
            <Stack gap={UI_SPACE.sm}>
              <Group grow wrap="wrap">
                <AppTextInput label="Name" value={name} onChange={(e) => setName(e.currentTarget.value)} />
                <AppTextInput label="Target" value={target} onChange={(e) => setTarget(e.currentTarget.value)} />
                <AppNumberInput label="Period (s)" min={1} value={periodSeconds} onChange={setPeriodSeconds} />
                <AppNumberInput label="Timeout (s)" min={1} value={timeoutSeconds} onChange={setTimeoutSeconds} />
              </Group>
              <Group><AppButton compact type="submit" loading={busy}>Save</AppButton></Group>
            </Stack>
          </form>
        </Disclosure>
        {error && <ProblemAlert problem={error} />}
        {output && <Stack gap={4}><Text size="xs" fw={600}>{output.label}</Text><JsonBox data={output.data} /></Stack>}
      </Stack>
    </Card>
  );
}

function HealthChecksPanel({ baseUrl, token }: Props) {
  const [checks, setChecks] = useState<HealthCheckResource[]>();
  const [spec, setSpec] = useState<HealthCheckSpec>({
    name: "",
    type: "http",
    target: "",
    module: "http_2xx",
    serviceName: "",
    serverId: "",
    periodSeconds: 10,
    timeoutSeconds: 1,
    failureThreshold: 3,
    successThreshold: 1
  });
  const [error, setError] = useState<ProblemDetails>();
  const [notice, setNotice] = useState("");
  const [busy, setBusy] = useState(false);

  const load = useCallback(async () => {
    try {
      setChecks(await listHealthChecks(baseUrl, token));
      setError(undefined);
    } catch (e) {
      setError(problemOf(e));
    }
  }, [baseUrl, token]);

  useEffect(() => { void load(); }, [load]);

  const create = async () => {
    const invalid = validateHealthCheckSpec(spec);
    if (invalid) {
      setError({ title: "Invalid health check", detail: invalid });
      return;
    }
    setBusy(true);
    setError(undefined);
    setNotice("");
    try {
      await createHealthCheck(baseUrl, token, spec);
      setNotice("Health check created.");
      await load();
    } catch (e) {
      setError(problemOf(e));
    }
    setBusy(false);
  };

  return (
    <Stack gap={UI_SPACE.lg}>
      <Card withBorder>
        <form onSubmit={(e) => { e.preventDefault(); void create(); }}>
          <Stack gap={UI_SPACE.sm}>
            <Title order={5}>Create health check</Title>
            <Group grow wrap="wrap">
              <AppTextInput label="Name" required value={spec.name} onChange={(e) => { const v = e.currentTarget.value; setSpec((s) => ({ ...s, name: v })); }} />
              <AppSelect label="Type" data={[...CHECK_TYPES]} value={spec.type} onChange={(v) => v && setSpec((s) => ({ ...s, type: v }))} />
              <AppTextInput label="Target" required value={spec.target} onChange={(e) => { const v = e.currentTarget.value; setSpec((s) => ({ ...s, target: v })); }} />
              <AppTextInput label="Module" value={spec.module} onChange={(e) => { const v = e.currentTarget.value; setSpec((s) => ({ ...s, module: v })); }} />
            </Group>
            <Group grow wrap="wrap">
              <AppTextInput label="Service name" value={spec.serviceName} onChange={(e) => { const v = e.currentTarget.value; setSpec((s) => ({ ...s, serviceName: v })); }} />
              <AppTextInput label="Server ID" value={spec.serverId} onChange={(e) => { const v = e.currentTarget.value; setSpec((s) => ({ ...s, serverId: v })); }} />
              <AppNumberInput label="Period (s)" min={1} value={spec.periodSeconds} onChange={(v) => typeof v === "number" && setSpec((s) => ({ ...s, periodSeconds: v }))} />
              <AppNumberInput label="Timeout (s)" min={1} value={spec.timeoutSeconds} onChange={(v) => typeof v === "number" && setSpec((s) => ({ ...s, timeoutSeconds: v }))} />
            </Group>
            <Group grow wrap="wrap">
              <AppNumberInput label="Failure threshold" min={1} value={spec.failureThreshold} onChange={(v) => typeof v === "number" && setSpec((s) => ({ ...s, failureThreshold: v }))} />
              <AppNumberInput label="Success threshold" min={1} value={spec.successThreshold} onChange={(v) => typeof v === "number" && setSpec((s) => ({ ...s, successThreshold: v }))} />
            </Group>
            <Group><AppButton compact type="submit" loading={busy}>Create</AppButton></Group>
          </Stack>
        </form>
      </Card>
      {notice && <NoticeAlert notice={{ ok: true, text: notice }} onClose={() => setNotice("")} />}
      {error && <ProblemAlert problem={error} onRetry={() => void load()} />}
      {!checks && !error && <TableSkeleton rows={3} columns={3} />}
      {checks?.length === 0 && <Text size="sm" c="dimmed">No health checks configured.</Text>}
      {checks?.map((item) => <HealthCheckRow key={item.id} item={item} baseUrl={baseUrl} token={token} onChanged={load} />)}
    </Stack>
  );
}

function EntityHealthPanel({ baseUrl, token }: Props) {
  const [entityId, setEntityId] = useState("");
  const [result, setResult] = useState<{ label: string; data: unknown }>();
  const [error, setError] = useState<ProblemDetails>();
  const [busy, setBusy] = useState(false);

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
          <AppTextInput label="Entity ID" required value={entityId} onChange={(e) => setEntityId(e.currentTarget.value)} />
          <Group gap={UI_SPACE.sm} wrap="wrap">
            <AppButton compact intent="secondary" loading={busy} disabled={!entityId.trim()} onClick={() => void run("Server health", () => getServerHealth(baseUrl, token, entityId.trim()))}>Server health</AppButton>
            <AppButton compact intent="secondary" loading={busy} disabled={!entityId.trim()} onClick={() => void run("Service health", () => getServiceHealth(baseUrl, token, entityId.trim()))}>Service health</AppButton>
            <AppButton compact intent="secondary" loading={busy} disabled={!entityId.trim()} onClick={() => void run("Dependency health", () => getDependencyHealth(baseUrl, token, entityId.trim()))}>Dependency health</AppButton>
            <AppButton compact intent="secondary" loading={busy} disabled={!entityId.trim()} onClick={() => void run("Dependency impact", () => getDependencyImpact(baseUrl, token, entityId.trim()))}>Dependency impact</AppButton>
          </Group>
        </Stack>
      </Card>
      {error && <ProblemAlert problem={error} />}
      {result && <Card withBorder><Stack gap={UI_SPACE.sm}><Title order={5}>{result.label}</Title><JsonBox data={result.data} /></Stack></Card>}
    </Stack>
  );
}

function InvestigationRow({ item, baseUrl, token, onChanged }: Props & Readonly<{ item: InvestigationResource; onChanged: () => Promise<void> }>) {
  const [helpful, setHelpful] = useState(true);
  const [comment, setComment] = useState("");
  const [output, setOutput] = useState<{ label: string; data: unknown }>();
  const [error, setError] = useState<ProblemDetails>();
  const [busy, setBusy] = useState(false);

  const run = async (label: string, fn: () => Promise<unknown>, refresh = false) => {
    setBusy(true);
    setError(undefined);
    try {
      setOutput({ label, data: await fn() });
      if (refresh) await onChanged();
    } catch (e) {
      setError(problemOf(e));
    }
    setBusy(false);
  };

  return (
    <Card withBorder>
      <Stack gap={UI_SPACE.sm}>
        <Group justify="space-between">
          <Group gap={UI_SPACE.sm}>
            <Text fw={600}>{item.spec.serviceName || item.spec.serverId}</Text>
            <Badge variant="light">{item.status.state}</Badge>
            <Text size="xs" c="dimmed">{item.spec.from} → {item.spec.to}</Text>
          </Group>
          <Group gap={UI_SPACE.sm} wrap="wrap">
            <AppButton compact intent="secondary" loading={busy} onClick={() => void run("Detail", () => getInvestigation(baseUrl, token, item.id))}>Detail</AppButton>
            <AppButton compact intent="secondary" loading={busy} onClick={() => void run("Evidence", () => listInvestigationEvidence(baseUrl, token, item.id))}>Evidence</AppButton>
            <AppButton compact intent="secondary" loading={busy} onClick={() => void run("Timeline", () => listInvestigationTimeline(baseUrl, token, item.id))}>Timeline</AppButton>
            <AppButton compact intent="secondary" loading={busy} onClick={() => void run("Recommendations", () => listInvestigationRecommendations(baseUrl, token, item.id))}>Recommendations</AppButton>
            <AppButton compact loading={busy} onClick={() => void run("Recheck", () => recheckInvestigation(baseUrl, token, item.id), true)}>Recheck</AppButton>
          </Group>
        </Group>
        <Disclosure label="Submit feedback">
          <form onSubmit={(e) => { e.preventDefault(); void run("Feedback saved", () => submitInvestigationFeedback(baseUrl, token, item.id, { helpful, comment }), true); }}>
            <Stack gap={UI_SPACE.sm}>
              <AppSwitch label="Helpful" checked={helpful} onChange={(e) => setHelpful(e.currentTarget.checked)} />
              <AppTextarea label="Comment" value={comment} onChange={(e) => setComment(e.currentTarget.value)} />
              <Group><AppButton compact type="submit" loading={busy}>Submit feedback</AppButton></Group>
            </Stack>
          </form>
        </Disclosure>
        {error && <ProblemAlert problem={error} />}
        {output && <Stack gap={4}><Text size="xs" fw={600}>{output.label}</Text><JsonBox data={output.data} /></Stack>}
      </Stack>
    </Card>
  );
}

function InvestigationsPanel({ baseUrl, token }: Props) {
  const [items, setItems] = useState<InvestigationResource[]>();
  const [rootCauses, setRootCauses] = useState<unknown>();
  const [serviceName, setServiceName] = useState("");
  const [serverId, setServerId] = useState("");
  const [from, setFrom] = useState("");
  const [to, setTo] = useState("");
  const [error, setError] = useState<ProblemDetails>();
  const [notice, setNotice] = useState("");
  const [busy, setBusy] = useState(false);

  const load = useCallback(async () => {
    try {
      setItems(await listInvestigations(baseUrl, token));
      setError(undefined);
    } catch (e) {
      setError(problemOf(e));
    }
  }, [baseUrl, token]);

  useEffect(() => { void load(); }, [load]);

  const investigate = async () => {
    const spec = { serviceName: serviceName.trim(), serverId: serverId.trim(), from: from.trim(), to: to.trim() };
    const invalid = validateInvestigationSpec(spec);
    if (invalid) {
      setError({ title: "Invalid investigation", detail: invalid });
      return;
    }
    setBusy(true);
    setError(undefined);
    setNotice("");
    try {
      await startInvestigation(baseUrl, token, spec);
      setNotice("Investigation queued.");
      await load();
    } catch (e) {
      setError(problemOf(e));
    }
    setBusy(false);
  };

  return (
    <Stack gap={UI_SPACE.lg}>
      <Card withBorder>
        <form onSubmit={(e) => { e.preventDefault(); void investigate(); }}>
          <Stack gap={UI_SPACE.sm}>
            <Title order={5}>Start investigation</Title>
            <Group grow wrap="wrap">
              <AppTextInput label="Service name" value={serviceName} onChange={(e) => setServiceName(e.currentTarget.value)} />
              <AppTextInput label="Server ID" value={serverId} onChange={(e) => setServerId(e.currentTarget.value)} />
              <AppTextInput label="From (RFC3339)" required value={from} onChange={(e) => setFrom(e.currentTarget.value)} />
              <AppTextInput label="To (RFC3339)" required value={to} onChange={(e) => setTo(e.currentTarget.value)} />
            </Group>
            <Group gap={UI_SPACE.sm}>
              <AppButton compact type="submit" loading={busy}>Investigate</AppButton>
              <AppButton compact intent="secondary" loading={busy} onClick={() => void listRootCauses(baseUrl, token).then(setRootCauses).catch((e: unknown) => setError(problemOf(e)))}>Load root causes</AppButton>
            </Group>
          </Stack>
        </form>
      </Card>
      {notice && <NoticeAlert notice={{ ok: true, text: notice }} onClose={() => setNotice("")} />}
      {error && <ProblemAlert problem={error} onRetry={() => void load()} />}
      {rootCauses !== undefined && <Card withBorder><Stack gap={UI_SPACE.sm}><Title order={5}>Root causes</Title><JsonBox data={rootCauses} /></Stack></Card>}
      {!items && !error && <TableSkeleton rows={3} columns={3} />}
      {items?.length === 0 && <Text size="sm" c="dimmed">No investigations yet.</Text>}
      {items?.map((item) => <InvestigationRow key={item.id} item={item} baseUrl={baseUrl} token={token} onChanged={load} />)}
    </Stack>
  );
}

export function HealthDiagnosticsView({ token, baseUrl, platformHealth }: HealthDiagnosticsViewProps) {
  const [tab, setTab] = useState("checks");
  const activeTab = tab === "platform-probes" && !platformHealth ? "checks" : tab;
  return (
    <Tabs value={activeTab} onChange={(v) => v && setTab(v)} keepMounted={false}>
      <Tabs.List className="portal-tabs-list" mb="md">
        <Tabs.Tab value="checks">Health checks</Tabs.Tab>
        <Tabs.Tab value="entities">Entity health &amp; impact</Tabs.Tab>
        <Tabs.Tab value="investigations">Investigations &amp; root causes</Tabs.Tab>
        {platformHealth && <Tabs.Tab value="platform-probes">Platform probes</Tabs.Tab>}
      </Tabs.List>
      <Tabs.Panel value="checks"><HealthChecksPanel baseUrl={baseUrl} token={token} /></Tabs.Panel>
      <Tabs.Panel value="entities"><EntityHealthPanel baseUrl={baseUrl} token={token} /></Tabs.Panel>
      <Tabs.Panel value="investigations"><InvestigationsPanel baseUrl={baseUrl} token={token} /></Tabs.Panel>
      {platformHealth && <Tabs.Panel value="platform-probes">{activeTab === "platform-probes" && platformHealth}</Tabs.Panel>}
    </Tabs>
  );
}
