"use client";

import React, { useState } from "react";
import { Alert, Anchor, CopyButton, Group, Stack, Text, VisuallyHidden } from "@mantine/core";
import { AppButton } from "../../../shared/ui/action-button";
import { AppSelect } from "../../../shared/ui/inputs";
import { LabelWithHint } from "../../../shared/ui/info-hint";
import type { ClusterOverviewHttpAdapter } from "../adapter/cluster-overview.adapter";
import { DESCRIPTIONS, EVENT_WARNING, SECTIONS, TEXT } from "../constants/cluster-overview.constants";
import {
  formatBytes, formatMillicores, healthOf, labelsText, namespacesWithoutDefaultDeny, quotaPercent, readyText, ruleCount, safeHttpUrl, sortEvents,
  summarizeStorage, truncateMessage
} from "../controller/cluster-overview.helpers";
import { WORKLOAD_KINDS, type ClaimWire, type IngressWire, type NamespaceWire, type ResourceAmounts, type WorkloadKind } from "../models/cluster-overview.model";
import { CreateClaimDialog } from "./cluster-overview.dialogs";
import { DataTable, Hint, ResourceSection, StatusBadge, UsageBar, useResource } from "./cluster-overview.resource";

export interface TabProps { api: ClusterOverviewHttpAdapter; namespace: string | null; namespaces: NamespaceWire[]; version: number }
const key = (...parts: (string | number | null)[]) => parts.join("|");
const join = (values?: readonly string[]) => (values && values.length ? values.join(", ") : TEXT.none);
const amounts = (r: ResourceAmounts) => `${formatMillicores(r.cpuMillis)}, ${formatBytes(r.memoryBytes)}${r.pods === undefined ? "" : `, ${r.pods} pods`}`;
const quantities = (q?: Record<string, string>) => labelsText(q);

