/**
 * Blueprint: deployment overview: runs, running workloads and waiting approvals.
 */
"use client";

import { IconRocket, IconServer, IconUserCheck } from "@tabler/icons-react";
import { SummaryCard, OverviewGrid, ratio, unwrap, type OverviewPageProps, utcStamp } from "../../../shared/ui/watch-card";
import { authHeaders } from "../../../shared/utils.live";
import { DeploymentOrchestratorHttpAdapter } from "../adapter/deployment-orchestrator.adapter";
import { listWorkloads } from "../adapter/deployment-orchestrator.images.adapter";

const runs = async (token: string, baseUrl: string) => {
  const list = await unwrap(new DeploymentOrchestratorHttpAdapter(baseUrl).listDeployments(authHeaders(token)["X-Tenant-ID"] ?? "", token));
  const newest = [...list].sort((a, b) => b.created_at.localeCompare(a.created_at));
  return { headline: String(list.length), unit: "deployment runs", states: newest.map((r) => r.status), items: newest.map((r) => ({ name: r.service_name, detail: utcStamp(r.created_at), state: r.status })) };
};

const running = async (token: string, baseUrl: string) => {
  const { workloads } = await unwrap(listWorkloads(baseUrl, token));
  const worstFirst = [...workloads].sort((a, b) => Number(a.ready >= a.desired) - Number(b.ready >= b.desired));
  return {
    headline: ratio(workloads.filter((w) => w.ready >= w.desired).length, workloads.length), unit: "workloads fully ready",
    states: worstFirst.map((w) => (w.ready >= w.desired ? "READY" : "DEGRADED")),
    items: worstFirst.map((w) => ({ name: w.name, detail: w.namespace, value: `${w.ready}/${w.desired}` }))
  };
};

const approvals = async (token: string, baseUrl: string) => {
  const list = await unwrap(new DeploymentOrchestratorHttpAdapter(baseUrl).listApprovals(token));
  return { headline: String(list.length), unit: "waiting for approval", items: list.map((d) => ({ name: d.image.repository, detail: d.environment, state: d.status })) };
};

export function DeploymentsOverview({ token, baseUrl, open }: Readonly<OverviewPageProps>) {
  const card = { token, baseUrl, onAction: () => open("deployment-orchestrator") };
  return (
    <OverviewGrid>
      <SummaryCard {...card} title="Deployment runs" icon={<IconRocket size={16} aria-hidden="true" />} load={runs} action="Open deployments" />
      <SummaryCard {...card} title="Running workloads" icon={<IconServer size={16} aria-hidden="true" />} load={running} action="Open live workloads" />
      <SummaryCard {...card} title="Approvals" icon={<IconUserCheck size={16} aria-hidden="true" />} load={approvals} action="Review approvals" />
    </OverviewGrid>
  );
}
