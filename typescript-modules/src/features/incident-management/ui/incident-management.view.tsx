"use client";

import React, { useCallback, useEffect, useMemo, useState } from "react";
import { Alert, Badge, Code, Group, Modal, Paper, SimpleGrid, Stack, Table, Tabs, Text } from "@mantine/core";
import { IconAlertTriangle, IconAppWindow, IconCheck, IconClock, IconEdit, IconRefresh, IconShieldCheck } from "@tabler/icons-react";
import { THEME_STATUS_COLOR } from "../../../shared/theme/theme";
import { AppButton } from "../../../shared/ui/action-button";
import { AppSelect, AppTextarea, AppTextInput } from "../../../shared/ui/inputs";
import { NoticeAlert, type NoticeLike } from "../../../shared/ui/problem-alert";
import { SectionHeader } from "../../../shared/ui/section-header";
import { SignInRequired } from "../../../shared/ui/sign-in-required";
import { PeoplePicker, personName, usePeople } from "../../../shared/ui/people";
import { IncidentApiError, IncidentManagementHttpAdapter } from "../adapter/incident-management.adapter";
import {
  APP_INCIDENT_STATUSES,
  INCIDENT_PATCH_STATUSES,
  INCIDENT_SEVERITIES,
  type AppIncidentDTO,
  type AppIncidentStatus,
  type IncidentDTO,
  type IncidentPatchStatus,
  type IncidentSeverity,
  type IncidentState,
  type IncidentTimelineEntryDTO
} from "../models/incident-management.model";
import { OncallHandoffPanel } from "./incident-handoff.view";
import { OncallSchedulePanel } from "./oncall-schedule.panel";

const SEVERITY_COLOR: Record<string, string> = {
  sev1: THEME_STATUS_COLOR.danger,
  sev2: THEME_STATUS_COLOR.warn,
  sev3: THEME_STATUS_COLOR.pending,
  sev4: THEME_STATUS_COLOR.neutral,
  SEV1: THEME_STATUS_COLOR.danger,
  SEV2: THEME_STATUS_COLOR.warn,
  SEV3: THEME_STATUS_COLOR.pending,
  SEV4: THEME_STATUS_COLOR.neutral
};

const STATE_COLOR: Record<IncidentState | AppIncidentStatus, string> = {
  declared: THEME_STATUS_COLOR.danger,
  on_call_paged: THEME_STATUS_COLOR.warn,
  acknowledged: THEME_STATUS_COLOR.pending,
  monitoring: THEME_STATUS_COLOR.pending,
  resolved: THEME_STATUS_COLOR.ok,
  OPEN: THEME_STATUS_COLOR.danger,
  ACKNOWLEDGED: THEME_STATUS_COLOR.pending,
  RESOLVED: THEME_STATUS_COLOR.ok
};

function toErrorNotice(error: Error): NoticeLike {
  if (error instanceof IncidentApiError) {
    return {
      ok: false,
      text: error.message,
      status: error.status,
      code: error.code,
      traceId: error.traceId,
      requestId: error.requestId
    };
  }
  return { ok: false, text: error.message };
}

function formatDetailMap(detail: Record<string, string> | undefined): string {
  const entries = Object.entries(detail ?? {});
  return entries.length ? entries.map(([k, v]) => `${k}=${v}`).join(", ") : "—";
}

function formatTimestamp(value: string | undefined): string {
  if (!value) return "—";
  const parsed = new Date(value);
  return Number.isNaN(parsed.getTime()) ? value : parsed.toLocaleString();
}