export function ClusterTab({ api, version }: TabProps) {
  const [autoNodes, setAutoNodes] = useState(false);
  const overview = useResource(() => api.overview(), false, key(version));
  const nodes = useResource((c) => api.nodes(c), autoNodes, key(version));
  const spaces = useResource((c) => api.namespaces(c), false, key(version));
  return (
    <Stack gap={16}>
      <ResourceSection title={SECTIONS.clusterHeader} hint="clusterHeader" resource={overview}>
        {(o) => (
          <Stack gap={4}>
            <Group gap={16} wrap="wrap">
              <Text size="lg" fw={600}>{o.identity.name}</Text>
              <Text size="sm">{TEXT.serverVersion} {o.identity.serverVersion}</Text>
              <Text size="sm">{TEXT.platform} {o.identity.platform}</Text>
              <Text size="sm">{TEXT.provider} {o.identity.provider}</Text>
              <Text size="sm">{o.identity.reachable ? TEXT.reachable : TEXT.notReachable}</Text>
              <StatusBadge status={healthOf(o)} label={`${TEXT.healthPrefix}: ${healthOf(o)}`} />
            </Group>
            <Group gap={16} wrap="wrap" className="tabular-nums">
              <Text size="sm">{TEXT.nodesReady} {o.health.nodesReady}</Text>
              <Text size="sm">{TEXT.nodesNotReady} {o.health.nodesNotReady}</Text>
              <Text size="sm">{TEXT.warningEvents} {o.health.warningEvents}</Text>
              <Text size="sm">{TEXT.namespacesShown} {o.health.namespacesShown}</Text>
              <Text size="sm">{TEXT.podsByPhase}: {labelsText(Object.fromEntries(Object.entries(o.health.podsByPhase).map(([k, v]) => [k, String(v)])))}</Text>
            </Group>
          </Stack>
        )}
      </ResourceSection>
      <ResourceSection title={SECTIONS.nodes} hint="nodes" resource={nodes} rowsOf={(d) => d.items?.length ?? 0} auto={{ value: autoNodes, onChange: setAutoNodes }}>
        {(d) => (
          <Stack gap={8}>
            <Text size="xs" c="dimmed">{TEXT.noUsage}</Text>
            <DataTable caption={SECTIONS.nodes} rows={d.items ?? []} rowKey={(n) => n.name} columns={[
              { header: "Node", hint: "roles", cell: (n) => <><Text size="sm" fw={600}>{n.name}</Text><Text size="xs" c="dimmed">{join(n.roles)}</Text></> },
              { header: "Ready", hint: "conditions", cell: (n) => <Stack gap={2}><StatusBadge status={n.ready ? "healthy" : "unreachable"} label={n.ready ? TEXT.ready : TEXT.notReady} />{n.conditions.filter((c) => c.type !== "Ready" && c.status === "True").map((c) => <Text size="xs" key={c.type}>{c.type}{c.reason ? `: ${c.reason}` : ""}</Text>)}</Stack> },
              { header: "Kubelet", cell: (n) => n.kubeletVersion },
              { header: "OS and architecture", cell: (n) => `${n.os} / ${n.architecture}` },
              { header: "Zone and region", hint: "zone", cell: (n) => [n.zone, n.region].filter(Boolean).join(" / ") || TEXT.none },
              { header: "Capacity", hint: "capacity", cell: (n) => amounts(n.capacity) },
              { header: "Allocatable", hint: "capacity", cell: (n) => amounts(n.allocatable) },
              { header: "Taints", hint: "taints", cell: (n) => join(n.taints.map((t) => `${t.key}${t.value ? `=${t.value}` : ""}:${t.effect}`)) },
              { header: "Scheduling", hint: "schedulable", cell: (n) => <StatusBadge status={n.schedulable ? "healthy" : "degraded"} label={n.schedulable ? TEXT.schedulable : TEXT.cordoned} /> }
            ]} />
          </Stack>
        )}
      </ResourceSection>
      <ResourceSection title={SECTIONS.namespaces} hint="namespaces" resource={spaces} rowsOf={(d) => d.items?.length ?? 0} emptyText={TEXT.noNamespaces}>
        {(d) => (
          <DataTable caption={SECTIONS.namespaces} rows={d.items ?? []} rowKey={(n) => n.name} columns={[
            { header: "Namespace", cell: (n) => n.name },
            { header: "Status", cell: (n) => <StatusBadge status={n.status} /> },
            {
              header: "Quota used", hint: "quota",
              cell: (n) => (n.quotas?.length
                ? <Stack gap={4}>{n.quotas.map((q) => { const pct = quotaPercent(q); const text = `${q.used} of ${q.hard}`; return pct === null ? <Text size="xs" key={`${q.name}/${q.resource}`}>{q.resource}: {text}</Text> : <UsageBar key={`${q.name}/${q.resource}`} label={q.resource} pct={pct} text={text} />; })}</Stack>
                : TEXT.noQuota)
            },
            { header: "Limit ranges", cell: (n) => join((n.limitRanges ?? []).map((l) => l.name)) }
          ]} />
        )}
      </ResourceSection>
    </Stack>
  );
}

function Copy({ value }: { value: string }) {
  return (
    <CopyButton value={value}>
      {({ copied, copy }) => <AppButton compact intent="subtle" onClick={copy} aria-label={`${TEXT.copy} ${value}`}>{copied ? TEXT.copied : TEXT.copy}</AppButton>}
    </CopyButton>
  );
}

function Urls({ urls }: { urls: readonly string[] }) {
  if (urls.length === 0) return <>{TEXT.none}</>;
  return <>{urls.map((u) => { const href = safeHttpUrl(u); return href ? <Anchor key={u} href={href} target="_blank" rel="noreferrer" size="sm" display="block">{u}<VisuallyHidden> {TEXT.opensNewTab}</VisuallyHidden></Anchor> : <Text key={u} size="sm">{u}</Text>; })}</>;
}

