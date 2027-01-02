/**
 * Blueprint: source control overview: Git connections, repositories and undelivered webhooks.
 */
"use client";

import { IconFolder, IconMailOff, IconPlugConnected } from "@tabler/icons-react";
import { SummaryCard, OverviewGrid, ratio, unwrap, type OverviewPageProps } from "../../../shared/ui/watch-card";
import { allPages } from "../../../shared/utils.pages";
import { SourceControlHttpAdapter } from "../adapter/source-control-integration.adapter";

const connections = async (token: string, baseUrl: string) => {
  const list = await unwrap(new SourceControlHttpAdapter(baseUrl).connections(token));
  return { headline: ratio(list.filter((c) => c.state === "ACTIVE").length, list.length), unit: "connections active", states: list.map((c) => c.state), items: list.map((c) => ({ name: c.name, detail: c.providerType, state: c.state })) };
};

const repositories = async (token: string, baseUrl: string) => {
  const list = await unwrap(new SourceControlHttpAdapter(baseUrl).repositories(token));
  return { headline: String(list.length), unit: "repositories", states: list.map((r) => r.state), items: list.map((r) => ({ name: `${r.owner}/${r.name}`, detail: r.defaultBranch, state: r.state })) };
};

const undelivered = async (token: string, baseUrl: string) => {
  const api = new SourceControlHttpAdapter(baseUrl);
  const { items } = await unwrap(allPages((cursor) => api.deadLettersPage(token, cursor)));
  return { headline: String(items.length), unit: "dead-lettered webhooks", items: items.map((d) => ({ name: d.eventType, detail: d.lastError, value: `${d.attempts} tries` })) };
};

/** Also shown on the Connectors overview. */
export function GitConnectionsCard({ token, baseUrl, open }: Readonly<OverviewPageProps>) {
  return <SummaryCard token={token} baseUrl={baseUrl} title="Git connections" icon={<IconPlugConnected size={16} aria-hidden="true" />} load={connections} action="Manage connections" onAction={() => open("source-control-integration")} />;
}

export function SourceControlOverview(props: Readonly<OverviewPageProps>) {
  const card = { token: props.token, baseUrl: props.baseUrl, onAction: () => props.open("source-control-integration") };
  return (
    <OverviewGrid>
      <GitConnectionsCard {...props} />
      <SummaryCard {...card} title="Repositories" icon={<IconFolder size={16} aria-hidden="true" />} load={repositories} action="Open repositories" />
      <SummaryCard {...card} title="Webhook failures" icon={<IconMailOff size={16} aria-hidden="true" />} load={undelivered} action="Review failures" />
    </OverviewGrid>
  );
}
