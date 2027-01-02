/**
 * Blueprint: Signals workspace covering log tail (SSE), log fields, log source CRUD, metrics discovery/coverage, traces, and network signals.
 * Invariants: deleting a log source requires confirmation and sends numeric If-Match version; SSE tail uses AbortController cleanup.
 */
"use client";

import { useCallback, useEffect, useRef, useState } from "react";
import { Badge, Card, Code, Group, ScrollArea, Stack, Table, Tabs, Text, Title } from "@mantine/core";
import type { ProblemDetails } from "../../../shared/errors/problem";
import { UI_SPACE } from "../../../shared/theme/theme";
import { AppButton } from "../../../shared/ui/action-button";
import { Disclosure } from "../../../shared/ui/disclosure";
import { AppSwitch, AppTextInput } from "../../../shared/ui/inputs";
import { NoticeAlert, ProblemAlert } from "../../../shared/ui/problem-alert";
import { problemOf } from "../adapter/http";
import {
  createLogSource,
  deleteLogSource,
  getLogFields,
  getLogSource,
  getMetricAvailableLabels,
  getMetricCoverage,
  getMetricsCatalog,
  getMetricTarget,
  getNetworkDns,
  getNetworkErrors,
  getNetworkLatency,
  getNetworkProbes,
  getRecordingRules,
  getTraceServices,
  listLogSources,
  patchLogSource,
  searchTraces,
  tailLogs
} from "../adapter/signals.adapter";
import {
  validateLogSourceSpec,
  type CoverageReport,
  type LogLineEvent,
  type LogSourceSpec,
  type MonitoringTarget,
  type OpsResource
} from "../models/signals.model";
import { TableSkeleton } from "../../../shared/ui/shimmer";

type Props = Readonly<{ token: string; baseUrl: string }>;

function JsonPanel({ data }: Readonly<{ data: unknown }>) {
  return (
    <ScrollArea.Autosize mah={360}>
      <Code block>{JSON.stringify(data, null, 2)}</Code>
    </ScrollArea.Autosize>
  );
}

function LogTailPanel({ baseUrl, token }: Props) {
  const [query, setQuery] = useState("");
  const [lines, setLines] = useState<LogLineEvent[]>([]);
  const [streaming, setStreaming] = useState(false);
  const [error, setError] = useState<ProblemDetails>();
  const abortRef = useRef<AbortController | null>(null);

  const stop = useCallback(() => {
    abortRef.current?.abort();
    abortRef.current = null;
    setStreaming(false);
  }, []);

  useEffect(() => stop, [stop]);

  const start = async () => {
    if (!query.trim()) return;
    stop();
    setError(undefined);
    setLines([]);
    const controller = new AbortController();
    abortRef.current = controller;
    setStreaming(true);
    try {
      await tailLogs(
        baseUrl,
        token,
        query.trim(),
        {
          onLine: (event) => setLines((prev) => [...prev.slice(-199), event]),
          onError: (detail) => setError({ title: "Tail stream error", detail })
        },
        controller.signal
      );
    } catch (e) {
      if (!controller.signal.aborted) setError(problemOf(e));
    } finally {
      if (abortRef.current === controller) setStreaming(false);
    }
  };

  return (
    <Card withBorder>
      <Stack gap={UI_SPACE.sm}>
        <form onSubmit={(e) => { e.preventDefault(); void start(); }}>
          <Group align="flex-end" gap={UI_SPACE.sm} wrap="wrap">
            <AppTextInput style={{ flex: 1, minWidth: 260 }} label="LogQL query" required value={query} onChange={(e) => setQuery(e.currentTarget.value)} />
            {streaming
              ? <AppButton compact intent="danger" onClick={stop}>Stop</AppButton>
              : <AppButton compact type="submit" disabled={!query.trim()}>Start tail</AppButton>}
          </Group>
        </form>
        {error && <ProblemAlert problem={error} />}
        <ScrollArea.Autosize mah={360}>
          <Stack gap={4}>
            {lines.length === 0 && <Text size="sm" c="dimmed">{streaming ? "Waiting for lines…" : "Enter a LogQL query to stream live logs."}</Text>}
            {lines.map((l, i) => (
              <Text key={`${l.timestamp}-${i}`} size="xs" ff="monospace" style={{ overflowWrap: "anywhere" }}>
                {l.timestamp} {l.line}
              </Text>
            ))}
          </Stack>
        </ScrollArea.Autosize>
      </Stack>
    </Card>
  );
}