export function ingressColumns(withNamespace = true) {
  return [
    { header: "Ingress", cell: (i: IngressWire) => <><Text size="sm" fw={600}>{i.name}</Text>{withNamespace && <Text size="xs" c="dimmed">{i.namespace}{i.class ? ` (${i.class})` : ""}</Text>}</> },
    { header: "Host and path", cell: (i: IngressWire) => join(i.rules.map((r) => `${r.host}${r.path}`)) },
    { header: "Backend", cell: (i: IngressWire) => join(i.rules.map((r) => `${r.service}:${r.port}`)) },
    { header: "TLS secret", hint: "tls" as const, cell: (i: IngressWire) => join(i.tls.map((t) => t.secretName)) },
    { header: "Address", cell: (i: IngressWire) => join(i.address) },
    { header: "URL", cell: (i: IngressWire) => <Urls urls={i.urls} /> }
  ];
}

export function NetworkTab({ api, namespace, version }: TabProps) {
  const [autoServices, setAutoServices] = useState(false);
  const services = useResource((c) => api.services(namespace, c), autoServices, key(version, namespace));
  const ingresses = useResource((c) => api.ingresses(namespace, c), false, key(version, namespace));
  const policies = useResource(() => api.networkPolicies(namespace), false, key(version, namespace));
  return (
    <Stack gap={16}>
      <ResourceSection title={SECTIONS.services} hint="services" resource={services} rowsOf={(d) => d.items?.length ?? 0} auto={{ value: autoServices, onChange: setAutoServices }}>
        {(d) => (
          <DataTable caption={SECTIONS.services} rows={d.items ?? []} rowKey={(s) => `${s.namespace}/${s.name}`} columns={[
            { header: "Service", cell: (s) => <><Text size="sm" fw={600}>{s.name}</Text><Text size="xs" c="dimmed">{s.namespace}</Text></> },
            { header: "Type", hint: "serviceType", cell: (s) => s.type },
            { header: "Cluster address", cell: (s) => s.clusterIp },
            { header: "External address", cell: (s) => join([...s.externalIps, ...s.loadBalancerIngress]) },
            { header: "Ports", cell: (s) => join(s.ports.map((p) => `${p.port}${p.nodePort ? `:${p.nodePort}` : ""}/${p.protocol} to ${p.targetPort}`)) },
            { header: "Selector", hint: "selector", cell: (s) => labelsText(s.selector) },
            { header: "Endpoints", hint: "endpoints", cell: (s) => `${s.endpointsReady} ${TEXT.ready.toLowerCase()}, ${s.endpointsNotReady} ${TEXT.notReady.toLowerCase()}` },
            { header: "DNS name", hint: "dns", cell: (s) => <Group gap={4} wrap="nowrap"><Text size="xs" ff="monospace">{s.dnsName}</Text><Copy value={s.dnsName} /></Group> }
          ]} />
        )}
      </ResourceSection>
      <ResourceSection title={SECTIONS.ingresses} hint="ingresses" resource={ingresses} rowsOf={(d) => d.items?.length ?? 0}>
        {(d) => (
          <Stack gap={4}>
            <Text size="xs" c="dimmed">{TEXT.ingressNote}</Text>
            <DataTable caption={SECTIONS.ingresses} rows={d.items ?? []} rowKey={(i) => `${i.namespace}/${i.name}`} columns={ingressColumns()} />
          </Stack>
        )}
      </ResourceSection>
      <ResourceSection title={SECTIONS.policies} hint="policies" resource={policies} rowsOf={(d) => d.policies?.length ?? 0}>
        {(d) => (
          <Stack gap={8}>
            {namespacesWithoutDefaultDeny(d.namespaces ?? []).map((n) => <Alert key={n} p={8} color="yellow">{n}: {TEXT.noDefaultDeny}. <Text span size="sm">{DESCRIPTIONS.defaultDeny}</Text></Alert>)}
            <DataTable caption={SECTIONS.policies} rows={d.policies ?? []} rowKey={(p) => `${p.namespace}/${p.name}`} columns={[
              { header: "Policy", cell: (p) => <><Text size="sm" fw={600}>{p.name}</Text><Text size="xs" c="dimmed">{p.namespace}</Text></> },
              { header: "Selects pods", cell: (p) => (p.selectsAllPods ? TEXT.allPods : labelsText(p.podSelector)) },
              { header: "Types", cell: (p) => join(p.policyTypes) },
              { header: "Ingress rules", cell: (p) => ruleCount(p.ingressRules) },
              { header: "Egress rules", cell: (p) => ruleCount(p.egressRules) }
            ]} />
          </Stack>
        )}
      </ResourceSection>
    </Stack>
  );
}

