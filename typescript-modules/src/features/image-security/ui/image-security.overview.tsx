/**
 * Blueprint: the image-security overview: cards over the feature's existing read APIs.
 */
"use client";

import { IconPackages, IconShieldSearch } from "@tabler/icons-react";
import { SummaryCard, unwrap, type Summary, OverviewGrid } from "../../../shared/ui/watch-card";
import { ImageSecurityHttpAdapter } from "../adapter/image-security.adapter";
import { allPages } from "../../../shared/utils.pages";
import { authHeaders } from "../../../shared/utils.live";

async function inventory(token: string, baseUrl: string): Promise<Summary> {
  const api = new ImageSecurityHttpAdapter(baseUrl);
  const tenant = authHeaders(token)["X-Tenant-ID"] ?? "";
  const { items } = await unwrap(allPages((cursor) => api.listInventory(token, tenant, cursor)));
  return { unit: "running containers", items: items.map((i) => ({ key: i.id, name: `${i.namespace}/${i.workloadName}`, value: i.imageDigest.slice(0, DIGEST_SHOWN) })) };
}

// "sha256:" and the first twelve hex characters, as container tools print a digest.
const DIGEST_SHOWN = 19;

async function backends(token: string, baseUrl: string): Promise<Summary> {
  const report = await unwrap(new ImageSecurityHttpAdapter(baseUrl).getBackends(token));
  const row = (name: string, configured: boolean) => ({ key: name, name, state: configured ? "Configured" : "Not configured", tone: configured ? ("green" as const) : ("gray" as const) });
  return { unit: "scan backends", items: [row("Self-hosted scanner", report.selfHostedConfigured), row("Google Cloud scanner", report.cloudGcpConfigured)] };
}

export function ImageSecurityOverview({ token, baseUrl, open }: Readonly<{ token: string; baseUrl: string; open: (featureId: string) => void }>) {
  const card = { token, baseUrl };
  const openConsole = () => open("image-security");
  return (
    <OverviewGrid>
      <SummaryCard {...card} title="Image inventory" icon={<IconPackages size={16} aria-hidden="true" />} sub="Images running in your clusters" load={inventory} action="Open console" onAction={openConsole} />
      <SummaryCard {...card} title="Scan backends" icon={<IconShieldSearch size={16} aria-hidden="true" />} sub="Scanners this platform can use" load={backends} action="Open console" onAction={openConsole} />
    </OverviewGrid>
  );
}
