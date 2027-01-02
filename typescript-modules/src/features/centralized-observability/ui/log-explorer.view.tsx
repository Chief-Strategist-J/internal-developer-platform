"use client";

import { Fragment, useCallback, useEffect, useState, type ReactNode } from "react";
import { IconActivity, IconArrowsDiff, IconCompass, IconFileText, IconGauge, IconHeartRateMonitor, IconHome, IconLayoutDashboard, IconNetwork, IconServer } from "@tabler/icons-react";
import { Badge, Card, Checkbox, Group, MultiSelect, Pagination, Select, SimpleGrid, Stack, Table, Tabs, Text, TextInput, Title, Box } from "@mantine/core";
import { AppButton } from "../../../shared/ui/action-button";
import { NoticeAlert } from "../../../shared/ui/problem-alert";
import { UI_SPACE } from "../../../shared/theme/theme";
import { listRuns, searchLogs } from "../adapter/log-explorer.adapter";
import { DashboardsAlertsView } from "./dashboards-alerts.view";
import { ExploreView } from "./explore.view";
import { OverviewView, type OverviewSlots } from "./overview.view";
import { HealthDiagnosticsView } from "./health-diagnostics.view";
import { MonitoringView } from "./monitoring.view";
import { SignalsView } from "./signals.view";
import { compare, differing, filterLines, levelOf, LEVELS, LOG_LIMIT, MAX_COMPARED, PAGE_SIZE, subjects, TIME_RANGES, type LogLine, type Run, type Subject } from "../models/log-explorer.model";

const TONE: Record<string, string> = { ERROR: "red", WARN: "yellow", INFO: "blue" };
const messageOf = (e: unknown) => (e instanceof Error ? e.message : String(e));

function RailItem({ value, icon, label, detail }: Readonly<{ value: string; icon: ReactNode; label: string; detail: string }>) {
  return (
    <Tabs.Tab value={value} leftSection={icon}>
      <Stack gap={1} miw={0}>
        <Text size="sm" fw={600} lh={1.3} truncate>{label}</Text>
        <Text size="xs" c="dimmed" lh={1.25} truncate>{detail}</Text>
      </Stack>
    </Tabs.Tab>
  );
}

function Chips({ options, picked, onChange }: Readonly<{ options: readonly { value: string; count: number }[]; picked: readonly string[]; onChange: (next: string[]) => void }>) {
  return (
    <Group gap={UI_SPACE.sm}>
      {options.map(({ value, count }) => (
        <AppButton key={value} compact intent={picked.includes(value) ? "primary" : "secondary"} aria-pressed={picked.includes(value)}
          onClick={() => onChange(picked.includes(value) ? picked.filter((v) => v !== value) : [...picked, value])}>{`${value} ${count}`}</AppButton>
      ))}
    </Group>
  );
}

function Stat({ label, value, of }: Readonly<{ label: string; value: number; of: string }>) {
  return (
    <Stack gap={0}>
      <Text size="xs" c="dimmed">{label}</Text>
      <Text size="xl" fw={600}>{value}</Text>
      <Text size="xs" c="dimmed">{of}</Text>
    </Stack>
  );
}

