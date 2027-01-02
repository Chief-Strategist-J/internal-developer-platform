/**
 * Blueprint: service mesh overview: control plane, enrolled namespaces and services.
 */
"use client";

import { IconAffiliate, IconBox, IconTopologyStar3 } from "@tabler/icons-react";
import { NETWORK_ENDPOINTS as E } from "../../../shared/constants/network.constants";
import { SummaryCard, OverviewGrid, platformCluster, ratio, unwrap, type OverviewPageProps } from "../../../shared/ui/watch-card";
import { MeshHttpAdapter } from "../adapter/mesh.adapter";
import { meshUrl } from "../models/mesh.model";

async function read<T>(path: string, token: string, baseUrl: string): Promise<T> {
  const url = meshUrl(path, { clusterId: await platformCluster(token, baseUrl), minutes: "" });
  try {
    return await unwrap(new MeshHttpAdapter(baseUrl).read(url, token)) as T;
  } catch (e) {
    // 409 is a setup step still to do: mesh settings not saved, or no mesh on the cluster.
    if ((e as { problem?: { status?: number } }).problem?.status === 409) Object.assign(e as Error, { notConfigured: true });
    throw e;
  }
}

interface Status { installed: boolean; components?: { name: string; version: string; replicas: number; readyReplicas: number }[] }

const controlPlane = async (token: string, baseUrl: string) => {
  const status = await read<Status>(E.meshStatus, token, baseUrl);
  if (!status.installed) throw Object.assign(new Error("No service mesh is installed."), { notConfigured: true });
  const parts = status.components ?? [];
  const ready = (c: (typeof parts)[number]) => c.readyReplicas >= c.replicas;
  return { headline: ratio(parts.filter(ready).length, parts.length), unit: "components ready", states: parts.map((c) => (ready(c) ? "READY" : "DEGRADED")), items: parts.map((c) => ({ name: c.name, detail: c.version, value: `${c.readyReplicas}/${c.replicas}` })) };
};

const namespaces = async (token: string, baseUrl: string) => {
  const list = await read<{ name: string; enrolled: boolean; pods: number; sidecarPods: number }[]>(E.meshNamespaces, token, baseUrl);
  const enrolled = list.filter((n) => n.enrolled);
  return { headline: ratio(enrolled.length, list.length), unit: "namespaces enrolled", items: enrolled.map((n) => ({ name: n.name, value: `${n.sidecarPods}/${n.pods} sidecars` })) };
};

const services = async (token: string, baseUrl: string) => {
  const list = await read<{ name: string; namespace: string; enrolled: boolean }[]>(E.meshServices, token, baseUrl);
  const enrolled = list.filter((s) => s.enrolled);
  return { headline: ratio(enrolled.length, list.length), unit: "services in the mesh", items: enrolled.map((s) => ({ name: s.name, detail: s.namespace })) };
};

export function MeshOverview({ token, baseUrl, open }: Readonly<OverviewPageProps>) {
  const card = { token, baseUrl, onAction: () => open("mesh") };
  return (
    <OverviewGrid>
      <SummaryCard {...card} title="Control plane" icon={<IconTopologyStar3 size={16} aria-hidden="true" />} load={controlPlane} action="Open service mesh" />
      <SummaryCard {...card} title="Namespaces" icon={<IconBox size={16} aria-hidden="true" />} load={namespaces} action="Manage namespaces" />
      <SummaryCard {...card} title="Services" icon={<IconAffiliate size={16} aria-hidden="true" />} load={services} action="Open services" />
    </OverviewGrid>
  );
}
