"use client";

import React, { useEffect, useMemo, useState } from "react";
import { Badge, Group, Paper, SimpleGrid, Stack, Tabs, Text } from "@mantine/core";
import { UI_SPACE } from "../../../shared/theme/theme";
import { newIdempotencyKey } from "../../../shared/utils.keys";
import { AppButton } from "../../../shared/ui/action-button";
import { AppSelect, AppTextInput } from "../../../shared/ui/inputs";
import { LabelWithHint } from "../../../shared/ui/info-hint";
import { NoticeAlert, type NoticeLike } from "../../../shared/ui/problem-alert";
import { SelfServiceProvisioningHttpAdapter } from "../../self-service-provisioning/adapter/self-service-provisioning.adapter";
import { ClusterManagementHttpAdapter } from "../adapter/cluster-management.adapter";
import type { ClusterResult } from "../adapter/cluster-overview.adapter";
import { CLUSTER_DEFAULT_ID, MANAGE_COLUMNS as C, MANAGE_TABS, MANAGE_TEXT as T } from "../constants/cluster-management.constants";
import { DESCRIPTIONS, SECTIONS, TEXT, type DescriptionKey, type TabId } from "../constants/cluster-overview.constants";
import { clusterRecordRow, doneNotice, fromResult, itemsOf, noticeOf, type RegisteredClusterRow } from "../controller/cluster-management.helpers";
import { formatBytes, formatMillicores, labelsText } from "../controller/cluster-overview.helpers";
import {
  WORKLOAD_MANAGED_KINDS, type AmountsWire, type ClaimWire, type ClusterWire, type ConfigMapWire, type EndpointsWire, type EventWire, type IngressWire, type ListPageWire,
  type NamespaceIsolationWire, type NamespaceWire, type NamespacedRef, type NetworkPolicyWire, type NodeAggregateWire, type NodeWire, type PodRef, type PodWire,
  type SecretMetaWire, type ServiceWire, type StorageClassWire, type VolumeWire, type WorkloadRef, type WorkloadWire
} from "../models/cluster-management.model";
import {
  CreateClaimDialog, CreateConfigMapDialog, CreateNamespaceDialog, CreateServiceDialog, CreateWorkloadDialog, DrainDialog, EditClusterDialog, EditConfigMapDialog, EditNamespaceDialog,
  EditServiceDialog, EditWorkloadDialog, ExecDialog, LogsDialog, RegisterClusterDialog, RollbackDialog, ScaleDialog, SecretDialog, ViewerDialog, type ViewerSpec
} from "./cluster-management.forms";
import { DataTable, ResourceSection, StatusBadge, useResource, type Column } from "./cluster-overview.resource";

interface Common { api: ClusterManagementHttpAdapter; namespace: string | null; namespaces: readonly string[]; viewer: (v: ViewerSpec) => void }
export interface RowAction { label: string; run: () => void; danger?: boolean; confirm?: string }

export const join = (v?: readonly string[]) => (v && v.length ? v.join(", ") : T.none);
export const yesNo = (v: boolean) => (v ? TEXT.yes : TEXT.no);
const amounts = (a: AmountsWire) => `${formatMillicores(a.cpuMillis)}, ${formatBytes(a.memoryBytes)}, ${a.pods} pods`;
const ref = (r: { namespace: string; name: string }): NamespacedRef => ({ namespace: r.namespace, name: r.name });
const nsKey = (r: { namespace: string; name: string }) => `${r.namespace}/${r.name}`;
export const nameCell = (r: { name: string; namespace?: string }) => <><Text size="sm" fw={600}>{r.name}</Text>{r.namespace && <Text size="xs" c="dimmed">{r.namespace}</Text>}</>;
export const status = (s: string) => (s ? <StatusBadge status={s} /> : T.none);

/** Runs a write, shows its problem or the done notice (both with the trace, request and correlation ids) above the list, and reloads the list on success. */
export function useActions(reload: () => void) {
  const [notice, setNotice] = useState<NoticeLike | null>(null);
  const run = async (fn: (key: string) => Promise<ClusterResult<unknown>>) => {
    const res = await fn(newIdempotencyKey());
    setNotice(res.ok ? doneNotice(res) : noticeOf(res));
    if (res.ok) reload();
  };
  return { run, banner: notice && <NoticeAlert notice={notice} /> };
}

export function RowActions({ items }: { items: RowAction[] }) {
  return (
    <Group gap={4} justify="flex-end" wrap="wrap">
      {items.map((a) => (
        <AppButton key={a.label} compact intent={a.danger ? "danger" : "secondary"} confirmMessage={a.confirm} confirmLabel={a.label} onClick={a.run}>{a.label}</AppButton>
      ))}
    </Group>
  );
}

