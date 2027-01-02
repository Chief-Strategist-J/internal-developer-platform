/**
 * Blueprint: overview of registered services, their owners and domains.
 * Invariants: only API or saved values are shown; each card loads and fails on its own.
 */
"use client";

import { useCallback, useState } from "react";
import { IconRocket, IconUsers, IconWorld } from "@tabler/icons-react";
import { CreateRecordDialog } from "../../../shared/ui/create-dialog";
import { CardButton, countBy, Hero, OverviewGrid, Pill, Segments, ShortList, unwrap, useCardLoad, WatchCard, type Tone } from "../../../shared/ui/watch-card";
import { ServiceCatalogHttpAdapter } from "../adapter/service-catalog.adapter";
import type { NetworkDomainModel } from "../models/service-catalog.domains.model";
import type { ServiceDescriptorModel } from "../models/service-catalog.model";

const LIFECYCLE: Record<ServiceDescriptorModel["lifecycle"], Tone> = { production: "green", staging: "blue", experimental: "yellow", deprecated: "gray" };

export function ServiceCatalogOverview({ token, baseUrl, open }: Readonly<{ token: string; baseUrl: string; open: (featureId: string) => void }>) {
  const services = useCardLoad(["service-catalog.overview:1", baseUrl, token].join("|"), useCallback(() => unwrap(new ServiceCatalogHttpAdapter(baseUrl).listServices(token)), [baseUrl, token]));
  const domains = useCardLoad(["service-catalog.overview:2", baseUrl, token].join("|"), useCallback(async () => ((await unwrap(new ServiceCatalogHttpAdapter(baseUrl).read("/api/v1/domains", token))) ?? []) as NetworkDomainModel[], [baseUrl, token]));
  const [creating, setCreating] = useState(false);
  return (
    <OverviewGrid>
      <WatchCard title="Services" icon={<IconRocket size={16} aria-hidden="true" />} load={services}>
        {(list) => (
          <>
            <Hero value={list.length} caption="registered services" />
            <Segments parts={Object.entries(LIFECYCLE).map(([label, tone]) => ({ label, tone, count: list.filter((s) => s.lifecycle === label).length }))} />
            <ShortList empty="No services yet." rows={list.map((s) => ({ key: s.id, label: s.name, note: s.owner, value: <Pill tone={LIFECYCLE[s.lifecycle] ?? "gray"}>{s.lifecycle}</Pill> }))} />
            <CardButton onClick={() => setCreating(true)}>Register a service</CardButton>
          </>
        )}
      </WatchCard>
      <WatchCard title="Owners" icon={<IconUsers size={16} aria-hidden="true" />} load={services}>
        {(list) => {
          const owners = [...countBy(list, (s) => s.owner)].sort((a, b) => b[1] - a[1]);
          return (
            <>
              <Hero value={owners.length} caption="owning teams" />
              <ShortList empty="No owners yet." rows={owners.map(([owner, count]) => ({ key: owner, label: owner, value: count }))} />
              <CardButton onClick={() => open("service-catalog")}>Open catalog</CardButton>
            </>
          );
        }}
      </WatchCard>
      <WatchCard title="Domains" icon={<IconWorld size={16} aria-hidden="true" />} load={domains}>
        {(list) => (
          <>
            <Hero value={list.length} caption="domains" />
            <ShortList empty="No domains yet." rows={list.map((d) => ({ key: d.id, label: d.hostname, note: d.environment, value: <Pill tone="gray">{d.status}</Pill> }))} />
            <CardButton onClick={() => open("service-catalog")}>Manage domains</CardButton>
          </>
        )}
      </WatchCard>
      <CreateRecordDialog opened={creating} onClose={() => setCreating(false)} title="Register a service" path="/api/v1/services" token={token} onCreated={services.reload} />
    </OverviewGrid>
  );
}
