/**
 * Blueprint: GitOps overview: sync phase, application health and the webhook secret.
 */
"use client";

import { IconHeartbeat, IconRefresh, IconWebhook } from "@tabler/icons-react";
import { SummaryCard, OverviewGrid, ratio, unwrap, type OverviewPageProps } from "../../../shared/ui/watch-card";
import { allPages } from "../../../shared/utils.pages";
import { GitOpsReconciliationHttpAdapter } from "../adapter/gitops-reconciliation.adapter";

const records = async (token: string, baseUrl: string) =>
  (await unwrap(allPages((cursor) => new GitOpsReconciliationHttpAdapter(baseUrl).listReconciliations(token, { cursor })))).items;

const sync = async (token: string, baseUrl: string) => {
  const list = await records(token, baseUrl);
  return { headline: ratio(list.filter((r) => r.syncPhase === "SYNCED").length, list.length), unit: "up to date", states: list.map((r) => r.syncPhase), items: list.map((r) => ({ name: r.appName, detail: r.currentRevision.slice(0, 7), state: r.syncPhase })) };
};

const health = async (token: string, baseUrl: string) => {
  const list = await records(token, baseUrl);
  return { headline: ratio(list.filter((r) => r.healthStatus === "HEALTHY").length, list.length), unit: "healthy", states: list.map((r) => r.healthStatus), items: list.filter((r) => r.healthStatus !== "HEALTHY").map((r) => ({ name: r.appName, state: r.healthStatus })) };
};

const webhook = async (token: string, baseUrl: string) => {
  const secret = await unwrap(new GitOpsReconciliationHttpAdapter(baseUrl).getWebhookSecret(token));
  return { headline: secret.configured ? "Set" : "Not configured", unit: "webhook secret" };
};

export function GitOpsOverview({ token, baseUrl, open }: Readonly<OverviewPageProps>) {
  const card = { token, baseUrl, onAction: () => open("gitops-reconciliation") };
  return (
    <OverviewGrid>
      <SummaryCard {...card} title="Sync status" icon={<IconRefresh size={16} aria-hidden="true" />} load={sync} action="Open reconciliations" />
      <SummaryCard {...card} title="Application health" icon={<IconHeartbeat size={16} aria-hidden="true" />} load={health} action="Inspect applications" />
      <SummaryCard {...card} title="Git webhook" icon={<IconWebhook size={16} aria-hidden="true" />} load={webhook} action="Open webhook settings" />
    </OverviewGrid>
  );
}