/** One list endpoint as a section with typed columns and row actions. `hasMore` and `nextCursor` (meta.page) drive the shared Load more. */
export function ListPanel<R extends object, X extends object = object>({ title, hint, load, loadKey, rowKey, columns, header, actionsFor, banner, after }: {
  title: string; hint: DescriptionKey; load: (cursor?: string) => Promise<ClusterResult<ListPageWire<R> & X>>; loadKey: string; rowKey: (r: R) => string; columns: Column<R>[];
  header?: () => React.ReactNode; actionsFor?: (r: R) => RowAction[]; banner?: React.ReactNode; after?: (d: ListPageWire<R> & X) => React.ReactNode;
}) {
  const resource = useResource(load, false, loadKey);
  return (
    <ResourceSection title={title} hint={hint} resource={resource} rowsOf={(d) => itemsOf(d).length} actions={header?.()}>
      {(d) => (
        <Stack gap={8}>
          {banner}
          <DataTable caption={title} rows={itemsOf(d)} rowKey={rowKey} columns={[...columns, ...(actionsFor ? [{ header: C.actions, align: "right" as const, cell: (r: R) => <RowActions items={actionsFor(r)} /> }] : [])]} />
          {after?.(d)}
        </Stack>
      )}
    </ResourceSection>
  );
}

const view = (c: Common, title: string, hint: DescriptionKey, load: () => Promise<ClusterResult<unknown>>): RowAction => ({ label: title, run: () => c.viewer({ title, hint: DESCRIPTIONS[hint], load }) });
const create = (label: string, open: () => void) => <AppButton compact onClick={open}>{label}</AppButton>;

/** GET and POST /api/v1/clusters, through the existing self-service adapter. */
function RegisteredPanel({ baseUrl, token, onManage, refreshVersion = 0 }: { baseUrl: string; token: string; onManage: (id: string) => void; refreshVersion?: number }) {
  const ssp = useMemo(() => new SelfServiceProvisioningHttpAdapter(baseUrl), [baseUrl]);
  const [key, setKey] = useState(0);
  const [registering, setRegistering] = useState(false);
  const load = async (cursor?: string): Promise<ClusterResult<ListPageWire<RegisteredClusterRow>>> =>
    fromResult(await ssp.listClustersPage(token, cursor), (p) => ({ items: p.items.map(clusterRecordRow), truncated: false, partial: false, hasMore: p.hasMore, nextCursor: p.nextCursor }));
  return (
    <>
      <ListPanel<RegisteredClusterRow> title={SECTIONS.registered} hint="registered" load={load} loadKey={`reg|${key}|${refreshVersion}`} rowKey={(r) => r.name} header={() => create(T.registerCluster, () => setRegistering(true))}
        columns={[
          { header: C.name, cell: (r) => nameCell({ name: r.name }) }, { header: C.status, cell: (r) => status(r.status) }, { header: C.location, cell: (r) => r.location },
          { header: C.project, cell: (r) => r.projectId }, { header: C.channel, cell: (r) => r.releaseChannel }, { header: C.drift, align: "right", cell: (r) => String(r.driftCount) }, { header: C.version, align: "right", cell: (r) => String(r.version) }
        ]}
        actionsFor={(r) => [{ label: T.manage, run: () => onManage(r.name) }]} />
      <RegisterClusterDialog ssp={ssp} token={token} opened={registering} onClose={() => setRegistering(false)} onDone={() => setKey((k) => k + 1)} />
    </>
  );
}

const eventColumns: Column<EventWire>[] = [
  { header: C.namespace, cell: (e) => e.namespace || T.none }, { header: C.type, cell: (e) => status(e.type) }, { header: C.reason, cell: (e) => e.reason },
  { header: C.message, cell: (e) => <Text size="xs">{e.message}</Text> }, { header: C.object, cell: (e) => `${e.objectKind}/${e.objectName}` }, { header: C.count, align: "right", cell: (e) => String(e.count) }, { header: C.lastSeen, cell: (e) => e.lastSeen }
];

const detailValue = (value: string | number | undefined | null): string => {
  if (value === undefined || value === null) return TEXT.emptyValue;
  const trimmed = String(value).trim();
  return trimmed || TEXT.emptyValue;
};

const detailMapValue = (entriesMap: Record<string, string> | undefined): string => {
  const entries = Object.entries(entriesMap ?? {});
  return entries.length ? entries.map(([k, v]) => `${k}=${v}`).join(", ") : TEXT.emptyValue;
};

