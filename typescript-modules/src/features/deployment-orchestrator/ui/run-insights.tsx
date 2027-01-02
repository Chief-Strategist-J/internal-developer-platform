"use client";

/**
 * What the platform's other features know about one run, read through their list endpoints.
 */
import { useState } from "react";
import { Anchor, Badge, Group, Stack, Table, Text } from "@mantine/core";
import { THEME_STATUS_COLOR, UI_SPACE } from "../../../shared/theme/theme";
import { AppButton } from "../../../shared/ui/action-button";
import { LiveData, type DataSource } from "../../../shared/ui/live-data";
import { NoticeAlert } from "../../../shared/ui/problem-alert";
import type { DeploymentRunModel } from "../models/deployment-orchestrator.model";

interface Insight { label: string; feature: string; sources: readonly DataSource[] }

function Pods({ detail }: Readonly<{ detail: DeploymentRunModel | null }>) {
  if (!detail) return <Text size="sm" c="dimmed">The pods of this run have not been read.</Text>;
  if (detail.pods_unavailable) return <NoticeAlert notice={{ ok: false, text: "The cluster could not be read, so the pods are not known." }} />;
  const pods = detail.pods ?? [];
  if (pods.length === 0) return <Text size="sm" c="dimmed">No pods are running for this deployment.</Text>;
  return (
    <Table.ScrollContainer minWidth={640}>
      <Table aria-label="Pods">
        <Table.Thead><Table.Tr>{["Pod", "Phase", "Ready", "Restarts", "Reason", "Image", "Node"].map((c) => <Table.Th key={c}>{c}</Table.Th>)}</Table.Tr></Table.Thead>
        <Table.Tbody>
          {pods.map((p) => (
            <Table.Tr key={p.name}>
              <Table.Td>{p.name}</Table.Td>
              <Table.Td>{p.phase}</Table.Td>
              <Table.Td><Badge size="xs" variant="light" color={p.ready ? THEME_STATUS_COLOR.ok : THEME_STATUS_COLOR.danger}>{p.ready ? "Ready" : "Not ready"}</Badge></Table.Td>
              <Table.Td className="tabular-nums">{p.restarts}</Table.Td>
              <Table.Td>{p.reason}</Table.Td>
              <Table.Td style={{ overflowWrap: "anywhere" }}>{p.image}</Table.Td>
              <Table.Td>{p.node}</Table.Td>
            </Table.Tr>
          ))}
        </Table.Tbody>
      </Table>
    </Table.ScrollContainer>
  );
}

export function RunInsights({ run, detail, clusterId, token }: Readonly<{ run: DeploymentRunModel; detail: DeploymentRunModel | null; clusterId: string; token: string }>) {
  const [shown, setShown] = useState("");
  const [openedAt] = useState(() => new Date().toISOString());
  const enc = encodeURIComponent;
  const mesh = clusterId ? `/api/v1/clusters/${enc(clusterId)}/mesh/observability` : "";
  const scope = `?namespace=${enc(run.namespace)}&service=${enc(run.service_name)}&from=${enc(run.created_at)}&to=${enc(openedAt)}`;
  const meshSources = (...kinds: [string, string][]) => (mesh ? kinds.map(([kind, label]) => ({ label, path: `${mesh}/${kind}${scope}` })) : []);
  const insights: readonly Insight[] = [
    { label: "Pods", feature: "cluster-overview", sources: [] },
    { label: "Logs", feature: "centralized-observability", sources: [{ label: "Logs", path: `/api/v1/observability/logs?service=${enc(run.service_name)}`, firstPageOnly: true }] },
    { label: "Metrics", feature: "centralized-observability", sources: meshSources(["errors", "Errors"], ["latency", "Latency"], ["traffic", "Traffic"], ["throughput", "Throughput"]) },
    { label: "Traces", feature: "centralized-observability", sources: meshSources(["traces", "Traces"]) },
    { label: "Service level objectives", feature: "slo-management", sources: [{ label: "Service level objectives", path: `/api/v1/slo-management/slos?serviceName=${enc(run.service_name)}`, find: run.service_name }] },
    { label: "Environment", feature: "environment-management", sources: [{ label: "Environments", path: "/v1/environments", find: run.environment }] }
  ];
  const open = insights.find((i) => i.label === shown);

  return (
    <Stack gap={UI_SPACE.sm}>
      <Group gap={UI_SPACE.sm} wrap="wrap">
        {insights.map((i) => (
          <AppButton key={i.label} compact intent={i.label === shown ? "primary" : "secondary"} disabled={i.label !== "Pods" && i.sources.length === 0} aria-pressed={i.label === shown} onClick={() => setShown(i.label === shown ? "" : i.label)}>{i.label}</AppButton>
        ))}
      </Group>
      {!mesh && <Text size="sm" c="dimmed">Choose a cluster to see metrics and traces.</Text>}
      {open && (
        <>
          {open.label === "Pods" ? <Pods detail={detail} /> : <LiveData sources={open.sources} token={token} />}
          <Anchor size="sm" w="fit-content" href={`#${open.feature}`} target="_blank">Open {open.label.toLowerCase()} screen (new tab)</Anchor>
        </>
      )}
    </Stack>
  );
}
