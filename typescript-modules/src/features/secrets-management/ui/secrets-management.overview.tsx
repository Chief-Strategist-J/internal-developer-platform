/**
 * Blueprint: the secrets-management overview: cards over the feature's existing read APIs.
 */
"use client";

import { IconLock } from "@tabler/icons-react";
import { SummaryCard, unwrap, type Summary, utcStamp, OverviewGrid } from "../../../shared/ui/watch-card";
import { label } from "../../../shared/utils.plain";
import { SecretsManagementHttpAdapter } from "../adapter/secrets-management.adapter";
import { allPages } from "../../../shared/utils.pages";

async function secrets(token: string, baseUrl: string): Promise<Summary> {
  const api = new SecretsManagementHttpAdapter(baseUrl);
  const { items } = await unwrap(allPages((cursor) => api.list(token, cursor)));
  const newest = [...items].sort((a, b) => b.updatedAt.localeCompare(a.updatedAt));
  return { unit: "secrets", items: newest.map((s) => ({ key: s.publicId, name: s.path, state: label(s.state), tone: s.state === "active" ? "green" : "gray", value: utcStamp(s.updatedAt) })) };
}

export function SecretsOverview({ token, baseUrl, open }: Readonly<{ token: string; baseUrl: string; open: (featureId: string) => void }>) {
  const card = { token, baseUrl };
  const openConsole = () => open("secrets-management");
  return (
    <OverviewGrid>
      <SummaryCard {...card} title="Secrets" icon={<IconLock size={16} aria-hidden="true" />} sub="Paths and states only, values are never read" load={secrets} action="Open console" onAction={openConsole} />
    </OverviewGrid>
  );
}