/** Structured cluster record card with consistent label/value grid and empty-value fallbacks. */
export function ClusterRecordCard({ cluster, banner }: { cluster: ClusterWire; banner?: React.ReactNode }) {
  const displayName = detailValue(cluster.displayName || cluster.name);
  const fields = [
    { label: T.fieldDisplayName, value: displayName },
    { label: TEXT.serverVersion, value: detailValue(cluster.serverVersion) },
    { label: TEXT.platform, value: detailValue(cluster.platform) },
    { label: TEXT.provider, value: detailValue(cluster.provider) },
    { label: C.environment, value: detailValue(cluster.environment) },
    { label: C.location, value: detailValue(cluster.location) },
    { label: C.version, value: detailValue(cluster.version) },
    { label: C.created, value: detailValue(cluster.createdAt) }
  ];
  const mapFields = [
    { label: C.labels, value: detailMapValue(cluster.labels) },
    { label: C.annotations, value: detailMapValue(cluster.annotations) }
  ];
  return (
    <Stack gap={UI_SPACE.lg}>
      {banner}
      <Paper withBorder p={UI_SPACE.lg} bg="var(--bg-surface)">
        <Stack gap={UI_SPACE.lg}>
          <Group justify="space-between" align="center" wrap="wrap" gap={UI_SPACE.sm}>
            <Text size="lg" fw={600}>{displayName}</Text>
            <Group gap={UI_SPACE.sm} wrap="wrap">
              <StatusBadge status={cluster.reachable ? "healthy" : "unreachable"} label={cluster.reachable ? TEXT.reachable : TEXT.notReachable} />
              {cluster.status ? (
                <StatusBadge status={cluster.status} label={`${C.status}: ${cluster.status}`} />
              ) : (
                <Badge size="sm" variant="light" color="gray">{`${C.status}: ${TEXT.emptyValue}`}</Badge>
              )}
            </Group>
          </Group>
          {cluster.description && <Text size="sm" c="dimmed">{cluster.description}</Text>}
          <SimpleGrid cols={{ base: 1, sm: 2, lg: 4 }} spacing={UI_SPACE.lg} verticalSpacing={UI_SPACE.lg}>
            {fields.map((field) => (
              <Stack gap={2} key={field.label}>
                <Text size="xs" c="dimmed" fw={500} tt="uppercase" style={{ letterSpacing: "0.04em" }}>{field.label}</Text>
                <Text size="sm" fw={500} className="tabular-nums">{field.value}</Text>
              </Stack>
            ))}
          </SimpleGrid>
          <SimpleGrid cols={{ base: 1, sm: 2 }} spacing={UI_SPACE.lg} verticalSpacing={UI_SPACE.lg}>
            {mapFields.map((field) => (
              <Stack gap={2} key={field.label}>
                <Text size="xs" c="dimmed" fw={500} tt="uppercase" style={{ letterSpacing: "0.04em" }}>{field.label}</Text>
                <Text size="sm" style={{ overflowWrap: "anywhere" }}>{field.value}</Text>
              </Stack>
            ))}
          </SimpleGrid>
        </Stack>
      </Paper>
    </Stack>
  );
}

function ClusterPanel({ api, viewer, namespace }: Common) {
  const [etag, setEtag] = useState<string | undefined>();
  // The ETag header of this read is what the contract requires as If-Match on the edit.
  const detail = useResource<ClusterWire>(async () => { const res = await api.detail(); if (res.ok) setEtag(res.etag); return res; }, false, "detail");
  const [editing, setEditing] = useState(false);
  const act = useActions(detail.reload);
  const links: RowAction[] = [
    { label: T.health, run: () => viewer({ title: T.health, hint: DESCRIPTIONS.health, load: () => api.health() }) },
    { label: T.version, run: () => viewer({ title: T.version, hint: DESCRIPTIONS.clusterDetail, load: () => api.version() }) },
    { label: T.network, run: () => viewer({ title: T.network, hint: DESCRIPTIONS.clusterNetwork, load: () => api.network() }) },
    { label: SECTIONS.capabilities, run: () => viewer({ title: SECTIONS.capabilities, hint: DESCRIPTIONS.capabilities, load: () => api.capabilities() }) },
    { label: T.editCluster, run: () => setEditing(true) },
    { label: T.connect, run: () => void act.run((k) => api.connect(k)) },
    { label: T.refreshInventory, run: () => void act.run((k) => api.refresh(k)) },
    { label: T.unregister, danger: true, confirm: T.unregisterConfirm, run: () => void act.run(() => api.unregister(etag)) }
  ];
  return (
    <Stack gap={16}>
      <ResourceSection title={SECTIONS.clusterDetail} hint="clusterDetail" resource={detail} actions={<RowActions items={links} />}>
        {(d) => <ClusterRecordCard cluster={d} banner={act.banner} />}
      </ResourceSection>
      <ListPanel<EventWire> title={SECTIONS.events} hint="events" load={(cur) => api.events({ namespace }, cur)} loadKey={`events|${namespace}`} rowKey={(e) => `${e.namespace}|${e.objectName}|${e.reason}|${e.lastSeen}`} columns={eventColumns} />
      <EditClusterDialog api={api} opened={editing} current={detail.data} etag={etag} onClose={() => setEditing(false)} onDone={detail.reload} />
    </Stack>
  );
}

