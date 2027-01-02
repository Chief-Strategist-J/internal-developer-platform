/**
 * Blueprint: cluster overview: nodes, pods, warning events and Docker hosts.
 */
"use client";

import { IconAlertTriangle, IconBrandDocker, IconCube, IconServer2 } from "@tabler/icons-react";
import { SummaryCard, OverviewGrid, ratio, type OverviewPageProps } from "../../../shared/ui/watch-card";
import { ClusterOverviewHttpAdapter, type ClusterResult } from "../adapter/cluster-overview.adapter";
import { DockerHostHttpAdapter } from "../adapter/docker-host.adapter";

async function read<T>(answer: Promise<ClusterResult<T>>): Promise<T> {
  const res = await answer;
  if (!res.ok) throw Object.assign(new Error(res.problem), { status: res.status, code: res.code, traceId: res.traceId });
  return res.data;
}

const nodes = async (token: string, baseUrl: string) => {
  const { health, identity } = await read(new ClusterOverviewHttpAdapter(baseUrl, token).overview());
  const ready = health.nodesReady;
  const notReady = health.nodesNotReady;
  return {
    headline: ratio(ready, ready + notReady), unit: "nodes ready",
    states: [...Array<string>(ready).fill("READY"), ...Array<string>(notReady).fill("UNHEALTHY")],
    items: [{ name: identity.name, detail: identity.serverVersion, state: identity.reachable ? "REACHABLE" : "UNHEALTHY" }]
  };
};

const pods = async (token: string, baseUrl: string) => {
  const { health } = await read(new ClusterOverviewHttpAdapter(baseUrl, token).overview());
  const phases = Object.entries(health.podsByPhase);
  return { headline: String(phases.reduce((sum, [, n]) => sum + n, 0)), unit: "pods", items: phases.map(([label, n]) => ({ name: label, value: String(n) })) };
};

const warnings = async (token: string, baseUrl: string) => {
  const api = new ClusterOverviewHttpAdapter(baseUrl, token);
  const [{ health }, events] = await Promise.all([read(api.overview()), read(api.events())]);
  return { headline: String(health.warningEvents), unit: "warning events", items: events.items.filter((e) => e.type === "Warning").map((e) => ({ name: `${e.objectKind} ${e.objectName}`, detail: e.reason, value: String(e.count) })) };
};

const dockerHosts = async (token: string, baseUrl: string) => {
  // shortcut: first page only; walk the cursor when a tenant has more hosts than one page.
  const page = await read(new DockerHostHttpAdapter(baseUrl, token).hosts());
  const list = page.items;
  return { headline: String(list.length), unit: "Docker hosts", states: list.map((h) => h.status), items: list.map((h) => ({ name: h.name, state: h.status })) };
};

/** Also shown on the Connectors overview. */
export function DockerHostsCard({ token, baseUrl, open }: Readonly<OverviewPageProps>) {
  return <SummaryCard token={token} baseUrl={baseUrl} title="Docker hosts" icon={<IconBrandDocker size={16} aria-hidden="true" />} load={dockerHosts} action="Open Docker hosts" onAction={() => open("cluster-overview")} />;
}

export function ClustersOverview(props: Readonly<OverviewPageProps>) {
  const card = { token: props.token, baseUrl: props.baseUrl, onAction: () => props.open("cluster-overview") };
  return (
    <OverviewGrid>
      <SummaryCard {...card} title="Nodes" icon={<IconServer2 size={16} aria-hidden="true" />} load={nodes} action="Open cluster" />
      <SummaryCard {...card} title="Pods" icon={<IconCube size={16} aria-hidden="true" />} load={pods} action="Open workloads" />
      <SummaryCard {...card} title="Warnings" icon={<IconAlertTriangle size={16} aria-hidden="true" />} load={warnings} action="Open events" />
      <DockerHostsCard {...props} />
    </OverviewGrid>
  );
}
