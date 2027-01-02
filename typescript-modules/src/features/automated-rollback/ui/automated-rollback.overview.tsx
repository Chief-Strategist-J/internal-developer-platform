/**
 * Blueprint: rollback overview: rollback events and the services they hit.
 */
"use client";

import { IconArrowBackUp, IconBox } from "@tabler/icons-react";
import { SummaryCard, OverviewGrid, unwrap, type OverviewPageProps, utcStamp } from "../../../shared/ui/watch-card";
import { AutomatedRollbackHttpAdapter } from "../adapter/automated-rollback.adapter";

const list = (token: string, baseUrl: string) => unwrap(new AutomatedRollbackHttpAdapter(baseUrl).listRollbacks(token));

const events = async (token: string, baseUrl: string) => {
  const newest = [...await list(token, baseUrl)].sort((a, b) => b.createdAt.localeCompare(a.createdAt));
  return { headline: String(newest.length), unit: "rollbacks", states: newest.map((r) => r.status), items: newest.map((r) => ({ name: r.serviceName, detail: utcStamp(r.createdAt), state: r.status })) };
};

const services = async (token: string, baseUrl: string) => {
  const counts = new Map<string, number>();
  for (const r of await list(token, baseUrl)) counts.set(r.serviceName, (counts.get(r.serviceName) ?? 0) + 1);
  return { headline: String(counts.size), unit: "services rolled back", items: [...counts].sort((a, b) => b[1] - a[1]).map(([label, n]) => ({ name: label, value: String(n) })) };
};

export function RollbackOverview({ token, baseUrl, open }: Readonly<OverviewPageProps>) {
  const card = { token, baseUrl, onAction: () => open("automated-rollback") };
  return (
    <OverviewGrid>
      <SummaryCard {...card} title="Rollback events" icon={<IconArrowBackUp size={16} aria-hidden="true" />} load={events} action="Roll back now" />
      <SummaryCard {...card} title="Affected services" icon={<IconBox size={16} aria-hidden="true" />} load={services} action="Open rollback" />
    </OverviewGrid>
  );
}
