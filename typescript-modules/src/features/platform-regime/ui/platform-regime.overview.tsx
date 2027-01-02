/**
 * Blueprint: overview of the active regime; a 404 reads Not configured.
 * Invariants: only API or saved values are shown; each card loads and fails on its own.
 */
"use client";

import { useCallback, useState } from "react";
import { IconClockHour4, IconMapPin, IconServer } from "@tabler/icons-react";
import { CreateRecordDialog } from "../../../shared/ui/create-dialog";
import { CardButton, Hero, OverviewGrid, Pill, ShortList, unwrap, useCardLoad, WatchCard } from "../../../shared/ui/watch-card";
import { PlatformRegimeHttpAdapter, type PlatformRegimePolicyRecord } from "../adapter/platform-regime.adapter";

export function RegimeOverview({ token, baseUrl, open }: Readonly<{ token: string; baseUrl: string; open: (featureId: string) => void }>) {
  const load = useCardLoad<PlatformRegimePolicyRecord>(["platform-regime.overview:1", baseUrl, token].join("|"), useCallback(() => unwrap(new PlatformRegimeHttpAdapter(baseUrl).getActiveRegime(token)).catch((e: Error & { status?: number }) => {
    throw e.status === 404 ? Object.assign(e, { notConfigured: true }) : e;
  }), [baseUrl, token]));
  const [creating, setCreating] = useState(false);
  return (
    <OverviewGrid>
      <WatchCard setUp={{ label: "Set up a regime", onClick: () => setCreating(true) }} title="Active regime" icon={<IconMapPin size={16} aria-hidden="true" />} load={load} badge={(r) => <Pill tone={r.status === "ACTIVE" ? "green" : "gray"}>{r.status}</Pill>}>
        {(r) => (
          <>
            <Hero value={r.jurisdiction} caption={`version ${r.version}`} />
            <ShortList empty="" rows={[
              { key: "regions", label: "Data regions", note: (r.dataResidencyRegions ?? []).join(", ") },
              { key: "kms", label: "Key custody", value: r.kmsKeyCustodyMode },
              { key: "audit", label: "Audit retention", value: `${r.auditRetentionDays} days` },
              { key: "tenancy", label: "Tenant isolation", value: r.tenantIsolationMode }
            ]} />
            <CardButton onClick={() => setCreating(true)}>Register a regime</CardButton>
          </>
        )}
      </WatchCard>
      <WatchCard title="Recovery objectives" icon={<IconClockHour4 size={16} aria-hidden="true" />} load={load}>
        {(r) => (
          <>
            <Hero value={`${r.rtoMinutesTier0} min`} caption="tier 0 recovery time" />
            <ShortList empty="" rows={[
              { key: "rpo0", label: "Tier 0 data loss", value: `${r.rpoMinutesTier0} min` },
              { key: "rto1", label: "Tier 1 recovery time", value: `${r.rtoMinutesTier1} min` },
              { key: "rpo1", label: "Tier 1 data loss", value: `${r.rpoMinutesTier1} min` }
            ]} />
            <CardButton onClick={() => open("platform-regime")}>Open regime</CardButton>
          </>
        )}
      </WatchCard>
      <WatchCard title="Topology" icon={<IconServer size={16} aria-hidden="true" />} load={load}>
        {(r) => (
          <>
            <ShortList empty="" rows={[
              { key: "mode", label: "Cluster mode", value: r.clusterMode },
              { key: "primary", label: "Primary regions", value: r.primaryRegionCount },
              { key: "standby", label: "Standby regions", value: r.standbyRegionCount }
            ]} />
            <CardButton onClick={() => open("platform-regime")}>Open regime</CardButton>
          </>
        )}
      </WatchCard>
      {load.notConfigured && <CardButton onClick={() => setCreating(true)}>Register a regime</CardButton>}
      <CreateRecordDialog opened={creating} onClose={() => setCreating(false)} title="Register a regime" path="/api/v1/regimes" token={token} onCreated={load.reload} />
    </OverviewGrid>
  );
}
