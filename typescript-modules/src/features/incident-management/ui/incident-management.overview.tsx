/**
 * Blueprint: overview of active incidents, on call, all incidents and handoffs.
 * Invariants: only API or saved values are shown; each card loads and fails on its own.
 */
"use client";

import { useCallback } from "react";
import { IconArrowsExchange, IconChartBar } from "@tabler/icons-react";
import { allPages } from "../../../shared/utils.pages";
import { CardButton, Hero, OverviewGrid, Pill, Segments, ShortList, unwrap, useCardLoad, utcDay, WatchCard, type Tone } from "../../../shared/ui/watch-card";
import { IncidentManagementHttpAdapter } from "../adapter/incident-management.adapter";
import { INCIDENT_SEVERITIES, type IncidentSeverity } from "../models/incident-management.model";
import { OncallCard } from "./oncall.card";
import { ActiveIncidentsCard } from "./overview-incidents.card";

const SEVERITY: Record<IncidentSeverity, Tone> = { sev1: "red", sev2: "red", sev3: "yellow", sev4: "gray" };

export function IncidentOverviewPage({ token, baseUrl, open }: Readonly<{ token: string; baseUrl: string; open: (featureId: string) => void }>) {
  const incidents = useCardLoad(["incident-management.overview:1", baseUrl, token].join("|"), useCallback(async () => (await unwrap(allPages((cursor) => new IncidentManagementHttpAdapter(baseUrl).listIncidents(token, { cursor })))).items, [baseUrl, token]));
  const handoffs = useCardLoad(["incident-management.overview:2", baseUrl, token].join("|"), useCallback(async () => (await unwrap(allPages((cursor) => new IncidentManagementHttpAdapter(baseUrl).listHandoffs(token, { cursor })))).items, [baseUrl, token]));
  const show = () => open("incident-management");
  return (
    <OverviewGrid>
      <ActiveIncidentsCard token={token} baseUrl={baseUrl} onOpen={show} />
      <OncallCard token={token} baseUrl={baseUrl} onOpen={show} />
      <WatchCard title="All incidents" icon={<IconChartBar size={16} aria-hidden="true" />} load={incidents}>
        {(list) => (
          <>
            <Hero value={list.length} caption="incidents recorded" />
            <Segments parts={INCIDENT_SEVERITIES.map((s) => ({ label: s.toUpperCase(), tone: SEVERITY[s], count: list.filter((i) => i.severity === s).length }))} />
            <ShortList empty="No incidents recorded." rows={[...list].sort((a, b) => b.openedAt.localeCompare(a.openedAt)).map((i) => ({
              key: i.incidentId, label: i.title, note: `${i.service} · ${utcDay(i.openedAt)}`, value: <Pill tone={i.state === "resolved" ? "green" : SEVERITY[i.severity]}>{i.state.replaceAll("_", " ")}</Pill>
            }))} />
            <CardButton onClick={show}>Open incidents</CardButton>
          </>
        )}
      </WatchCard>
      <WatchCard title="Handoffs" icon={<IconArrowsExchange size={16} aria-hidden="true" />} load={handoffs}>
        {(list) => (
          <>
            <Hero value={list.filter((h) => h.state === "submitted").length} caption="waiting for acceptance" />
            <ShortList empty="No handoffs yet." rows={[...list].sort((a, b) => b.createdAt.localeCompare(a.createdAt)).map((h) => ({
              key: h.handoffId, label: `${h.notes?.length ?? 0} notes`, note: utcDay(h.createdAt), value: <Pill tone={h.state === "accepted" ? "green" : "yellow"}>{h.state}</Pill>
            }))} />
            <CardButton onClick={show}>Open handoffs</CardButton>
          </>
        )}
      </WatchCard>
    </OverviewGrid>
  );
}