function NodesPanel(c: Common) {
  const { api } = c;
  const [key, setKey] = useState(0);
  const act = useActions(() => setKey((k) => k + 1));
  const [draining, setDraining] = useState<string | null>(null);
  // The contract answers with a node page or the aggregate; the aggregate shows as a summary above an empty table.
  const load = async (cur?: string): Promise<ClusterResult<ListPageWire<NodeWire> & { aggregate?: NodeAggregateWire }>> => {
    const res = await api.nodes(cur);
    if (!res.ok) return res;
    const d = res.data;
    return "items" in d ? { ...res, data: d } : { ...res, data: { items: [], truncated: d.truncated, partial: d.partial, aggregate: d } };
  };
  return (
    <>
      <ListPanel<NodeWire, { aggregate?: NodeAggregateWire }> title={SECTIONS.nodes} hint="nodes" load={load} loadKey={`nodes|${key}`} rowKey={(n) => n.name} banner={act.banner}
        after={(d) => d.aggregate && (
          <SimpleGrid cols={{ base: 1, sm: 3 }} spacing={UI_SPACE.sm} verticalSpacing={UI_SPACE.sm}>
            <Paper withBorder p={UI_SPACE.lg} bg="var(--bg-surface-elevated)">
              <Stack gap={4}>
                <Text size="xs" c="dimmed" fw={500} tt="uppercase" style={{ letterSpacing: "0.04em" }}>{TEXT.nodesReady}</Text>
                <Text size="lg" fw={600} c={d.aggregate.nodesReady > 0 ? "green" : undefined} className="tabular-nums">{d.aggregate.nodesReady}</Text>
              </Stack>
            </Paper>
            <Paper withBorder p={UI_SPACE.lg} bg="var(--bg-surface-elevated)">
              <Stack gap={4}>
                <Text size="xs" c="dimmed" fw={500} tt="uppercase" style={{ letterSpacing: "0.04em" }}>{TEXT.nodesNotReady}</Text>
                <Text size="lg" fw={600} c={d.aggregate.nodesNotReady > 0 ? "red" : undefined} className="tabular-nums">{d.aggregate.nodesNotReady}</Text>
              </Stack>
            </Paper>
            <Paper withBorder p={UI_SPACE.lg} bg="var(--bg-surface-elevated)">
              <Stack gap={4}>
                <Text size="xs" c="dimmed" fw={500} tt="uppercase" style={{ letterSpacing: "0.04em" }}>{C.allocatable}</Text>
                <Text size="sm" fw={600} className="tabular-nums">{amounts(d.aggregate.allocatable)}</Text>
              </Stack>
            </Paper>
          </SimpleGrid>
        )}
        columns={[
          { header: C.name, cell: (n) => <><Text size="sm" fw={600}>{n.name}</Text><Text size="xs" c="dimmed">{join(n.roles)}</Text></> },
          { header: C.ready, cell: (n) => <StatusBadge status={n.ready ? "healthy" : "unreachable"} label={n.ready ? TEXT.ready : TEXT.notReady} /> },
          { header: C.schedulable, cell: (n) => yesNo(n.schedulable) }, { header: C.kubelet, cell: (n) => n.kubeletVersion }, { header: C.zone, cell: (n) => n.zone || T.none },
          { header: C.capacity, cell: (n) => amounts(n.capacity) }, { header: C.allocatable, cell: (n) => amounts(n.allocatable) }
        ]}
        actionsFor={(n) => [
          view(c, T.details, "nodes", () => api.node(n.name)), view(c, T.nodePods, "pods", () => api.nodePods(n.name)), view(c, T.nodeMetrics, "nodes", () => api.nodeMetrics(n.name)), view(c, T.nodeEvents, "events", () => api.nodeEvents(n.name)),
          { label: T.cordon, confirm: T.cordonConfirm, run: () => void act.run((k) => api.cordon(n.name, k)) },
          { label: T.uncordon, run: () => void act.run((k) => api.uncordon(n.name, k)) },
          { label: T.drain, danger: true, run: () => setDraining(n.name) }
        ]} />
      <DrainDialog opened={draining !== null} onClose={() => setDraining(null)} onDone={() => setKey((k) => k + 1)} submit={(body, k) => api.drain(draining ?? "", body, k)} />
    </>
  );
}

function NamespacesPanel(c: Common) {
  const { api } = c;
  const [key, setKey] = useState(0);
  const bump = () => setKey((k) => k + 1);
  const act = useActions(bump);
  const [creating, setCreating] = useState(false);
  const [editing, setEditing] = useState<string | null>(null);
  return (
    <>
      <ListPanel<NamespaceWire> title={SECTIONS.namespaces} hint="namespaces" load={(cur) => api.namespaces(cur)} loadKey={`ns|${key}`} rowKey={(n) => n.name} banner={act.banner}
        header={() => create(T.createNamespace, () => setCreating(true))}
        columns={[
          { header: C.name, cell: (n) => nameCell(n) }, { header: C.status, cell: (n) => status(n.status) }, { header: C.labels, cell: (n) => <Text size="xs">{labelsText(n.labels)}</Text> },
          { header: T.quotas, cell: (n) => (n.quotas.length ? <Group gap={4} wrap="wrap">{n.quotas.map((q) => <Badge key={`${q.name}/${q.resource}`} size="xs" variant="light" color="gray" className="tabular-nums">{q.resource}: {q.used}/{q.hard}</Badge>)}</Group> : TEXT.noQuota) }, { header: C.created, cell: (n) => n.createdAt }
        ]}
        actionsFor={(n) => [
          view(c, T.details, "namespaces", () => api.namespace(n.name)), view(c, T.quotas, "quota", () => api.namespaceQuotas(n.name)), view(c, T.limits, "quota", () => api.namespaceLimits(n.name)), view(c, T.events, "events", () => api.namespaceEvents(n.name)),
          { label: T.editLabels, run: () => setEditing(n.name) },
          { label: T.deleteLabel, danger: true, confirm: T.deleteNamespaceConfirm, run: () => void act.run(() => api.deleteNamespace(n.name)) }
        ]} />
      <CreateNamespaceDialog api={api} opened={creating} onClose={() => setCreating(false)} onDone={bump} />
      <EditNamespaceDialog opened={editing !== null} title={T.editLabels} onClose={() => setEditing(null)} onDone={bump} submit={(body, k) => api.updateNamespace(editing ?? "", body, k)} />
    </>
  );
}