export function claimColumns() {
  return [
    { header: "Claim", cell: (c: ClaimWire) => <><Text size="sm" fw={600}>{c.name}</Text><Text size="xs" c="dimmed">{c.namespace}</Text></> },
    { header: "Status", hint: "claimStatus" as const, cell: (c: ClaimWire) => <StatusBadge status={c.phase} /> },
    { header: "Requested and allocated", hint: "claimCapacity" as const, cell: (c: ClaimWire) => `${c.requested} / ${c.capacity ?? "?"}` },
    { header: "Access modes", hint: "accessModes" as const, cell: (c: ClaimWire) => join(c.accessModes) },
    { header: "Storage class", cell: (c: ClaimWire) => c.storageClass || TEXT.none },
    { header: "Bound volume", cell: (c: ClaimWire) => c.volumeName || TEXT.none },
    { header: "Used by", hint: "usedBy" as const, cell: (c: ClaimWire) => join(c.usedByPods) }
  ];
}

export function VolumesTab({ api, namespace, namespaces, version }: TabProps) {
  const [auto, setAuto] = useState(false);
  const [creating, setCreating] = useState(false);
  const claims = useResource((c) => api.claims(namespace, c), auto, key(version, namespace));
  const volumes = useResource((c) => api.volumes(c), false, key(version));
  const classes = useResource((c) => api.storageClasses(c), false, key(version));
  const totals = claims.data && volumes.data ? summarizeStorage(claims.data.items ?? [], volumes.data.items ?? []) : null;
  return (
    <Stack gap={16}>
      {totals && (
        <Stack gap={4}>
          <Group gap={4}><Text fw={600}>{SECTIONS.capacity}</Text><Hint id="capacitySummary" subject={SECTIONS.capacity} /></Group>
          <Text size="sm" className="tabular-nums">{totals.claims} claims ({totals.unbound} not bound). Requested {formatBytes(totals.requested)}, allocated {formatBytes(totals.allocated)}, provided by volumes {formatBytes(totals.provided)}.</Text>
        </Stack>
      )}
      <ResourceSection
        title={SECTIONS.claims} hint="claims" resource={claims} rowsOf={(d) => d.items?.length ?? 0} auto={{ value: auto, onChange: setAuto }}
        actions={<AppButton compact onClick={() => setCreating(true)}>{TEXT.createClaimButton}</AppButton>}
      >
        {(d) => <DataTable caption={SECTIONS.claims} rows={d.items ?? []} rowKey={(c) => `${c.namespace}/${c.name}`} columns={claimColumns()} />}
      </ResourceSection>
      <ResourceSection title={SECTIONS.volumes} hint="volumes" resource={volumes} rowsOf={(d) => d.items?.length ?? 0}>
        {(d) => (
          <DataTable caption={SECTIONS.volumes} rows={d.items ?? []} rowKey={(v) => v.name} columns={[
            { header: "Volume", cell: (v) => v.name },
            { header: "Capacity", cell: (v) => v.capacity },
            { header: "Access modes", hint: "accessModes", cell: (v) => join(v.accessModes) },
            { header: "Reclaim policy", hint: "reclaim", cell: (v) => v.reclaimPolicy },
            { header: "Status", cell: (v) => <StatusBadge status={v.phase} /> },
            { header: "Claim", cell: (v) => (v.claimName ? `${v.claimNamespace}/${v.claimName}` : TEXT.none) },
            { header: "Source", cell: (v) => v.sourceType }
          ]} />
        )}
      </ResourceSection>
      <ResourceSection title={SECTIONS.classes} hint="classes" resource={classes} rowsOf={(d) => d.items?.length ?? 0}>
        {(d) => (
          <DataTable caption={SECTIONS.classes} rows={d.items ?? []} rowKey={(c) => c.name} columns={[
            { header: "Class", hint: "defaultClass", cell: (c) => <Group gap={4}>{c.name}{c.isDefault && <StatusBadge status="healthy" label={TEXT.defaultLabel} />}</Group> },
            { header: "Provisioner", hint: "provisioner", cell: (c) => c.provisioner },
            { header: "Reclaim policy", hint: "reclaim", cell: (c) => c.reclaimPolicy },
            { header: "Binding mode", hint: "bindingMode", cell: (c) => c.volumeBindingMode },
            { header: "Expansion allowed", hint: "expansion", cell: (c) => (c.allowVolumeExpansion ? TEXT.yes : TEXT.no) }
          ]} />
        )}
      </ResourceSection>
      <CreateClaimDialog api={api} namespaces={namespaces.map((n) => n.name)} defaultNamespace={namespace} opened={creating} onClose={() => setCreating(false)} onCreated={() => { claims.reload(); classes.reload(); }} />
    </Stack>
  );
}