export function IncidentManagementViewComponent({
  token,
  baseUrl,
  onSignIn
}: {
  token: string;
  baseUrl: string;
  onSignIn: () => void;
}) {
  const api = useMemo(() => new IncidentManagementHttpAdapter(baseUrl), [baseUrl]);
  const [tab, setTab] = useState<string>("incidents");
  const [incidents, setIncidents] = useState<readonly IncidentDTO[]>([]);
  const [nextCursor, setNextCursor] = useState("");
  const [notice, setNotice] = useState<NoticeLike | null>(null);
  const [busy, setBusy] = useState(false);

  const [title, setTitle] = useState("");
  const [severity, setSeverity] = useState<IncidentSeverity>("sev3");
  const [service, setService] = useState("");
  const [cluster, setCluster] = useState("");
  const [environment, setEnvironment] = useState("");
  const [note, setNote] = useState("");

  const [selected, setSelected] = useState<IncidentDTO | null>(null);
  const [selectedEtag, setSelectedEtag] = useState("");
  const [timeline, setTimeline] = useState<readonly IncidentTimelineEntryDTO[]>([]);
  const [timelineCursor, setTimelineCursor] = useState("");

  const [editing, setEditing] = useState<IncidentDTO | null>(null);
  const [editEtag, setEditEtag] = useState("");
  const [editTitle, setEditTitle] = useState("");
  const [editSeverity, setEditSeverity] = useState<IncidentSeverity>("sev3");
  const [editStatus, setEditStatus] = useState<IncidentPatchStatus | null>(null);
  const [editNote, setEditNote] = useState("");
  const [editCommander, setEditCommander] = useState("");
  const people = usePeople(token);

  const [appId, setAppId] = useState("");
  const [appStatus, setAppStatus] = useState<AppIncidentStatus | null>(null);
  const [appIncidents, setAppIncidents] = useState<readonly AppIncidentDTO[]>([]);
  const [appCursor, setAppCursor] = useState("");
  const [appLoaded, setAppLoaded] = useState(false);

  const loadIncidents = useCallback(async (cursor = "") => {
    if (!token) {
      setIncidents([]);
      setNextCursor("");
      return;
    }
    const res = await api.listIncidents(token, { cursor: cursor || undefined });
    if (!res.success) {
      setNotice(toErrorNotice(res.error));
      return;
    }
    setIncidents((current) => (cursor ? [...current, ...res.data.items] : res.data.items));
    setNextCursor(res.data.hasMore ? res.data.nextCursor : "");
  }, [api, token]);

  useEffect(() => {
    void loadIncidents();
  }, [loadIncidents]);

  const loadTimeline = useCallback(async (incidentId: string, cursor = "") => {
    const res = await api.getTimeline(token, incidentId, { cursor: cursor || undefined });
    if (!res.success) {
      setNotice(toErrorNotice(res.error));
      return;
    }
    setTimeline((current) => (cursor ? [...current, ...res.data.items] : res.data.items));
    setTimelineCursor(res.data.hasMore ? res.data.nextCursor : "");
  }, [api, token]);

  const inspectIncident = async (incidentId: string) => {
    setBusy(true);
    const res = await api.getIncident(token, incidentId);
    setBusy(false);
    if (!res.success) {
      setNotice(toErrorNotice(res.error));
      return;
    }
    setSelected(res.data.incident);
    setSelectedEtag(res.data.etag);
    setTimeline([]);
    setTimelineCursor("");
    await loadTimeline(incidentId);
  };

  const handleCreate = async (e: React.FormEvent) => {
    e.preventDefault();
    setBusy(true);
    const res = await api.createIncident(token, {
      title: title.trim(),
      severity,
      service: service.trim(),
      ...(cluster.trim() ? { cluster: cluster.trim() } : {}),
      ...(environment.trim() ? { environment: environment.trim() } : {}),
      ...(note.trim() ? { note: note.trim() } : {})
    });
    setBusy(false);
    if (!res.success) {
      setNotice(toErrorNotice(res.error));
      return;
    }
    setTitle("");
    setNote("");
    setNotice({ ok: true, text: `Incident ${res.data.incident.incidentId} declared.` });
    setSelected(res.data.incident);
    setSelectedEtag(res.data.etag);
    await loadIncidents();
    await loadTimeline(res.data.incident.incidentId);
  };

  const handleAcknowledge = async (inc: IncidentDTO) => {
    setBusy(true);
    const fresh = await api.getIncident(token, inc.incidentId);
    if (!fresh.success) {
      setBusy(false);
      setNotice(toErrorNotice(fresh.error));
      return;
    }
    const res = await api.acknowledgeIncident(token, inc.incidentId, fresh.data.etag || fresh.data.incident.version);
    setBusy(false);
    if (!res.success) {
      setNotice(toErrorNotice(res.error));
      return;
    }
    setNotice({ ok: true, text: `Incident ${res.data.incident.incidentId} acknowledged.` });
    if (selected?.incidentId === res.data.incident.incidentId) {
      setSelected(res.data.incident);
      setSelectedEtag(res.data.etag);
      await loadTimeline(res.data.incident.incidentId);
    }
    await loadIncidents();
  };

  const handleResolve = async (inc: IncidentDTO) => {
    setBusy(true);
    const fresh = await api.getIncident(token, inc.incidentId);
    if (!fresh.success) {
      setBusy(false);
      setNotice(toErrorNotice(fresh.error));
      return;
    }
    const res = await api.resolveIncident(token, inc.incidentId, fresh.data.etag || fresh.data.incident.version);
    setBusy(false);
    if (!res.success) {
      setNotice(toErrorNotice(res.error));
      return;
    }
    setNotice({ ok: true, text: `Incident ${res.data.incident.incidentId} resolved.` });
    if (selected?.incidentId === res.data.incident.incidentId) {
      setSelected(res.data.incident);
      setSelectedEtag(res.data.etag);
      await loadTimeline(res.data.incident.incidentId);
    }
    await loadIncidents();
  };

  const openEdit = async (inc: IncidentDTO) => {
    setBusy(true);
    const fresh = await api.getIncident(token, inc.incidentId);
    setBusy(false);
    if (!fresh.success) {
      setNotice(toErrorNotice(fresh.error));
      return;
    }
    setEditing(fresh.data.incident);
    setEditEtag(fresh.data.etag || String(fresh.data.incident.version));
    setEditTitle(fresh.data.incident.title);
    setEditSeverity(fresh.data.incident.severity);
    setEditStatus(null);
    setEditNote("");
    setEditCommander(fresh.data.incident.commanderUserId ?? "");
  };

  const handlePatch = async (e: React.FormEvent) => {
    e.preventDefault();
    if (!editing) return;
    setBusy(true);
    const res = await api.patchIncident(
      token,
      editing.incidentId,
      {
        title: editTitle.trim(),
        severity: editSeverity,
        ...(editStatus ? { status: editStatus } : {}),
        ...(editCommander !== (editing.commanderUserId ?? "") ? { commanderUserId: editCommander } : {}),
        ...(editNote.trim() ? { note: editNote.trim() } : {})
      },
      editEtag || editing.version
    );
    setBusy(false);
    if (!res.success) {
      setNotice(toErrorNotice(res.error));
      return;
    }
    setEditing(null);
    setNotice({ ok: true, text: `Incident ${res.data.incident.incidentId} updated.` });
    if (selected?.incidentId === res.data.incident.incidentId) {
      setSelected(res.data.incident);
      setSelectedEtag(res.data.etag);
      await loadTimeline(res.data.incident.incidentId);
    }
    await loadIncidents();
  };

  const loadAppIncidents = async (cursor = "") => {
    const trimmed = appId.trim();
    if (!trimmed) return;
    setBusy(true);
    const res = await api.listAppIncidents(token, trimmed, {
      status: appStatus ?? undefined,
      cursor: cursor || undefined
    });
    setBusy(false);
    if (!res.success) {
      setNotice(toErrorNotice(res.error));
      return;
    }
    setAppLoaded(true);
    setAppIncidents((current) => (cursor ? [...current, ...res.data.items] : res.data.items));
    setAppCursor(res.data.hasMore ? res.data.nextCursor : "");
  };

  if (!token) return <SignInRequired title="Sign in to manage incidents" onSignIn={onSignIn} />;

  const openCount = incidents.filter((i) => i.state === "declared" || i.state === "on_call_paged").length;
  const ackCount = incidents.filter((i) => i.state === "acknowledged" || i.state === "monitoring").length;
  const resolvedCount = incidents.filter((i) => i.state === "resolved").length;

  return (
    <Stack gap={16} w="100%">
      {notice && <NoticeAlert notice={notice} onClose={() => setNotice(null)} />}

      <SimpleGrid cols={{ base: 2, lg: 4 }} spacing={8} verticalSpacing={8}>
        <Paper withBorder radius="md" p={12} bg="var(--bg-surface)">
          <Stack gap={4}>
            <Text fz={11} c="var(--text-muted)" fw={500} tt="uppercase" style={{ letterSpacing: "0.05em" }}>Loaded</Text>
            <Text fz={22} lh={1.15} fw={600} className="tabular-nums">{incidents.length}</Text>
            <Text fz={11} c="var(--text-secondary)">Incidents in view</Text>
          </Stack>
        </Paper>
        <Paper withBorder radius="md" p={12} bg="var(--bg-surface)">
          <Stack gap={4}>
            <Text fz={11} c="var(--text-muted)" fw={500} tt="uppercase" style={{ letterSpacing: "0.05em" }}>Open / paged</Text>
            <Text fz={22} lh={1.15} fw={600} c={openCount > 0 ? THEME_STATUS_COLOR.danger : "var(--text-primary)"} className="tabular-nums">{openCount}</Text>
            <Text fz={11} c="var(--text-secondary)">Awaiting acknowledgement</Text>
          </Stack>
        </Paper>
        <Paper withBorder radius="md" p={12} bg="var(--bg-surface)">
          <Stack gap={4}>
            <Text fz={11} c="var(--text-muted)" fw={500} tt="uppercase" style={{ letterSpacing: "0.05em" }}>Acknowledged</Text>
            <Text fz={22} lh={1.15} fw={600} c={ackCount > 0 ? THEME_STATUS_COLOR.pending : "var(--text-primary)"} className="tabular-nums">{ackCount}</Text>
            <Text fz={11} c="var(--text-secondary)">Assigned to responder</Text>
          </Stack>
        </Paper>
        <Paper withBorder radius="md" p={12} bg="var(--bg-surface)">
          <Stack gap={4}>
            <Text fz={11} c="var(--text-muted)" fw={500} tt="uppercase" style={{ letterSpacing: "0.05em" }}>Resolved</Text>
            <Text fz={22} lh={1.15} fw={600} c={resolvedCount > 0 ? THEME_STATUS_COLOR.ok : "var(--text-primary)"} className="tabular-nums">{resolvedCount}</Text>
            <Text fz={11} c="var(--text-secondary)">Recovered</Text>
          </Stack>
        </Paper>
      </SimpleGrid>

      <Tabs value={tab} onChange={(v) => v && setTab(v)}>
        <Tabs.List className="portal-tabs-list" mb="md">
          <Tabs.Tab value="incidents" leftSection={<IconAlertTriangle size={14} aria-hidden="true" />}>Incidents</Tabs.Tab>
          <Tabs.Tab value="apps" leftSection={<IconAppWindow size={14} aria-hidden="true" />}>App incidents</Tabs.Tab>
          <Tabs.Tab value="handoff" leftSection={<IconClock size={14} aria-hidden="true" />}>On-call</Tabs.Tab>
        </Tabs.List>

        <Tabs.Panel value="incidents" pt={16}>
          <Stack gap={16}>
            <Paper withBorder w="100%" p={16} radius="lg" bg="var(--bg-surface)">
              <Stack gap={12}>
                <SectionHeader title="Declare manual incident" icon={<IconAlertTriangle size={15} aria-hidden="true" />} />
                <form onSubmit={(e) => void handleCreate(e)}>
                  <Stack gap={10}>
                    <SimpleGrid cols={{ base: 1, sm: 2, md: 3 }} spacing={8} verticalSpacing={8}>
                      <AppTextInput clearable label="Title" description="Short summary of the incident" required value={title} onChange={(e) => setTitle(e.currentTarget.value)} />
                      <AppSelect label="Severity" description="Determines escalation policy" required data={[...INCIDENT_SEVERITIES]} value={severity} onChange={(v) => setSeverity((v as IncidentSeverity) ?? "sev3")} />
                      <AppTextInput clearable label="Service" description="Affected service name" required value={service} onChange={(e) => setService(e.currentTarget.value)} />
                      <AppTextInput clearable label="Cluster" description="Optional cluster identifier" value={cluster} onChange={(e) => setCluster(e.currentTarget.value)} />
                      <AppTextInput clearable label="Environment" description="Optional environment (for example prod)" value={environment} onChange={(e) => setEnvironment(e.currentTarget.value)} />
                      <AppTextInput clearable label="Note" description="Initial context added to the timeline" value={note} onChange={(e) => setNote(e.currentTarget.value)} />
                    </SimpleGrid>
                    <Group justify="flex-end" gap={8} pt={10} style={{ borderTop: "1px solid var(--border-subtle)" }}>
                      <AppButton type="submit" loading={busy}>Declare incident</AppButton>
                    </Group>
                  </Stack>
                </form>
              </Stack>
            </Paper>

            <Paper withBorder w="100%" p={16}>
              <Stack gap={16}>
                <SectionHeader
                  title="Incidents"
                  count={incidents.length}
                  icon={<IconShieldCheck size={15} aria-hidden="true" />}
                  actions={<AppButton intent="secondary" compact leftSection={<IconRefresh size={12} aria-hidden="true" />} onClick={() => void loadIncidents()}>Refresh</AppButton>}
                />
                <Table.ScrollContainer minWidth={780}>
                  <Table>
                    <Table.Thead>
                      <Table.Tr>
                        <Table.Th>ID</Table.Th>
                        <Table.Th>Title</Table.Th>
                        <Table.Th>Service</Table.Th>
                        <Table.Th>Severity</Table.Th>
                        <Table.Th>State</Table.Th>
                        <Table.Th>Opened</Table.Th>
                        <Table.Th ta="right">Version</Table.Th>
                        <Table.Th ta="right">Actions</Table.Th>
                      </Table.Tr>
                    </Table.Thead>
                    <Table.Tbody>
                      {incidents.map((inc) => (
                        <Table.Tr key={inc.incidentId}>
                          <Table.Td><Code>{inc.incidentId}</Code></Table.Td>
                          <Table.Td>{inc.title}</Table.Td>
                          <Table.Td>{inc.service}{inc.environment ? ` (${inc.environment})` : ""}</Table.Td>
                          <Table.Td><Badge size="xs" variant="light" color={SEVERITY_COLOR[inc.severity] ?? "gray"}>{inc.severity}</Badge></Table.Td>
                          <Table.Td><Badge size="xs" variant="dot" color={STATE_COLOR[inc.state] ?? "gray"}>{inc.state}</Badge></Table.Td>
                          <Table.Td className="tabular-nums" style={{ whiteSpace: "nowrap" }}>{formatTimestamp(inc.openedAt)}</Table.Td>
                          <Table.Td ta="right" className="tabular-nums">{inc.version}</Table.Td>
                          <Table.Td ta="right">
                            <Group gap={6} justify="flex-end" wrap="nowrap">
                              <AppButton compact intent="ghost" loading={busy} onClick={() => void inspectIncident(inc.incidentId)}>Details</AppButton>
                              {inc.state !== "resolved" && (
                                <AppButton compact intent="secondary" leftSection={<IconEdit size={12} aria-hidden="true" />} loading={busy} onClick={() => void openEdit(inc)}>Edit</AppButton>
                              )}
                              {(inc.state === "declared" || inc.state === "on_call_paged") && (
                                <AppButton compact intent="secondary" leftSection={<IconCheck size={12} aria-hidden="true" />} loading={busy} onClick={() => void handleAcknowledge(inc)}>Acknowledge</AppButton>
                              )}
                              {inc.state !== "resolved" && (
                                <AppButton
                                  compact
                                  intent="danger"
                                  loading={busy}
                                  confirmTitle="Resolve incident"
                                  confirmMessage={`Confirm recovery for ${inc.incidentId}?`}
                                  confirmLabel="Resolve"
                                  onClick={() => void handleResolve(inc)}
                                >
                                  Resolve
                                </AppButton>
                              )}
                            </Group>
                          </Table.Td>
                        </Table.Tr>
                      ))}
                    </Table.Tbody>
                  </Table>
                </Table.ScrollContainer>
                {!incidents.length && <Alert variant="light" color={THEME_STATUS_COLOR.neutral}>No incidents recorded yet.</Alert>}
                {nextCursor && <AppButton compact intent="secondary" w="fit-content" onClick={() => void loadIncidents(nextCursor)}>Load more</AppButton>}
              </Stack>
            </Paper>

            {selected && (
              <Paper withBorder w="100%" p={16} radius="lg" bg="var(--bg-surface)">
                <Stack gap={16}>
                  <SectionHeader
                    title={`Incident ${selected.incidentId}`}
                    badge={<Badge size="xs" variant="dot" color={STATE_COLOR[selected.state] ?? "gray"}>{selected.state}</Badge>}
                    icon={<IconClock size={15} aria-hidden="true" />}
                    actions={<AppButton compact intent="ghost" onClick={() => setSelected(null)}>Close</AppButton>}
                  />
                  <SimpleGrid cols={{ base: 1, sm: 2, lg: 4 }} spacing={12} verticalSpacing={12}>
                    <Stack gap={2}><Text fz={11} c="var(--text-muted)" tt="uppercase">Title</Text><Text size="sm" fw={500}>{selected.title}</Text></Stack>
                    <Stack gap={2}><Text fz={11} c="var(--text-muted)" tt="uppercase">Service / Environment</Text><Text size="sm">{selected.service}{selected.environment ? ` / ${selected.environment}` : ""}</Text></Stack>
                    <Stack gap={2}><Text fz={11} c="var(--text-muted)" tt="uppercase">Cluster</Text><Text size="sm">{selected.cluster || "—"}</Text></Stack>
                    <Stack gap={2}><Text fz={11} c="var(--text-muted)" tt="uppercase">ETag / Version</Text><Text size="sm" ff="monospace">{selectedEtag || `"${selected.version}"`}</Text></Stack>
                    <Stack gap={2}><Text fz={11} c="var(--text-muted)" tt="uppercase">Source</Text><Text size="sm">{selected.source || "—"}</Text></Stack>
                    <Stack gap={2}><Text fz={11} c="var(--text-muted)" tt="uppercase">Acknowledged by</Text><Text size="sm">{selected.acknowledgedBy || "—"}</Text></Stack>
                    <Stack gap={2}><Text fz={11} c="var(--text-muted)" tt="uppercase">Commander</Text><Text size="sm">{selected.commanderUserId ? personName(people, selected.commanderUserId) : "Unassigned"}</Text></Stack>
                    <Stack gap={2}><Text fz={11} c="var(--text-muted)" tt="uppercase">Last alert</Text><Text size="sm" className="tabular-nums">{formatTimestamp(selected.lastAlertAt)}</Text></Stack>
                    <Stack gap={2}><Text fz={11} c="var(--text-muted)" tt="uppercase">Post-mortem review due</Text><Text size="sm" className="tabular-nums">{formatTimestamp(selected.postMortemReviewDueAt)}</Text></Stack>
                  </SimpleGrid>
                  <Stack gap={8}>
                    <Group justify="space-between">
                      <Text size="sm" fw={600}>Timeline</Text>
                      <AppButton compact intent="secondary" onClick={() => void loadTimeline(selected.incidentId)}>Refresh timeline</AppButton>
                    </Group>
                    <Table.ScrollContainer minWidth={560}>
                      <Table>
                        <Table.Thead>
                          <Table.Tr><Table.Th>Time</Table.Th><Table.Th>Kind</Table.Th><Table.Th>Alert key</Table.Th><Table.Th>Detail</Table.Th></Table.Tr>
                        </Table.Thead>
                        <Table.Tbody>
                          {timeline.map((entry, idx) => (
                            <Table.Tr key={`${entry.occurredAt}-${entry.kind}-${idx}`}>
                              <Table.Td className="tabular-nums" style={{ whiteSpace: "nowrap" }}>{formatTimestamp(entry.occurredAt)}</Table.Td>
                              <Table.Td><Code>{entry.kind}</Code></Table.Td>
                              <Table.Td>{entry.alertKey || "—"}</Table.Td>
                              <Table.Td><Text size="xs" style={{ overflowWrap: "anywhere" }}>{formatDetailMap(entry.detail)}</Text></Table.Td>
                            </Table.Tr>
                          ))}
                        </Table.Tbody>
                      </Table>
                    </Table.ScrollContainer>
                    {!timeline.length && <Alert variant="light" color={THEME_STATUS_COLOR.neutral}>No timeline entries returned.</Alert>}
                    {timelineCursor && <AppButton compact intent="secondary" w="fit-content" onClick={() => void loadTimeline(selected.incidentId, timelineCursor)}>Load more entries</AppButton>}
                  </Stack>
                </Stack>
              </Paper>
            )}
          </Stack>
        </Tabs.Panel>

        <Tabs.Panel value="apps" pt={16}>
          <Paper withBorder w="100%" p={16}>
            <Stack gap={16}>
              <SectionHeader title="Application incidents" count={appIncidents.length} icon={<IconAppWindow size={15} aria-hidden="true" />} />
              <form onSubmit={(e) => { e.preventDefault(); void loadAppIncidents(); }}>
                <Group gap={8} align="flex-end" wrap="wrap">
                  <AppTextInput
                    clearable
                    required
                    w={{ base: "100%", sm: 320 }}
                    label="Application ID"
                    description="Format: app_<26 hex characters>"
                    placeholder="app_0123456789abcdef0123456789"
                    value={appId}
                    onChange={(e) => setAppId(e.currentTarget.value)}
                  />
                  <AppSelect
                    clearable
                    w={{ base: "100%", sm: 200 }}
                    label="Status"
                    placeholder="All statuses"
                    data={[...APP_INCIDENT_STATUSES]}
                    value={appStatus}
                    onChange={(v) => setAppStatus((v as AppIncidentStatus) || null)}
                  />
                  <AppButton type="submit" loading={busy} disabled={!appId.trim()}>Load incidents</AppButton>
                </Group>
              </form>
              <Table.ScrollContainer minWidth={680}>
                <Table>
                  <Table.Thead>
                    <Table.Tr>
                      <Table.Th>ID</Table.Th>
                      <Table.Th>Title</Table.Th>
                      <Table.Th>Environment</Table.Th>
                      <Table.Th>Severity</Table.Th>
                      <Table.Th>Status</Table.Th>
                      <Table.Th>Opened</Table.Th>
                    </Table.Tr>
                  </Table.Thead>
                  <Table.Tbody>
                    {appIncidents.map((item) => (
                      <Table.Tr key={item.id}>
                        <Table.Td><Code>{item.id}</Code></Table.Td>
                        <Table.Td>{item.title}</Table.Td>
                        <Table.Td>{item.environment || "—"}</Table.Td>
                        <Table.Td><Badge size="xs" variant="light" color={SEVERITY_COLOR[item.severity] ?? "gray"}>{item.severity}</Badge></Table.Td>
                        <Table.Td><Badge size="xs" variant="dot" color={STATE_COLOR[item.status] ?? "gray"}>{item.status}</Badge></Table.Td>
                        <Table.Td className="tabular-nums" style={{ whiteSpace: "nowrap" }}>{formatTimestamp(item.openedAt)}</Table.Td>
                      </Table.Tr>
                    ))}
                  </Table.Tbody>
                </Table>
              </Table.ScrollContainer>
              {appLoaded && !appIncidents.length && <Alert variant="light" color={THEME_STATUS_COLOR.neutral}>No incidents found for this application.</Alert>}
              {appCursor && <AppButton compact intent="secondary" w="fit-content" onClick={() => void loadAppIncidents(appCursor)}>Load more</AppButton>}
            </Stack>
          </Paper>
        </Tabs.Panel>

        <Tabs.Panel value="handoff" pt={16}>
          {tab === "handoff" && (
            <Stack gap={16}>
              <OncallSchedulePanel token={token} baseUrl={baseUrl} />
              <OncallHandoffPanel api={api} token={token} />
            </Stack>
          )}
        </Tabs.Panel>
      </Tabs>

      <Modal opened={editing !== null} onClose={() => setEditing(null)} title={editing ? `Edit incident ${editing.incidentId}` : "Edit incident"}>
        <form onSubmit={(e) => void handlePatch(e)}>
          <Stack gap={12}>
            <AppTextInput label="Title" required value={editTitle} onChange={(e) => setEditTitle(e.currentTarget.value)} />
            <AppSelect label="Severity" required data={[...INCIDENT_SEVERITIES]} value={editSeverity} onChange={(v) => setEditSeverity((v as IncidentSeverity) ?? "sev3")} />
            <AppSelect clearable label="Status transition (optional)" placeholder="Keep current state" data={[...INCIDENT_PATCH_STATUSES]} value={editStatus} onChange={(v) => setEditStatus((v as IncidentPatchStatus) || null)} />
            <PeoplePicker token={token} label="Commander (optional)" clearable value={editCommander} onChange={setEditCommander} />
            <AppTextarea label="Note (optional)" description="Appended to the incident timeline" value={editNote} onChange={(e) => setEditNote(e.currentTarget.value)} />
            <Group justify="flex-end" gap={8}>
              <AppButton intent="secondary" onClick={() => setEditing(null)}>Cancel</AppButton>
              <AppButton type="submit" loading={busy}>Save changes</AppButton>
            </Group>
          </Stack>
        </form>
      </Modal>
    </Stack>
  );
}