function WorkloadsPanel(c: Common) {
  const { api, namespace, namespaces } = c;
  const [key, setKey] = useState(0);
  const bump = () => setKey((k) => k + 1);
  const act = useActions(bump);
  const [kind, setKind] = useState<string | null>(null);
  const [creating, setCreating] = useState(false);
  const [editing, setEditing] = useState<WorkloadWire | null>(null);
  const [scaling, setScaling] = useState<WorkloadWire | null>(null);
  const [rolling, setRolling] = useState<WorkloadRef | null>(null);
  return (
    <>
      <ListPanel<WorkloadWire> title={SECTIONS.workloads} hint="workloads" load={(cur) => api.workloads({ namespace, kind }, cur)} loadKey={`wl|${namespace}|${kind}|${key}`} rowKey={(w) => `${w.kind}/${nsKey(w)}`} banner={act.banner}
        header={() => (
          <>
            <AppSelect aria-label={T.fieldKind} placeholder={T.fieldKind} clearable w={{ base: "100%", sm: 160 }} data={[...WORKLOAD_MANAGED_KINDS]} value={kind} onChange={setKind} />
            {create(T.createWorkload, () => setCreating(true))}
          </>
        )}
        columns={[
          { header: C.name, cell: (w) => nameCell(w) }, { header: C.kind, cell: (w) => w.kind }, { header: C.desired, cell: (w) => (w.kind === "CronJob" ? `${w.ready} ${TEXT.activeJobs}` : `${w.ready}/${w.desired}`) },
          { header: C.images, cell: (w) => join(w.images) }, { header: C.created, cell: (w) => w.createdAt }
        ]}
        actionsFor={(w) => {
          const r: WorkloadRef = { kind: w.kind, namespace: w.namespace, name: w.name };
          return [
            view(c, T.details, "workloads", () => api.workload(r)), view(c, T.status, "workloads", () => api.workloadStatus(r)), view(c, T.history, "history", () => api.workloadHistory(r)),
            { label: T.scale, run: () => setScaling(w) }, { label: T.editWorkload, run: () => setEditing(w) },
            { label: T.restart, confirm: T.restartConfirm, run: () => void act.run((k) => api.restartWorkload(r, k)) },
            { label: T.rollback, run: () => setRolling(r) },
            { label: T.deleteLabel, danger: true, confirm: T.deleteConfirm, run: () => void act.run(() => api.deleteWorkload(r)) }
          ];
        }} />
      <CreateWorkloadDialog api={api} opened={creating} namespaces={namespaces} defaultNamespace={namespace} onClose={() => setCreating(false)} onDone={bump} />
      <EditWorkloadDialog current={editing} opened={editing !== null} onClose={() => setEditing(null)} onDone={bump} submit={(body, k) => api.updateWorkload(editing as WorkloadRef, body, k)} />
      <RollbackDialog opened={rolling !== null} onClose={() => setRolling(null)} onDone={bump} submit={(body, k) => api.rollbackWorkload(rolling as WorkloadRef, body, k)} />
      <ScaleDialog current={scaling?.desired} opened={scaling !== null} onClose={() => setScaling(null)} onDone={bump} submit={(replicas, k) => api.scaleWorkload(scaling as WorkloadRef, { replicas }, k)} />
    </>
  );
}

function PodsPanel(c: Common) {
  const { api, namespace } = c;
  const [key, setKey] = useState(0);
  const act = useActions(() => setKey((k) => k + 1));
  const [phase, setPhase] = useState("");
  const [node, setNode] = useState("");
  const [logs, setLogs] = useState<PodRef | null>(null);
  const [exec, setExec] = useState<PodRef | null>(null);
  return (
    <>
      <ListPanel<PodWire> title={SECTIONS.pods} hint="pods" load={(cur) => api.pods({ namespace, phase: phase.trim(), node: node.trim() }, cur)} loadKey={`pods|${namespace}|${phase}|${node}|${key}`} rowKey={nsKey} banner={act.banner}
        header={() => (
          <>
            <AppTextInput aria-label={T.phaseFilter} placeholder={T.phaseFilter} w={{ base: "100%", sm: 160 }} value={phase} onChange={(e) => setPhase(e.currentTarget.value)} />
            <AppTextInput aria-label={T.nodeFilter} placeholder={T.nodeFilter} w={{ base: "100%", sm: 200 }} value={node} onChange={(e) => setNode(e.currentTarget.value)} />
          </>
        )}
        columns={[
          { header: C.name, cell: (p) => nameCell(p) }, { header: C.phase, cell: (p) => status(p.phase) }, { header: C.ready, cell: (p) => yesNo(p.ready) }, { header: C.node, cell: (p) => p.node || T.none },
          { header: C.restarts, align: "right", cell: (p) => String(p.restarts) }, { header: C.owner, cell: (p) => p.owner || T.none }, { header: C.images, cell: (p) => join(p.images) }
        ]}
        actionsFor={(p) => {
          const r: PodRef = { namespace: p.namespace, podName: p.name };
          return [
            view(c, T.details, "pods", () => api.pod(r)), view(c, T.containers, "pods", () => api.podContainers(r)), { label: T.logs, run: () => setLogs(r) },
            view(c, T.events, "events", () => api.podEvents(r)), view(c, T.metrics, "podMetrics", () => api.podMetrics(r)),
            { label: T.exec, run: () => setExec(r) },
            { label: T.deletePod, danger: true, confirm: T.deletePodConfirm, run: () => void act.run((k) => api.deletePod(r, k)) }
          ];
        }} />
      <LogsDialog api={api} pod={logs} onClose={() => setLogs(null)} />
      <ExecDialog api={api} pod={exec} onClose={() => setExec(null)} />
    </>
  );
}

