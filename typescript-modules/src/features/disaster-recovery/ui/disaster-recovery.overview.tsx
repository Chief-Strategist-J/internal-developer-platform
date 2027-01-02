/**
 * Blueprint: the disaster-recovery overview: cards over the feature's existing read APIs.
 */
"use client";

import { IconClockHour4, IconLifebuoy } from "@tabler/icons-react";
import { SummaryCard, unwrap, type Summary, OverviewGrid } from "../../../shared/ui/watch-card";
import { label, tone } from "../../../shared/utils.plain";
import { DisasterRecoveryHttpAdapter } from "../adapter/disaster-recovery.adapter";

const api = (baseUrl: string) => new DisasterRecoveryHttpAdapter(baseUrl);

async function plans(token: string, baseUrl: string): Promise<Summary> {
  const rows = await unwrap(api(baseUrl).listPlans(token));
  return { unit: "recovery plans", items: rows.map((p) => ({ key: p.id, name: p.planName, state: label(p.status), tone: tone(p.status), value: `${p.primaryRegion} to ${p.drRegion}` })) };
}

async function replication(token: string, baseUrl: string): Promise<Summary> {
  const adapter = api(baseUrl);
  const rows = await unwrap(adapter.listPlans(token));
  // 503 means no replication metric backend is connected, not a failure.
  const lags = await Promise.all(rows.map(async (p) => await unwrap(adapter.getLiveRpo(token, p.publicId)))).catch((e: unknown) => {
    if ((e as { problem?: { status?: number } }).problem?.status === 503) Object.assign(e as Error, { notConfigured: true });
    throw e;
  });
  return {
    unit: "plans measured",
    items: lags.map((l) => ({ key: l.planId, name: l.planName, state: l.withinSla ? "Within target" : "Over target", tone: l.withinSla ? "green" : "red", value: `${l.currentLagSecs} s of ${l.targetRpoSecs} s` }))
  };
}

export function DisasterRecoveryOverview({ token, baseUrl, open }: Readonly<{ token: string; baseUrl: string; open: (featureId: string) => void }>) {
  const card = { token, baseUrl };
  const openConsole = () => open("disaster-recovery");
  return (
    <OverviewGrid>
      <SummaryCard {...card} title="Recovery plans" icon={<IconLifebuoy size={16} aria-hidden="true" />} sub="Primary region to recovery region" load={plans} action="Open console" onAction={openConsole} />
      <SummaryCard {...card} title="Replication lag" icon={<IconClockHour4 size={16} aria-hidden="true" />} sub="Current lag against the recovery point target" load={replication} action="Open console" onAction={openConsole} />
    </OverviewGrid>
  );
}
