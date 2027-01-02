/**
 * Blueprint: the kubernetes-workload-provisioning overview: cards over the feature's existing read APIs.
 */
"use client";

import { IconBox, IconHistory } from "@tabler/icons-react";
import { SummaryCard, unwrap, type Summary, utcStamp, type Tone, OverviewGrid } from "../../../shared/ui/watch-card";
import { label } from "../../../shared/utils.plain";
import { KubernetesWorkloadProvisioningHttpAdapter, type WorkloadStatus } from "../adapter/kubernetes-workload-provisioning.adapter";

const TONE: Record<WorkloadStatus, Tone> = { SUBMITTED: "blue", VALIDATED: "blue", ADMITTED: "blue", PROVISIONING: "blue", ACTIVE: "green", OBSERVED_READY: "green", DEGRADED: "red", REJECTED: "red", DECOMMISSIONING: "yellow", DECOMMISSIONED: "gray" };

const api = (baseUrl: string) => new KubernetesWorkloadProvisioningHttpAdapter(baseUrl);

async function workloads(token: string, baseUrl: string): Promise<Summary> {
  const rows = await unwrap(api(baseUrl).listWorkloads(token));
  return { unit: "workloads", items: rows.map((r) => ({ key: r.id, name: `${r.namespace}/${r.workloadName}`, state: label(r.status), tone: TONE[r.status], value: `${r.replicas} replicas` })) };
}

async function timeline(token: string, baseUrl: string): Promise<Summary> {
  const rows = await unwrap(api(baseUrl).listTimelineEvents(token));
  const newest = [...rows].sort((a, b) => b.createdAt.localeCompare(a.createdAt));
  return { unit: "timeline events", items: newest.map((e) => ({ key: e.id, name: e.description, value: utcStamp(e.createdAt) })) };
}

export function WorkloadsOverview({ token, baseUrl, open }: Readonly<{ token: string; baseUrl: string; open: (featureId: string) => void }>) {
  const card = { token, baseUrl };
  const openConsole = () => open("kubernetes-workload-provisioning");
  return (
    <OverviewGrid>
      <SummaryCard {...card} title="Workloads" icon={<IconBox size={16} aria-hidden="true" />} sub="Provisioning status of each workload" load={workloads} action="Open console" onAction={openConsole} />
      <SummaryCard {...card} title="Timeline" icon={<IconHistory size={16} aria-hidden="true" />} sub="Latest workload events, times in UTC" load={timeline} action="Open console" onAction={openConsole} />
    </OverviewGrid>
  );
}