function ServicesPanel(c: Common) {
  const { api, namespace, namespaces } = c;
  const [key, setKey] = useState(0);
  const bump = () => setKey((k) => k + 1);
  const act = useActions(bump);
  const [creating, setCreating] = useState(false);
  const [editing, setEditing] = useState<NamespacedRef | null>(null);
  return (
    <>
      <ListPanel<ServiceWire> title={SECTIONS.services} hint="services" load={(cur) => api.services({ namespace }, cur)} loadKey={`svc|${namespace}|${key}`} rowKey={nsKey} banner={act.banner}
        header={() => create(T.createService, () => setCreating(true))}
        columns={[
          { header: C.name, cell: (s) => nameCell(s) }, { header: C.type, cell: (s) => s.type }, { header: C.clusterIp, cell: (s) => s.clusterIp || T.none },
          { header: C.ports, cell: (s) => (s.ports.length ? s.ports.map((p) => `${p.port}:${p.targetPort}/${p.protocol}`).join(", ") : T.none) },
          { header: C.endpoints, cell: (s) => `${s.endpointsReady} / ${s.endpointsNotReady}` }, { header: C.selector, cell: (s) => <Text size="xs">{labelsText(s.selector)}</Text> }, { header: C.dns, cell: (s) => s.dnsName }
        ]}
        actionsFor={(s) => [
          view(c, T.details, "services", () => api.service(ref(s))), { label: T.editService, run: () => setEditing(ref(s)) },
          { label: T.deleteLabel, danger: true, confirm: T.deleteConfirm, run: () => void act.run(() => api.deleteService(ref(s))) }
        ]} />
      <CreateServiceDialog api={api} opened={creating} namespaces={namespaces} defaultNamespace={namespace} onClose={() => setCreating(false)} onDone={bump} />
      <EditServiceDialog opened={editing !== null} onClose={() => setEditing(null)} onDone={bump} submit={(body, k) => api.updateService(editing as NamespacedRef, body, k)} />
    </>
  );
}

function IngressesPanel(c: Common) {
  const { api, namespace } = c;
  return (
    <ListPanel<IngressWire> title={SECTIONS.ingresses} hint="ingresses" load={(cur) => api.ingresses({ namespace }, cur)} loadKey={`ing|${namespace}`} rowKey={nsKey}
      columns={[
        { header: C.name, cell: (i) => nameCell(i) }, { header: C.class, cell: (i) => i.class || T.none },
        { header: C.hosts, cell: (i) => (i.rules.length ? i.rules.map((r) => `${r.host}${r.path} -> ${r.service}:${r.port}`).join(", ") : T.none) },
        { header: C.tls, cell: (i) => join(i.tls.map((t) => t.secretName)) }, { header: C.urls, cell: (i) => join(i.urls) }
      ]}
      actionsFor={(i) => [view(c, T.details, "ingresses", () => api.ingress(ref(i)))]} />
  );
}

/** The policies endpoint answers with the NetworkPolicyReport, not a page: policies plus per-namespace isolation. */
function PoliciesPanel({ api, namespace }: Common) {
  const load = async (): Promise<ClusterResult<ListPageWire<NetworkPolicyWire> & { namespaces: NamespaceIsolationWire[] }>> => {
    const res = await api.networkPolicies({ namespace });
    return res.ok ? { ...res, data: { items: res.data.policies, truncated: false, partial: false, namespaces: res.data.namespaces } } : res;
  };
  const isolation: Column<NamespaceIsolationWire>[] = [
    { header: C.namespace, cell: (n) => n.namespace }, { header: C.defaultDeny, cell: (n) => `${yesNo(n.defaultDenyIngress)} / ${yesNo(n.defaultDenyEgress)}` }
  ];
  return (
    <ListPanel<NetworkPolicyWire, { namespaces: NamespaceIsolationWire[] }> title={SECTIONS.policies} hint="policies" load={load} loadKey={`pol|${namespace}`} rowKey={nsKey}
      columns={[
        { header: C.name, cell: (p) => nameCell(p) }, { header: C.policyTypes, cell: (p) => join(p.policyTypes) }, { header: C.selector, cell: (p) => (p.selectsAllPods ? TEXT.allPods : <Text size="xs">{labelsText(p.podSelector)}</Text>) },
        { header: C.rules, cell: (p) => `${p.ingressRules} / ${p.egressRules}` }
      ]}
      after={(d) => <DataTable caption={C.defaultDeny} rows={d.namespaces} rowKey={(n) => n.namespace} columns={isolation} />} />
  );
}

