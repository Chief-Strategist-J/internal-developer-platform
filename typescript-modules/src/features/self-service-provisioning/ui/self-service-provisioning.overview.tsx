/**
 * Blueprint: overview of clusters, their posture and the Google Cloud connection.
 * Invariants: only API or saved values are shown; each card loads and fails on its own.
 */
"use client";

import { useCallback, useState } from "react";
import { IconCloud, IconServer, IconShieldCheck } from "@tabler/icons-react";
import { CreateRecordDialog } from "../../../shared/ui/create-dialog";
import { CardButton, Hero, OverviewGrid, Pill, Segments, ShortList, unwrap, useCardLoad, WatchCard, type Tone } from "../../../shared/ui/watch-card";
import { SelfServiceProvisioningHttpAdapter, type ClusterStatus } from "../adapter/self-service-provisioning.adapter";

const STATUS: Record<ClusterStatus, Tone> = { READY: "green", PROVISIONING: "blue", DEGRADED: "yellow", NON_COMPLIANT: "yellow", FAILED: "red" };

export function SelfServiceOverview({ token, baseUrl, open }: Readonly<{ token: string; baseUrl: string; open: (featureId: string) => void }>) {
  const clusters = useCardLoad(["self-service-provisioning.overview:1", baseUrl, token].join("|"), useCallback(() => unwrap(new SelfServiceProvisioningHttpAdapter(baseUrl).listClusters(token)), [baseUrl, token]));
  const gcp = useCardLoad(["self-service-provisioning.overview:2", baseUrl, token].join("|"), useCallback(async () => {
    const connection = await unwrap(new SelfServiceProvisioningHttpAdapter(baseUrl).getGcpConnection(token));
    if (!connection) throw Object.assign(new Error("No Google Cloud connection is saved. Enter the project ID, API base URL and credential with Connect Google Cloud."), { notConfigured: true });
    return connection;
  }, [baseUrl, token]));
  const [creating, setCreating] = useState(false);
  return (
    <OverviewGrid>
      <WatchCard title="Clusters" icon={<IconServer size={16} aria-hidden="true" />} load={clusters}>
        {(list) => (
          <>
            <Hero value={`${list.filter((c) => c.status === "READY").length} of ${list.length}`} caption="clusters ready" />
            <Segments parts={Object.entries(STATUS).map(([label, tone]) => ({ label, tone, count: list.filter((c) => c.status === label).length }))} />
            <ShortList empty="No clusters yet." rows={list.map((c) => ({ key: c.spec.clusterId, label: c.spec.clusterId, note: `${c.spec.projectId} · ${c.spec.location}`, value: <Pill tone={STATUS[c.status] ?? "gray"}>{c.status}</Pill> }))} />
            <CardButton onClick={() => setCreating(true)}>Provision a cluster</CardButton>
          </>
        )}
      </WatchCard>
      <WatchCard title="Security posture" icon={<IconShieldCheck size={16} aria-hidden="true" />} load={clusters}>
        {(list) => (
          <>
            <Hero value={list.length ? `${list.filter((c) => c.posture?.compliant).length} of ${list.length}` : "Unknown"} caption="clusters compliant" />
            <ShortList empty="No failed checks reported." rows={list.flatMap((c) => (c.posture?.checks ?? []).filter((k) => !k.passed).map((k) => ({ key: `${c.spec.clusterId}-${k.controlId}`, label: k.description, note: c.spec.clusterId })))} />
            <CardButton onClick={() => open("self-service-provisioning")}>Open provisioning</CardButton>
          </>
        )}
      </WatchCard>
      <WatchCard setUp={{ label: "Connect Google Cloud", onClick: () => open("self-service-provisioning") }} title="Google Cloud connection" icon={<IconCloud size={16} aria-hidden="true" />} load={gcp}>
        {(c) => (
          <>
            <ShortList empty="" rows={[{ key: "project", label: "Project", value: c.projectId }, { key: "api", label: "API", note: c.apiBaseUrl }]} />
            <CardButton onClick={() => open("self-service-provisioning")}>Edit connection</CardButton>
          </>
        )}
      </WatchCard>
      <CreateRecordDialog opened={creating} onClose={() => setCreating(false)} title="Provision a cluster" path="/api/v1/clusters" token={token} onCreated={clusters.reload} />
    </OverviewGrid>
  );
}