export function resourceText(requests?: Record<string, string>, limits?: Record<string, string>): string {
  return `${TEXT.requests} ${quantities(requests)}; ${TEXT.limits.toLowerCase()} ${quantities(limits)}`;
}

export function WorkloadsTab({ api, namespace, version }: TabProps) {
  const [auto, setAuto] = useState(false);
  const [kind, setKind] = useState<WorkloadKind>(WORKLOAD_KINDS[0]);
  const workloads = useResource((c) => api.workloads(kind, namespace, c), auto, key(version, namespace, kind));
  const pods = useResource((c) => api.pods(namespace, c), auto, key(version, namespace));
  const scalers = useResource((c) => api.autoscalers(namespace, c), false, key(version, namespace));
  const events = useResource((c) => api.events(namespace, c), auto, key(version, namespace));
  return (
    <Stack gap={16}>
      <ResourceSection
        title={SECTIONS.workloads} hint="workloads" resource={workloads} rowsOf={(d) => d.items?.length ?? 0} auto={{ value: auto, onChange: setAuto }}
        actions={<AppSelect w={{ base: "100%", sm: 200 }} allowDeselect={false} label={<LabelWithHint label={TEXT.workloadKind} hint={DESCRIPTIONS.workloadKind} />} data={[...WORKLOAD_KINDS]} value={kind} onChange={(v) => v && setKind(v as WorkloadKind)} />}
      >
        {(d) => (
          <DataTable caption={SECTIONS.workloads} rows={d.items ?? []} rowKey={(w) => `${w.namespace}/${w.kind}/${w.name}`} columns={[
            { header: "Workload", cell: (w) => <><Text size="sm" fw={600}>{w.name}</Text><Text size="xs" c="dimmed">{w.namespace} ({w.kind})</Text></> },
            { header: "Ready of desired", hint: "desiredReady", cell: (w) => <StatusBadge status={w.kind === "CronJob" || (w.ready >= w.desired && w.desired > 0) ? "healthy" : "degraded"} label={readyText(w)} /> },
            { header: "Images", cell: (w) => join(w.images) },
            { header: "Volumes", cell: (w) => join((w.volumes ?? []).map((v) => `${v.kind} ${v.name}`)) },
            { header: "Deploy run and commit", hint: "deployRun", cell: (w) => [w.deployRunId, w.commitSha?.slice(0, 8)].filter(Boolean).join(" @ ") || TEXT.none }
          ]} />
        )}
      </ResourceSection>
      <ResourceSection title={SECTIONS.pods} hint="pods" resource={pods} rowsOf={(d) => d.items?.length ?? 0}>
        {(d) => (
          <DataTable caption={SECTIONS.pods} rows={d.items ?? []} rowKey={(p) => `${p.namespace}/${p.name}`} columns={[
            { header: "Pod", cell: (p) => <><Text size="sm" fw={600}>{p.name}</Text><Text size="xs" c="dimmed">{p.namespace}{p.owner ? ` (${p.owner})` : ""}</Text></> },
            { header: "Phase", cell: (p) => <StatusBadge status={p.phase} label={`${p.phase}${p.ready ? "" : `, ${TEXT.notReady.toLowerCase()}`}`} /> },
            { header: "Restarts", hint: "restarts", cell: (p) => p.restarts },
            { header: "Last termination", hint: "termination", cell: (p) => p.lastTerminationReason || TEXT.none },
            { header: "Node", cell: (p) => p.node || TEXT.none },
            { header: "Images", cell: (p) => join(p.images) },
            { header: "Requests and limits", hint: "resources", cell: (p) => resourceText(p.requests, p.limits) }
          ]} />
        )}
      </ResourceSection>
      <ResourceSection title={SECTIONS.autoscalers} hint="autoscalers" resource={scalers} rowsOf={(d) => d.items?.length ?? 0}>
        {(d) => <DataTable caption={SECTIONS.autoscalers} rows={d.items ?? []} rowKey={(a) => `${a.namespace}/${a.name}`} columns={autoscalerColumns()} />}
      </ResourceSection>
      <ResourceSection title={SECTIONS.events} hint="events" resource={events} rowsOf={(d) => d.items?.length ?? 0}>
        {(d) => (
          <DataTable caption={SECTIONS.events} rows={sortEvents(d.items ?? [])} rowKey={(e) => `${e.namespace}/${e.objectName}/${e.reason}/${e.lastSeen}`} columns={eventColumns()} />
        )}
      </ResourceSection>
    </Stack>
  );
}