function LogFieldsPanel({ baseUrl, token }: Props) {
  const [query, setQuery] = useState("");
  const [start, setStart] = useState("");
  const [end, setEnd] = useState("");
  const [fields, setFields] = useState<unknown[]>();
  const [error, setError] = useState<ProblemDetails>();
  const [busy, setBusy] = useState(false);

  const load = async () => {
    setBusy(true);
    setError(undefined);
    try {
      setFields(await getLogFields(baseUrl, token, { query: query.trim(), start, end }));
    } catch (e) {
      setError(problemOf(e));
    }
    setBusy(false);
  };

  return (
    <Card withBorder>
      <Stack gap={UI_SPACE.sm}>
        <form onSubmit={(e) => { e.preventDefault(); void load(); }}>
          <Group align="flex-end" gap={UI_SPACE.sm} wrap="wrap">
            <AppTextInput label="LogQL query" required value={query} onChange={(e) => setQuery(e.currentTarget.value)} />
            <AppTextInput label="Start" value={start} onChange={(e) => setStart(e.currentTarget.value)} />
            <AppTextInput label="End" value={end} onChange={(e) => setEnd(e.currentTarget.value)} />
            <AppButton compact type="submit" loading={busy} disabled={!query.trim()}>Detect fields</AppButton>
          </Group>
        </form>
        {error && <ProblemAlert problem={error} />}
        {fields && <JsonPanel data={fields} />}
      </Stack>
    </Card>
  );
}

