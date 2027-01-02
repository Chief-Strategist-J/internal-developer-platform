/**
 * Blueprint: release strategy overview: rollouts and rollout plans.
 */
"use client";

import { IconGitBranch, IconListDetails } from "@tabler/icons-react";
import { SummaryCard, OverviewGrid, unwrap, type OverviewPageProps } from "../../../shared/ui/watch-card";
import { word } from "../../../shared/utils.plain";
import { DeploymentStrategiesHttpAdapter } from "../adapter/deployment-strategies.adapter";

const rollouts = async (token: string, baseUrl: string) => {
  const list = await unwrap(new DeploymentStrategiesHttpAdapter(baseUrl).listRollouts(token));
  return { headline: String(list.length), unit: "rollouts", states: list.map((r) => r.status), items: list.map((r) => ({ name: r.workloadId, value: `${r.currentWeightPct}%`, state: r.status })) };
};

const plans = async (token: string, baseUrl: string) => {
  const list = await unwrap(new DeploymentStrategiesHttpAdapter(baseUrl).listPlans(token));
  return { headline: String(list.length), unit: "rollout plans", items: list.map((p) => ({ name: p.name, detail: word(p.strategyType), value: `${p.steps.length} steps` })) };
};

export function StrategiesOverview({ token, baseUrl, open }: Readonly<OverviewPageProps>) {
  const card = { token, baseUrl, onAction: () => open("deployment-strategies") };
  return (
    <OverviewGrid>
      <SummaryCard {...card} title="Rollouts" icon={<IconGitBranch size={16} aria-hidden="true" />} load={rollouts} action="Open rollouts" />
      <SummaryCard {...card} title="Rollout plans" icon={<IconListDetails size={16} aria-hidden="true" />} load={plans} action="Manage plans" />
    </OverviewGrid>
  );
}