function EndpointsPanel({ api, namespace }: Common) {
  const [service, setService] = useState("");
  return (
    <ListPanel<EndpointsWire> title={SECTIONS.endpointsList} hint="endpointsList" load={(cur) => api.endpoints({ namespace, service: service.trim() }, cur)} loadKey={`ep|${namespace}|${service}`} rowKey={nsKey}
      header={() => <AppTextInput aria-label={T.serviceFilter} placeholder={T.serviceFilter} w={{ base: "100%", sm: 200 }} value={service} onChange={(e) => setService(e.currentTarget.value)} />}
      columns={[
        { header: C.name, cell: (e) => nameCell(e) }, { header: C.service, cell: (e) => e.serviceName }, { header: C.readyAddresses, cell: (e) => join(e.readyAddresses) },
        { header: C.notReadyAddresses, cell: (e) => join(e.notReadyAddresses) }, { header: C.ports, cell: (e) => (e.ports.length ? e.ports.map((p) => `${p.port}/${p.protocol}`).join(", ") : T.none) }
      ]} />
  );
}

function StoragePanel(c: Common) {
  const { api, namespace, namespaces } = c;
  const [key, setKey] = useState(0);
  const bump = () => setKey((k) => k + 1);
  const act = useActions(bump);
  const [creating, setCreating] = useState(false);
  return (
    <Stack gap={16}>
      <ListPanel<StorageClassWire> title={SECTIONS.classes} hint="classes" load={(cur) => api.storageClasses(cur)} loadKey="sc" rowKey={(s) => s.name}
        columns={[
          { header: C.name, cell: (s) => nameCell(s) }, { header: C.provisioner, cell: (s) => s.provisioner }, { header: C.reclaim, cell: (s) => s.reclaimPolicy }, { header: C.binding, cell: (s) => s.volumeBindingMode },
          { header: C.expansion, cell: (s) => yesNo(s.allowVolumeExpansion) }, { header: C.isDefault, cell: (s) => yesNo(s.isDefault) }
        ]} />
      <ListPanel<VolumeWire> title={SECTIONS.volumes} hint="volumes" load={(cur) => api.persistentVolumes({ namespace }, cur)} loadKey={`pv|${namespace}`} rowKey={(v) => v.name}
        columns={[
          { header: C.name, cell: (v) => nameCell(v) }, { header: C.phase, cell: (v) => status(v.phase) }, { header: C.capacity, cell: (v) => v.capacity }, { header: C.accessModes, cell: (v) => join(v.accessModes) },
          { header: C.reclaim, cell: (v) => v.reclaimPolicy }, { header: C.claim, cell: (v) => (v.claimName ? `${v.claimNamespace}/${v.claimName}` : T.none) }, { header: C.storageClass, cell: (v) => v.storageClass || T.none }
        ]} />
      <ListPanel<ClaimWire> title={SECTIONS.claims} hint="claims" load={(cur) => api.claims({ namespace }, cur)} loadKey={`pvc|${namespace}|${key}`} rowKey={nsKey} banner={act.banner}
        header={() => create(T.createClaim, () => setCreating(true))}
        columns={[
          { header: C.name, cell: (p) => nameCell(p) }, { header: C.phase, cell: (p) => status(p.phase) }, { header: C.requested, cell: (p) => `${p.requested}${p.capacity ? ` / ${p.capacity}` : ""}` },
          { header: C.accessModes, cell: (p) => join(p.accessModes) }, { header: C.storageClass, cell: (p) => p.storageClass || T.none }, { header: C.usedBy, cell: (p) => join(p.usedByPods) }
        ]}
        actionsFor={(p) => [view(c, T.details, "claims", () => api.claim(ref(p))), { label: T.deleteLabel, danger: true, confirm: T.deleteConfirm, run: () => void act.run(() => api.deleteClaim(ref(p))) }]} />
      <CreateClaimDialog api={api} opened={creating} namespaces={namespaces} defaultNamespace={namespace} onClose={() => setCreating(false)} onDone={bump} />
    </Stack>
  );
}

function ConfigMapsPanel(c: Common) {
  const { api, namespace, namespaces } = c;
  const [key, setKey] = useState(0);
  const bump = () => setKey((k) => k + 1);
  const act = useActions(bump);
  const [creating, setCreating] = useState(false);
  const [editing, setEditing] = useState<NamespacedRef | null>(null);
  return (
    <>
      <ListPanel<ConfigMapWire> title={SECTIONS.configMaps} hint="configMaps" load={(cur) => api.configMaps({ namespace }, cur)} loadKey={`cm|${namespace}|${key}`} rowKey={nsKey} banner={act.banner}
        header={() => create(T.createConfigMap, () => setCreating(true))}
        columns={[{ header: C.name, cell: (m) => nameCell(m) }, { header: C.keys, cell: (m) => join([...m.keys, ...m.binaryKeys]) }, { header: C.labels, cell: (m) => <Text size="xs">{labelsText(m.labels)}</Text> }, { header: C.created, cell: (m) => m.createdAt }]}
        actionsFor={(m) => [
          view(c, T.details, "configMaps", () => api.configMap(ref(m))), { label: T.editConfigMap, run: () => setEditing(ref(m)) },
          { label: T.deleteLabel, danger: true, confirm: T.deleteConfirm, run: () => void act.run(() => api.deleteConfigMap(ref(m))) }
        ]} />
      <CreateConfigMapDialog api={api} opened={creating} namespaces={namespaces} defaultNamespace={namespace} onClose={() => setCreating(false)} onDone={bump} />
      <EditConfigMapDialog opened={editing !== null} onClose={() => setEditing(null)} onDone={bump} submit={(body, k) => api.updateConfigMap(editing as NamespacedRef, body, k)} />
    </>
  );
}

