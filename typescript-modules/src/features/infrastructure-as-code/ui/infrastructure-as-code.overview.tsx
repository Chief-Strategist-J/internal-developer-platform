/**
 * Blueprint: infrastructure overview: runs, resources, cost, drift and cloud connections.
 */
"use client";

import { IconArrowsDiff, IconCloud, IconCoin, IconPlayerPlay, IconStack2 } from "@tabler/icons-react";
import { SummaryCard, OverviewGrid, ratio, unwrap, type OverviewPageProps } from "../../../shared/ui/watch-card";
import { CloudConnectionHttpAdapter, InfrastructureAsCodeHttpAdapter } from "../adapter/infrastructure-as-code.adapter";

const api = (baseUrl: string) => new InfrastructureAsCodeHttpAdapter(baseUrl);
const usd = (amount: number) => amount.toLocaleString("en-US", { style: "currency", currency: "USD" });

const runs = async (token: string, baseUrl: string) => {
  const list = await unwrap(api(baseUrl).listRuns(token));
  return { headline: String(list.filter((r) => r.status === "AWAITING_APPROVAL").length), unit: `awaiting approval, ${list.length} runs`, states: list.map((r) => r.status), items: list.map((r) => ({ name: r.stackKey, detail: r.operation, state: r.status })) };
};

const resources = async (token: string, baseUrl: string) => {
  const list = await unwrap(api(baseUrl).listResources(token));
  return { headline: String(list.length), unit: "resources", states: list.map((r) => r.status), items: list.map((r) => ({ name: r.stackKey, detail: r.cloud, value: usd(r.monthlyUsd) })) };
};

const cost = async (token: string, baseUrl: string) => {
  const c = await unwrap(api(baseUrl).getCostSummary(token));
  return {
    headline: usd(c.estimatedMonthlyUsd), unit: "estimated per month",
    items: [
      { name: "Budget", value: usd(c.budgetUsd), ...(c.warning ? { state: "CRITICAL" } : {}) },
      { name: "Headroom", value: usd(c.headroomUsd) },
      { name: "Actual this month", value: c.actualMonthlyUsd === null ? "Unknown" : usd(c.actualMonthlyUsd) },
      ...Object.entries(c.perCloud).map(([label, amount]) => ({ name: label, value: usd(amount) }))
    ]
  };
};

const drift = async (token: string, baseUrl: string) => {
  const list = await unwrap(api(baseUrl).listDrift(token));
  return { headline: String(list.length), unit: "drift findings", states: list.map((d) => d.status), items: list.map((d) => ({ name: d.address, detail: d.stackKey, state: d.status })) };
};

const clouds = async (token: string, baseUrl: string) => {
  const { items } = await unwrap(new CloudConnectionHttpAdapter(baseUrl).list(token));
  return { headline: ratio(items.filter((c) => c.status === "CONNECTED").length, items.length), unit: "connected", states: items.map((c) => c.status), items: items.map((c) => ({ name: c.name, detail: c.provider, state: c.status })) };
};

/** Also shown on the Connectors overview. */
export function CloudConnectionsCard({ token, baseUrl, open }: Readonly<OverviewPageProps>) {
  return <SummaryCard token={token} baseUrl={baseUrl} title="Cloud & HTTP connections" icon={<IconCloud size={16} aria-hidden="true" />} load={clouds} action="Manage connections" onAction={() => open("connectors")} />;
}

export function InfrastructureOverview({ token, baseUrl, open }: Readonly<OverviewPageProps>) {
  const card = { token, baseUrl, onAction: () => open("infrastructure-as-code") };
  return (
    <OverviewGrid>
      <SummaryCard {...card} title="Runs" icon={<IconPlayerPlay size={16} aria-hidden="true" />} load={runs} action="Open runs" />
      <SummaryCard {...card} title="Resources" icon={<IconStack2 size={16} aria-hidden="true" />} load={resources} action="Open resources" />
      <SummaryCard {...card} title="Monthly cost" icon={<IconCoin size={16} aria-hidden="true" />} load={cost} action="Open cost" />
      <SummaryCard {...card} title="Drift" icon={<IconArrowsDiff size={16} aria-hidden="true" />} load={drift} action="Review drift" />
      <CloudConnectionsCard token={token} baseUrl={baseUrl} open={open} />
    </OverviewGrid>
  );
}