function Compare({ baseUrl, token, choices }: Readonly<{ baseUrl: string; token: string; choices: readonly Subject[] }>) {
  const [picked, setPicked] = useState<string[]>([]);
  const [columns, setColumns] = useState<{ subject: Subject; lines: LogLine[] }[]>([]);
  const [error, setError] = useState("");
  const [open, setOpen] = useState("");

  useEffect(() => {
    let current = true;
    const chosen = choices.filter((c) => picked.includes(c.id));
    Promise.all(chosen.map(async (subject) => ({ subject, lines: await searchLogs(baseUrl, token, subject) })))
      .then((next) => { if (current) { setColumns(next); setError(""); } })
      .catch((e: unknown) => { if (current) setError(messageOf(e)); });
    return () => { current = false; };
  }, [picked, choices, baseUrl, token]);

  const rows = compare(columns.map((c) => c.lines));
  return (
    <Group align="flex-start" gap={UI_SPACE.lg} wrap="wrap">
      <Card withBorder w={280}>
        <Stack gap={UI_SPACE.sm}>
          <Title order={4}>Pick up to {MAX_COMPARED}</Title>
          {choices.length === 0 && <Text size="sm" c="dimmed">No services or versions in this time range.</Text>}
          {choices.map((c) => (
            <Checkbox key={c.id} label={c.service} description={c.detail} checked={picked.includes(c.id)}
              disabled={!picked.includes(c.id) && picked.length >= MAX_COMPARED}
              onChange={(e) => setPicked(e.currentTarget.checked ? [...picked, c.id] : picked.filter((id) => id !== c.id))} />
          ))}
        </Stack>
      </Card>
      <Card withBorder style={{ flex: 1, minWidth: 320 }}>
        {error && <NoticeAlert notice={{ ok: false, text: error }} />}
        {columns.length < 2 ? (
          <Text size="sm" c="dimmed">Pick at least two services or versions to compare.</Text>
        ) : (
          <Stack gap={UI_SPACE.lg}>
            <Title order={3}>{differing(rows)} things are different</Title>
            <Table.ScrollContainer minWidth={480}>
              <Table verticalSpacing="sm">
                <Table.Thead>
                  <Table.Tr>
                    <Table.Th />
                    {columns.map(({ subject }) => (
                      <Table.Th key={subject.id}>{subject.service}<Text size="xs" c="dimmed">{subject.detail}</Text></Table.Th>
                    ))}
                  </Table.Tr>
                </Table.Thead>
                <Table.Tbody>
                  {rows.map((row) => (
                    <Fragment key={row.label}>
                      <Table.Tr>
                        <Table.Td>
                          <AppButton compact intent="secondary" aria-expanded={open === row.label} onClick={() => setOpen(open === row.label ? "" : row.label)}>
                            {open === row.label ? "▾" : "▸"} {row.label}
                          </AppButton>
                        </Table.Td>
                        {(row.values ?? []).map((v, i) => (
                          <Table.Td key={columns[i]!.subject.id}>{v.text}{v.note && <Text size="xs" c="teal">{v.note}</Text>}</Table.Td>
                        ))}
                      </Table.Tr>
                      {open === row.label && (
                        <Table.Tr>
                          <Table.Td />
                          {(row.values ?? []).map((v, i) => (
                            <Table.Td key={columns[i]!.subject.id} style={{ verticalAlign: "top" }}>
                              <Stack gap={UI_SPACE.sm}>
                                {v.lines.length === 0 && <Text size="xs" c="dimmed">Nothing here.</Text>}
                                {v.lines.map((l, n) => (
                                  <Stack key={`${l.timestamp}-${n}`} gap={0}>
                                    <Text size="xs" c="dimmed">{new Date(l.timestamp).toLocaleString()} · {l.level}</Text>
                                    <Text size="xs" ff="monospace" style={{ overflowWrap: "anywhere" }}>{l.line}</Text>
                                  </Stack>
                                ))}
                              </Stack>
                            </Table.Td>
                          ))}
                        </Table.Tr>
                      )}
                    </Fragment>
                  ))}
                </Table.Tbody>
              </Table>
            </Table.ScrollContainer>
            <Text size="xs" c="dimmed">Counts cover the newest {LOG_LIMIT} lines of each. A version means the lines written while it was live.</Text>
          </Stack>
        )}
      </Card>
    </Group>
  );
}

export type LogExplorerViewProps = Readonly<{
  token: string;
  baseUrl: string;
  serverOps?: ReactNode;
  meshOps?: ReactNode;
  platformHealth?: ReactNode;
  overview?: OverviewSlots;
  onOpenConnectors?: () => void;
}>;