export function autoscalerColumns() {
  return [
    { header: "Autoscaler", cell: (a: { name: string; namespace: string }) => <><Text size="sm" fw={600}>{a.name}</Text><Text size="xs" c="dimmed">{a.namespace}</Text></> },
    { header: "Target", cell: (a: { targetKind: string; targetName: string }) => `${a.targetKind} ${a.targetName}` },
    { header: "Minimum and maximum", hint: "hpa" as const, cell: (a: { minReplicas: number; maxReplicas: number }) => `${a.minReplicas} to ${a.maxReplicas}` },
    { header: "Current and desired", cell: (a: { currentReplicas: number; desiredReplicas: number }) => `${a.currentReplicas} / ${a.desiredReplicas}` }
  ];
}

export function eventColumns() {
  type E = { type: string; reason: string; message: string; namespace: string; objectKind: string; objectName: string; count: number; lastSeen: string };
  return [
    { header: "Type", hint: "eventWarning" as const, cell: (e: E) => <StatusBadge status={e.type === EVENT_WARNING ? "Warning" : e.type} /> },
    { header: "Reason", cell: (e: E) => e.reason },
    { header: "Message", cell: (e: E) => <Text size="sm" title={e.message}>{truncateMessage(e.message)}</Text> },
    { header: "Object", cell: (e: E) => `${e.namespace}/${e.objectKind} ${e.objectName}` },
    { header: "Count", cell: (e: E) => e.count },
    { header: "Last seen", cell: (e: E) => new Date(e.lastSeen).toLocaleString() }
  ];
}