function SecretsPanel(c: Common) {
  const { api, namespace, namespaces } = c;
  const [key, setKey] = useState(0);
  const [creating, setCreating] = useState(false);
  return (
    <>
      <ListPanel<SecretMetaWire> title={SECTIONS.secrets} hint="secrets" load={(cur) => api.secrets({ namespace }, cur)} loadKey={`sec|${namespace}|${key}`} rowKey={nsKey}
        header={() => create(T.createSecret, () => setCreating(true))}
        columns={[{ header: C.name, cell: (s) => nameCell(s) }, { header: C.type, cell: (s) => s.type }, { header: C.keys, cell: (s) => join(s.keys) }, { header: C.created, cell: (s) => s.createdAt }]}
        actionsFor={(s) => [view(c, T.details, "secrets", () => api.secretMetadata(ref(s)))]} />
      <SecretDialog api={api} opened={creating} namespaces={namespaces} defaultNamespace={namespace} onClose={() => setCreating(false)} onDone={() => setKey((k) => k + 1)} />
    </>
  );
}

export interface ManageTabProps {
  baseUrl: string;
  token: string;
  initialSubtab?: string;
  refreshVersion?: number;
  onSelectTab?: (tab: TabId) => void;
  onOpenManage?: (subtab?: string) => void;
}

/** Reads and changes one cluster through /api/v1/clusters/{clusterId}. Panels mount only while their tab is active. */
export function ManageTab({ baseUrl, token, initialSubtab, refreshVersion = 0 }: ManageTabProps) {
  const [clusterId, setClusterId] = useState(CLUSTER_DEFAULT_ID);
  const [tab, setTab] = useState<string>(initialSubtab ?? MANAGE_TABS[0].id);
  const [namespace, setNamespace] = useState<string | null>(null);
  const [viewing, setViewing] = useState<ViewerSpec | null>(null);
  useEffect(() => { if (initialSubtab) setTab(initialSubtab); }, [initialSubtab]);
  const id = clusterId.trim() || CLUSTER_DEFAULT_ID;
  const api = useMemo(() => new ClusterManagementHttpAdapter(baseUrl, token, id), [baseUrl, token, id]);
  const spaces = useResource<ListPageWire<NamespaceWire>>(() => api.namespaces(), false, id);
  const names = itemsOf(spaces.data).map((n) => n.name);
  const common: Common = { api, namespace, namespaces: names, viewer: setViewing };
  return (
    <Stack gap={16}>
      <Group gap={8} align="flex-end" wrap="wrap">
        <AppTextInput w={{ base: "100%", sm: 320 }} label={<LabelWithHint label={T.clusterIdLabel} hint={DESCRIPTIONS.manage} />} placeholder={T.clusterIdPlaceholder} value={clusterId} onChange={(e) => setClusterId(e.currentTarget.value)} />
        <AppSelect searchable clearable w={{ base: "100%", sm: 320 }} label={<LabelWithHint label={TEXT.namespaceLabel} hint={DESCRIPTIONS.namespaces} />} placeholder={TEXT.allNamespaces} value={namespace} nothingFoundMessage={TEXT.noNamespaces} data={names} onChange={setNamespace} />
      </Group>
      <Tabs value={tab} onChange={(v) => v && setTab(v)} keepMounted={false}>
        <Tabs.List className="portal-tabs-list" aria-label={DESCRIPTIONS.manage}>{MANAGE_TABS.map((t) => <Tabs.Tab key={t.id} value={t.id}>{t.label}</Tabs.Tab>)}</Tabs.List>
        <Tabs.Panel value="registered" pt={16}><RegisteredPanel baseUrl={baseUrl} token={token} refreshVersion={refreshVersion} onManage={(cid) => { setClusterId(cid); setTab("cluster"); }} /></Tabs.Panel>
        <Tabs.Panel value="cluster" pt={16}><ClusterPanel {...common} /></Tabs.Panel>
        <Tabs.Panel value="nodes" pt={16}><NodesPanel {...common} /></Tabs.Panel>
        <Tabs.Panel value="namespaces" pt={16}><NamespacesPanel {...common} /></Tabs.Panel>
        <Tabs.Panel value="workloads" pt={16}><WorkloadsPanel {...common} /></Tabs.Panel>
        <Tabs.Panel value="pods" pt={16}><PodsPanel {...common} /></Tabs.Panel>
        <Tabs.Panel value="services" pt={16}><ServicesPanel {...common} /></Tabs.Panel>
        <Tabs.Panel value="ingresses" pt={16}><IngressesPanel {...common} /></Tabs.Panel>
        <Tabs.Panel value="policies" pt={16}><PoliciesPanel {...common} /></Tabs.Panel>
        <Tabs.Panel value="endpoints" pt={16}><EndpointsPanel {...common} /></Tabs.Panel>
        <Tabs.Panel value="storage" pt={16}><StoragePanel {...common} /></Tabs.Panel>
        <Tabs.Panel value="configMaps" pt={16}><ConfigMapsPanel {...common} /></Tabs.Panel>
        <Tabs.Panel value="secrets" pt={16}><SecretsPanel {...common} /></Tabs.Panel>
      </Tabs>
      <ViewerDialog view={viewing} onClose={() => setViewing(null)} />
    </Stack>
  );
}