function LogSourceRow({ item, baseUrl, token, onChanged }: Props & Readonly<{ item: OpsResource<LogSourceSpec>; onChanged: () => Promise<void> }>) {
  const [name, setName] = useState(item.spec.name);
  const [path, setPath] = useState(item.spec.path);
  const [selector, setSelector] = useState(item.spec.selector);
  const [enabled, setEnabled] = useState(item.spec.enabled);
  const [detail, setDetail] = useState<OpsResource<LogSourceSpec>>();
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<ProblemDetails>();

  const run = async (action: () => Promise<unknown>) => {
    setBusy(true);
    setError(undefined);
    try {
      await action();
      await onChanged();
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
            <Badge variant="dot" color={item.spec.enabled ? "green" : "gray"}>{item.spec.enabled ? "Enabled" : "Disabled"}</Badge>
            <Text size="xs" c="dimmed">v{item.version}</Text>
          </Group>
          <AppButton compact intent="secondary" loading={busy} onClick={() => void run(async () => setDetail(await getLogSource(baseUrl, token, item.id)))}>Inspect</AppButton>
        </Group>
        <Text size="xs" c="dimmed" ff="monospace">{item.id} · {item.spec.path || item.spec.selector}</Text>
        <Disclosure label="Edit log source">
          <form onSubmit={(e) => { e.preventDefault(); void run(() => patchLogSource(baseUrl, token, item.id, item.version, { name, path, selector, enabled })); }}>
            <Stack gap={UI_SPACE.sm}>
              <AppTextInput label="Name" value={name} onChange={(e) => setName(e.currentTarget.value)} />
              <AppTextInput label="Path" value={path} onChange={(e) => setPath(e.currentTarget.value)} />
              <AppTextInput label="Selector" value={selector} onChange={(e) => setSelector(e.currentTarget.value)} />
              <AppSwitch label="Enabled" checked={enabled} onChange={(e) => setEnabled(e.currentTarget.checked)} />
              <Group gap={UI_SPACE.sm}>
                <AppButton compact type="submit" loading={busy}>Save</AppButton>
                <AppButton
                  compact
                  intent="danger"
                  disabled={busy}
                  confirmTitle="Delete log source"
                  confirmLabel="Delete"
                  confirmMessage={`Delete log source "${item.spec.name}" (version ${item.version})?`}
                  onClick={() => void run(() => deleteLogSource(baseUrl, token, item.id, item.version))}
                >
                  Delete
                </AppButton>
              </Group>
            </Stack>
          </form>
        </Disclosure>
        {error && <ProblemAlert problem={error} />}
        {detail && <JsonPanel data={detail} />}
      </Stack>
    </Card>
  );
}

function LogSourcesPanel({ baseUrl, token }: Props) {
  const [sources, setSources] = useState<OpsResource<LogSourceSpec>[]>();
  const [error, setError] = useState<ProblemDetails>();
  const [notice, setNotice] = useState<string>("");
  const [spec, setSpec] = useState<LogSourceSpec>({ name: "", serverId: "", type: "", path: "", selector: "", enabled: true });
  const [busy, setBusy] = useState(false);

  const load = useCallback(async () => {
    try {
      setSources(await listLogSources(baseUrl, token));
      setError(undefined);
    } catch (e) {
      setError(problemOf(e));
    }
  }, [baseUrl, token]);

  useEffect(() => { void load(); }, [load]);

  const create = async () => {
    const validation = validateLogSourceSpec(spec);
    if (validation) {
      setError({ title: "Invalid log source", detail: validation });
      return;
    }
    setBusy(true);
    setError(undefined);
    setNotice("");
    try {
      await createLogSource(baseUrl, token, spec);
      setSpec({ name: "", serverId: "", type: "", path: "", selector: "", enabled: true });
      setNotice("Log source created.");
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
            <Title order={5}>Add log source</Title>
            <Group grow wrap="wrap">
              <AppTextInput label="Name" required value={spec.name} onChange={(e) => { const v = e.currentTarget.value; setSpec((s) => ({ ...s, name: v })); }} />
              <AppTextInput label="Server ID" value={spec.serverId} onChange={(e) => { const v = e.currentTarget.value; setSpec((s) => ({ ...s, serverId: v })); }} />
              <AppTextInput label="Type" required value={spec.type} onChange={(e) => { const v = e.currentTarget.value; setSpec((s) => ({ ...s, type: v })); }} />
            </Group>
            <Group grow wrap="wrap">
              <AppTextInput label="Path" value={spec.path} onChange={(e) => { const v = e.currentTarget.value; setSpec((s) => ({ ...s, path: v })); }} />
              <AppTextInput label="Selector" value={spec.selector} onChange={(e) => { const v = e.currentTarget.value; setSpec((s) => ({ ...s, selector: v })); }} />
            </Group>
            <Group justify="space-between">
              <AppSwitch label="Enabled" checked={spec.enabled} onChange={(e) => { const v = e.currentTarget.checked; setSpec((s) => ({ ...s, enabled: v })); }} />
              <AppButton compact type="submit" loading={busy}>Create</AppButton>
            </Group>
          </Stack>
        </form>
      </Card>
      {notice && <NoticeAlert notice={{ ok: true, text: notice }} onClose={() => setNotice("")} />}
      {error && <ProblemAlert problem={error} onRetry={() => void load()} />}
      {!sources && !error && <TableSkeleton rows={3} columns={3} />}
      {sources?.length === 0 && <Text size="sm" c="dimmed">No log sources configured.</Text>}
      {sources?.map((item) => <LogSourceRow key={item.id} item={item} baseUrl={baseUrl} token={token} onChanged={load} />)}
    </Stack>
  );
}

function MetricsSignalsPanel({ baseUrl, token }: Props) {
  const [targetId, setTargetId] = useState("");
  const [result, setResult] = useState<{ label: string; data: unknown }>();
  const [coverage, setCoverage] = useState<CoverageReport>();
  const [target, setTarget] = useState<MonitoringTarget>();
  const [error, setError] = useState<ProblemDetails>();
  const [busy, setBusy] = useState(false);

  const run = async (label: string, fn: () => Promise<unknown>) => {
    setBusy(true);
    setError(undefined);
    try {
      const data = await fn();
      setResult({ label, data });
    } catch (e) {
      setError(problemOf(e));
    }
    setBusy(false);
  };

  return (
    <Stack gap={UI_SPACE.lg}>
      <Card withBorder>
        <Stack gap={UI_SPACE.sm}>
          <Group gap={UI_SPACE.sm} wrap="wrap">
            <AppButton compact intent="secondary" loading={busy} onClick={() => void run("Metric catalog", () => getMetricsCatalog(baseUrl, token))}>Catalog</AppButton>
            <AppButton compact intent="secondary" loading={busy} onClick={() => void run("Available labels", () => getMetricAvailableLabels(baseUrl, token))}>Available labels</AppButton>
            <AppButton compact intent="secondary" loading={busy} onClick={() => void run("Recording rules", () => getRecordingRules(baseUrl, token))}>Recording rules</AppButton>
            <AppButton compact intent="secondary" loading={busy} onClick={() => void run("Metric coverage", async () => { const c = await getMetricCoverage(baseUrl, token); setCoverage(c); return c; })}>Coverage</AppButton>
          </Group>
          <form onSubmit={(e) => { e.preventDefault(); void run("Target detail", async () => { const t = await getMetricTarget(baseUrl, token, targetId.trim()); setTarget(t); return t; }); }}>
            <Group align="flex-end" gap={UI_SPACE.sm} wrap="wrap">
              <AppTextInput label="Target ID (job/instance)" required value={targetId} onChange={(e) => setTargetId(e.currentTarget.value)} />
              <AppButton compact type="submit" loading={busy} disabled={!targetId.trim()}>Inspect target</AppButton>
            </Group>
          </form>
        </Stack>
      </Card>
      {error && <ProblemAlert problem={error} />}
      {coverage && (
        <Card withBorder>
          <Group gap={UI_SPACE.sm}>
            <Text fw={600}>Coverage</Text>
            <Badge variant="light">{coverage.verified}/{coverage.applicable} verified</Badge>
            {coverage.targetsUp !== undefined && <Badge color="green">{coverage.targetsUp} up</Badge>}
            {coverage.targetsDown !== undefined && <Badge color="red">{coverage.targetsDown} down</Badge>}
          </Group>
        </Card>
      )}
      {target && (
        <Card withBorder>
          <Text size="sm">{target.job} / {target.instance} · {target.health} · {target.lastScrape}</Text>
        </Card>
      )}
      {result && (
        <Card withBorder>
          <Stack gap={UI_SPACE.sm}>
            <Title order={5}>{result.label}</Title>
            <JsonPanel data={result.data} />
          </Stack>
        </Card>
      )}
    </Stack>
  );
}

function TracesAndNetworkPanel({ baseUrl, token }: Props) {
  const [q, setQ] = useState("");
  const [tags, setTags] = useState("");
  const [minDuration, setMinDuration] = useState("");
  const [maxDuration, setMaxDuration] = useState("");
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
        <form onSubmit={(e) => { e.preventDefault(); void run("Traces", () => searchTraces(baseUrl, token, { q, tags, minDuration, maxDuration })); }}>
          <Stack gap={UI_SPACE.sm}>
            <Group grow wrap="wrap">
              <AppTextInput label="TraceQL query" value={q} onChange={(e) => setQ(e.currentTarget.value)} />
              <AppTextInput label="Tags" value={tags} onChange={(e) => setTags(e.currentTarget.value)} />
              <AppTextInput label="Min duration" value={minDuration} onChange={(e) => setMinDuration(e.currentTarget.value)} />
              <AppTextInput label="Max duration" value={maxDuration} onChange={(e) => setMaxDuration(e.currentTarget.value)} />
            </Group>
            <Group gap={UI_SPACE.sm} wrap="wrap">
              <AppButton compact type="submit" loading={busy}>Search traces</AppButton>
              <AppButton compact intent="secondary" loading={busy} onClick={() => void run("Trace services", () => getTraceServices(baseUrl, token))}>Trace services</AppButton>
              <AppButton compact intent="secondary" loading={busy} onClick={() => void run("Network latency", () => getNetworkLatency(baseUrl, token))}>Network latency</AppButton>
              <AppButton compact intent="secondary" loading={busy} onClick={() => void run("Network probes", () => getNetworkProbes(baseUrl, token))}>Network probes</AppButton>
              <AppButton compact intent="secondary" loading={busy} onClick={() => void run("Network DNS", () => getNetworkDns(baseUrl, token))}>Network DNS</AppButton>
              <AppButton compact intent="secondary" loading={busy} onClick={() => void run("Network errors", () => getNetworkErrors(baseUrl, token))}>Network errors</AppButton>
            </Group>
          </Stack>
        </form>
      </Card>
      {error && <ProblemAlert problem={error} />}
      {result && (
        <Card withBorder>
          <Stack gap={UI_SPACE.sm}>
            <Title order={5}>{result.label}</Title>
            {Array.isArray(result.data) && result.data.length === 0 ? (
              <Text size="sm" c="dimmed">No items returned.</Text>
            ) : Array.isArray(result.data) && result.data.every((item) => typeof item === "string") ? (
              <Table>
                <Table.Tbody>
                  {(result.data as string[]).map((v, i) => <Table.Tr key={`${v}-${i}`}><Table.Td ff="monospace">{v}</Table.Td></Table.Tr>)}
                </Table.Tbody>
              </Table>
            ) : (
              <JsonPanel data={result.data} />
            )}
          </Stack>
        </Card>
      )}
    </Stack>
  );
}

export function SignalsView({ token, baseUrl }: Props) {
  return (
    <Tabs defaultValue="tail" keepMounted={false}>
      <Tabs.List className="portal-tabs-list" mb="md">
        <Tabs.Tab value="tail">Log tail</Tabs.Tab>
        <Tabs.Tab value="fields">Log fields</Tabs.Tab>
        <Tabs.Tab value="sources">Log sources</Tabs.Tab>
        <Tabs.Tab value="metrics">Metrics</Tabs.Tab>
        <Tabs.Tab value="traces-net">Traces &amp; Network</Tabs.Tab>
      </Tabs.List>
      <Tabs.Panel value="tail"><LogTailPanel baseUrl={baseUrl} token={token} /></Tabs.Panel>
      <Tabs.Panel value="fields"><LogFieldsPanel baseUrl={baseUrl} token={token} /></Tabs.Panel>
      <Tabs.Panel value="sources"><LogSourcesPanel baseUrl={baseUrl} token={token} /></Tabs.Panel>
      <Tabs.Panel value="metrics"><MetricsSignalsPanel baseUrl={baseUrl} token={token} /></Tabs.Panel>
      <Tabs.Panel value="traces-net"><TracesAndNetworkPanel baseUrl={baseUrl} token={token} /></Tabs.Panel>
    </Tabs>
  );
}
