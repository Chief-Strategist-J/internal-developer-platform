/**
 * Blueprint: overview of audit counts, recent events and retention.
 * Invariants: only API or saved values are shown; each card loads and fails on its own.
 */
"use client";

import { useCallback } from "react";
import { IconHistory, IconListDetails, IconShieldLock } from "@tabler/icons-react";
import { CardButton, Hero, OverviewGrid, Pill, ShortList, unwrap, useCardLoad, utcDay, utcTime, WatchCard } from "../../../shared/ui/watch-card";
import { PlatformAuditTrailHttpAdapter } from "../adapter/platform-audit-trail.adapter";

export function AuditOverview({ token, baseUrl, open }: Readonly<{ token: string; baseUrl: string; open: (featureId: string) => void }>) {
  const summary = useCardLoad(["platform-audit-trail.overview:1", baseUrl, token].join("|"), useCallback(() => unwrap(new PlatformAuditTrailHttpAdapter(baseUrl).summary(token)), [baseUrl, token]));
  const recent = useCardLoad(["platform-audit-trail.overview:2", baseUrl, token].join("|"), useCallback(() => unwrap(new PlatformAuditTrailHttpAdapter(baseUrl).listEvents(token)), [baseUrl, token]));
  const button = (label: string) => <CardButton onClick={() => open("platform-audit-trail")}>{label}</CardButton>;
  return (
    <OverviewGrid>
      <WatchCard title="Audit events" icon={<IconListDetails size={16} aria-hidden="true" />} load={summary}>
        {(s) => (
          <>
            <Hero value={s.total} caption="events" />
            <ShortList empty="No events yet." rows={(s.categories ?? []).map((c) => ({ key: c.category, label: c.category, value: c.count }))} />
            {button("Open audit log")}
          </>
        )}
      </WatchCard>
      <WatchCard title="Recent events" icon={<IconHistory size={16} aria-hidden="true" />} load={recent} sub={() => "Newest first · times in UTC"}>
        {(page) => (
          <>
            <ShortList empty="No events yet." rows={page.items.map((e) => ({
              key: e.id,
              label: `${e.data.action.verb} ${e.data.target.type}`,
              note: `${utcDay(e.time)} ${utcTime(e.time)} · ${e.data.actor.subject_id}`,
              value: <Pill tone={e.data.outcome.status === "success" ? "green" : "red"}>{e.data.outcome.status}</Pill>
            }))} />
            {button("See all events")}
          </>
        )}
      </WatchCard>
      <WatchCard title="Sensitive and retention" icon={<IconShieldLock size={16} aria-hidden="true" />} load={summary}>
        {(s) => (
          <>
            <Hero value={s.sensitive} caption="sensitive events" />
            <ShortList empty="" rows={[{ key: "retention", label: "Retention", value: s.retentionDays === null ? "Not configured" : `${s.retentionDays} days` }]} />
            {button("Change retention")}
          </>
        )}
      </WatchCard>
    </OverviewGrid>
  );
}