export function LogExplorerView({ token, baseUrl, serverOps, meshOps, platformHealth, onOpenConnectors, overview }: LogExplorerViewProps) {
  const [range, setRange] = useState(TIME_RANGES[1]!.value);
  const [search, setSearch] = useState("");
  const [data, setData] = useState<{ lines: LogLine[]; runs: Run[]; from: string; to: string }>({ lines: [], runs: [], from: "", to: "" });
  const [services, setServices] = useState<string[]>([]);
  const [levels, setLevels] = useState<string[]>([]);
  const [page, setPage] = useState(1);
  const [error, setError] = useState("");
  const [loading, setLoading] = useState(false);
  const [tab, setTab] = useState("overview");
  const activeTab = (tab === "servers-agents" && !serverOps) || (tab === "mesh" && !meshOps) ? "logs" : tab;

  const reload = useCallback(async (q: string, picked: readonly string[]) => {
    if (!token) return;
    setLoading(true);
    const to = new Date();
    const window = { from: new Date(to.getTime() - Number(range) * 1000).toISOString(), to: to.toISOString() };
    try {
      const asked = picked.length ? picked.map((service) => searchLogs(baseUrl, token, { ...window, q, service })) : [searchLogs(baseUrl, token, { ...window, q })];
      const [found, runs] = await Promise.all([Promise.all(asked), listRuns(baseUrl, token)]);
      const lines = found.flat().sort((a, b) => Date.parse(b.timestamp) - Date.parse(a.timestamp));
      setData({ lines, runs, ...window });
      setError("");
    } catch (e) {
      setError(messageOf(e));
    }
    setPage(1);
    setLoading(false);
  }, [token, baseUrl, range]);
  const [applied, setApplied] = useState("");
  useEffect(() => { void reload(applied, services); }, [reload, applied, services]);

  const [choices, setChoices] = useState<Subject[]>([]);
  useEffect(() => {
    if (data.from) setChoices(subjects([...new Set(data.lines.map((l) => l.service))], data.runs, data.from, data.to));
  }, [data]);

  const shown = filterLines(data.lines, [], levels);
  const count = (value: string, of: (l: LogLine) => string) => ({ value, count: data.lines.filter((l) => of(l) === value).length });
  const names = [...new Set([...services, ...data.lines.map((l) => l.service), ...data.runs.map((r) => r.service_name)])].sort();
  const pages = Math.max(1, Math.ceil(shown.length / PAGE_SIZE));

  if (!token) return <Text size="sm" c="dimmed">Sign in to see logs.</Text>;
  const logToolbar = (
    <Stack gap={UI_SPACE.sm}>
      {error && <NoticeAlert notice={{ ok: false, text: error }} onClose={() => setError("")} />}
      <Group justify="space-between" wrap="wrap" gap={UI_SPACE.sm}>
        <Select aria-label="Time range" data={TIME_RANGES} value={range} allowDeselect={false} onChange={(v) => v && setRange(v)} />
        <AppButton compact intent="secondary" loading={loading} onClick={() => void reload(applied, services)}>Refresh</AppButton>
      </Group>
    </Stack>
  );
  return (
    <Box className="watch-shell watch-all" data-mantine-color-scheme="dark">
    <Tabs orientation="vertical" variant="pills" className="connector-tabs" value={activeTab} onChange={(v) => v && setTab(v)} keepMounted>
      <Tabs.List className="connector-rail" aria-label="Observability sections">
        <RailItem value="overview" icon={<IconHome size={18} aria-hidden="true" />} label="Overview" detail="Status, incidents & latency" />
        <RailItem value="logs" icon={<IconFileText size={18} aria-hidden="true" />} label="Logs" detail="Search & filter service logs" />
        <RailItem value="compare" icon={<IconArrowsDiff size={18} aria-hidden="true" />} label="Compare" detail="Diff services or versions" />
        <RailItem value="explore" icon={<IconCompass size={18} aria-hidden="true" />} label="Explore" detail="Run catalog operations" />
        <RailItem value="signals" icon={<IconActivity size={18} aria-hidden="true" />} label="Signals" detail="Tail, fields, metrics & traces" />
        <RailItem value="monitoring" icon={<IconGauge size={18} aria-hidden="true" />} label="Monitoring" detail="Overview, alerts & retention" />
        <RailItem value="health-diagnostics" icon={<IconHeartRateMonitor size={18} aria-hidden="true" />} label="Health & Diagnostics" detail="Checks, impact & root causes" />
        <RailItem value="dashboards-alerts" icon={<IconLayoutDashboard size={18} aria-hidden="true" />} label="Dashboards & Alerts" detail="Grafana dashboards & rules" />
        {serverOps && <RailItem value="servers-agents" icon={<IconServer size={18} aria-hidden="true" />} label="Servers & Agents" detail="Host telemetry & agents" />}
        {meshOps && <RailItem value="mesh" icon={<IconNetwork size={18} aria-hidden="true" />} label="Mesh" detail="Service mesh observability" />}
      </Tabs.List>
      <Tabs.Panel value="overview" miw={0}>{activeTab === "overview" && <OverviewView baseUrl={baseUrl} token={token} slots={overview} onOpenTab={setTab} />}</Tabs.Panel>
      <Tabs.Panel value="logs" miw={0}><Title order={2} className="watch-heading" mb="sm">Logs</Title>
        <Stack gap={UI_SPACE.lg}>
          {activeTab === "logs" && logToolbar}
          <Card withBorder>
            <Stack gap={UI_SPACE.lg}>
              <SimpleGrid cols={{ base: 2, md: 4 }}>
                <Stat label="Lines in view" value={shown.length} of={`of ${data.lines.length} newest`} />
                <Stat label="Errors" value={shown.filter((l) => levelOf(l) === "ERROR").length} of="in view" />
                <Stat label="Warnings" value={shown.filter((l) => l.level === "WARN").length} of="in view" />
                <Stat label="Services" value={new Set(shown.map((l) => l.service)).size} of={`of ${names.length}`} />
              </SimpleGrid>
              <form onSubmit={(e) => { e.preventDefault(); setApplied(search); }}>
                <TextInput aria-label="Search log text" placeholder="Search log text, then press Enter" value={search} onChange={(e) => setSearch(e.currentTarget.value)} />
              </form>
              <MultiSelect label="Services" placeholder={services.length ? "" : "All services"} data={names} value={services} onChange={setServices} searchable clearable />
              <Chips options={LEVELS.map((v) => count(v, levelOf))} picked={levels} onChange={(v) => { setLevels(v); setPage(1); }} />
              {shown.length === 0 ? (
                <Text size="sm" c="dimmed">{loading ? "Loading…" : "No log lines match."}</Text>
              ) : (
                <Table.ScrollContainer minWidth={640}>
                  <Table>
                    <Table.Thead>
                      <Table.Tr>{["Time", "Service", "Level", "Message", "Trace"].map((h) => <Table.Th key={h}>{h}</Table.Th>)}</Table.Tr>
                    </Table.Thead>
                    <Table.Tbody>
                      {shown.slice((page - 1) * PAGE_SIZE, page * PAGE_SIZE).map((l, i) => (
                        <Table.Tr key={`${l.timestamp}-${l.service}-${i}`}>
                          <Table.Td style={{ whiteSpace: "nowrap" }}>{new Date(l.timestamp).toLocaleString()}</Table.Td>
                          <Table.Td>{l.service}</Table.Td>
                          <Table.Td><Badge variant="dot" color={TONE[levelOf(l)] ?? "gray"}>{l.level}</Badge></Table.Td>
                          <Table.Td style={{ overflowWrap: "anywhere" }}>{l.line}</Table.Td>
                          <Table.Td ff="monospace">{l.traceId?.slice(0, 8) ?? "—"}</Table.Td>
                        </Table.Tr>
                      ))}
                    </Table.Tbody>
                  </Table>
                </Table.ScrollContainer>
              )}
              <Group justify="space-between">
                <Text size="xs" c="dimmed">{shown.length} lines</Text>
                <Pagination total={pages} value={Math.min(page, pages)} onChange={setPage} />
              </Group>
            </Stack>
          </Card>
        </Stack>
      </Tabs.Panel>
      <Tabs.Panel value="compare" miw={0}><Title order={2} className="watch-heading" mb="sm">Compare</Title>
        <Stack gap={UI_SPACE.lg}>
          {activeTab === "compare" && logToolbar}
          <Compare baseUrl={baseUrl} token={token} choices={choices} />
        </Stack>
      </Tabs.Panel>
      <Tabs.Panel value="explore" miw={0}><Title order={2} className="watch-heading" mb="sm">Explore</Title>{activeTab === "explore" && <ExploreView baseUrl={baseUrl} token={token} onConnect={onOpenConnectors} />}</Tabs.Panel>
      <Tabs.Panel value="signals" miw={0}><Title order={2} className="watch-heading" mb="sm">Signals</Title>{activeTab === "signals" && <SignalsView baseUrl={baseUrl} token={token} />}</Tabs.Panel>
      <Tabs.Panel value="monitoring" miw={0}><Title order={2} className="watch-heading" mb="sm">Monitoring</Title>{activeTab === "monitoring" && <MonitoringView baseUrl={baseUrl} token={token} />}</Tabs.Panel>
      <Tabs.Panel value="health-diagnostics" miw={0}><Title order={2} className="watch-heading" mb="sm">Health &amp; Diagnostics</Title>{activeTab === "health-diagnostics" && <HealthDiagnosticsView baseUrl={baseUrl} token={token} platformHealth={platformHealth} />}</Tabs.Panel>
      <Tabs.Panel value="dashboards-alerts" miw={0}><Title order={2} className="watch-heading" mb="sm">Dashboards &amp; Alerts</Title>{activeTab === "dashboards-alerts" && <DashboardsAlertsView baseUrl={baseUrl} token={token} />}</Tabs.Panel>
      {serverOps && <Tabs.Panel value="servers-agents" miw={0}><Title order={2} className="watch-heading" mb="sm">Servers &amp; Agents</Title>{activeTab === "servers-agents" && serverOps}</Tabs.Panel>}
      {meshOps && <Tabs.Panel value="mesh" miw={0}><Title order={2} className="watch-heading" mb="sm">Mesh</Title>{activeTab === "mesh" && meshOps}</Tabs.Panel>}
    </Tabs>
    </Box>
  );
}
