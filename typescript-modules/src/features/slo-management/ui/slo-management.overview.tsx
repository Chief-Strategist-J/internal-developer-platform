/**
 * Blueprint: overview of error budget, objectives and the latest monthly scorecard.
 * Invariants: only API or saved values are shown; each card loads and fails on its own.
 */
"use client";

import { useCallback } from "react";
import { IconReportAnalytics, IconTargetArrow } from "@tabler/icons-react";
import { allPages } from "../../../shared/utils.pages";
import { CardButton, Hero, OverviewGrid, Pill, Segments, ShortList, unwrap, useCardLoad, utcDay, WatchCard, type Tone } from "../../../shared/ui/watch-card";
import { SloManagementHttpAdapter, type SLOStatus } from "../adapter/slo-management.adapter";
import { ErrorBudgetCard } from "./budget.card";

const STATUS: Record<SLOStatus, Tone> = { ACTIVE: "green", FROZEN: "red", DRAFT: "yellow", RETIRED: "gray" };

export function SloOverview({ token, baseUrl, open }: Readonly<{ token: string; baseUrl: string; open: (featureId: string) => void }>) {
  const slos = useCardLoad(["slo-management.overview:1", baseUrl, token].join("|"), useCallback(async () => (await unwrap(allPages((cursor) => new SloManagementHttpAdapter(baseUrl).listSLOs(token, { cursor })))).items, [baseUrl, token]));
  const cards = useCardLoad(["slo-management.overview:2", baseUrl, token].join("|"), useCallback(async () => (await unwrap(allPages((cursor) => new SloManagementHttpAdapter(baseUrl).listScorecards(token, cursor)))).items, [baseUrl, token]));
  return (
    <OverviewGrid>
      <ErrorBudgetCard token={token} baseUrl={baseUrl} onOpen={() => open("slo-management")} />
      <WatchCard title="Objectives" icon={<IconTargetArrow size={16} aria-hidden="true" />} load={slos}>
        {(list) => (
          <>
            <Hero value={list.length} caption="SLOs" />
            <Segments parts={Object.entries(STATUS).map(([label, tone]) => ({ label, tone, count: list.filter((s) => s.status === label).length }))} />
            <ShortList empty="No SLOs yet." rows={list.map((s) => ({ key: s.id, label: s.name, note: s.serviceName, value: <Pill tone={STATUS[s.status] ?? "gray"}>{s.status}</Pill> }))} />
            <CardButton onClick={() => open("slo-management")}>Manage SLOs</CardButton>
          </>
        )}
      </WatchCard>
      <WatchCard title="Monthly scorecard" icon={<IconReportAnalytics size={16} aria-hidden="true" />} load={cards}>
        {(list) => {
          const latest = [...list].sort((a, b) => b.periodMonth.localeCompare(a.periodMonth))[0];
          return (
            <>
              <Hero value={latest ? `${latest.metCount} of ${latest.serviceCount}` : "Unknown"} caption={latest ? `services met, ${latest.periodMonth}` : "no scorecard yet"} />
              <ShortList empty="No scorecard yet." rows={(latest?.entries ?? []).map((e) => ({ key: e.sloId, label: e.serviceName, note: e.sloName, value: e.rating }))} />
              {latest && <div className="watch-sub">Generated {utcDay(latest.generatedAt)}</div>}
              <CardButton onClick={() => open("slo-management")}>Open scorecards</CardButton>
            </>
          );
        }}
      </WatchCard>
    </OverviewGrid>
  );
}
