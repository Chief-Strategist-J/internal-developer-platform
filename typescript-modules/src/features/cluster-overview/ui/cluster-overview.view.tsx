"use client";

import React, { useCallback, useEffect, useState } from "react";
import { Alert, Badge, Button, Group, Select, Stack, Table, Text, Title } from "@mantine/core";
import { toSnapshot, type ClusterSnapshot, type InventoryWire } from "../../../shared/cluster-inventory";

interface Props { token: string; baseUrl: string; repositoryNames: (token: string) => Promise<Record<string, string>> }

export function ClusterOverviewView({ token, baseUrl, repositoryNames }: Props) {
  const [snapshot, setSnapshot] = useState<ClusterSnapshot | null>(null);
  const [repos, setRepos] = useState<Record<string, string>>({});
  const [namespace, setNamespace] = useState<string | null>(null);
  const [error, setError] = useState("");
  const [busy, setBusy] = useState(false);

  const load = useCallback(async () => {
    if (!token) return;
    setBusy(true);
    const res = await fetch(`${baseUrl}/api/v1/deployments/workloads`, { headers: { Authorization: `Bearer ${token}` }, cache: "no-store" }).catch(() => null);
    const body = await res?.json().catch(() => null);
    if (res?.ok) { setSnapshot(toSnapshot(body.data as InventoryWire)); setError(""); } else setError(body?.detail ?? "The cluster could not be read.");
    setRepos(await repositoryNames(token));
    setBusy(false);
  }, [token, baseUrl, repositoryNames]);

  useEffect(() => { void load(); }, [load]);

  if (!token) return <Text size="sm" c="dimmed">Sign in to see the cluster.</Text>;
  const apps = (snapshot?.apps ?? []).filter((a) => !namespace || a.namespace === namespace);
  return (
    <Stack>
      <Group justify="space-between">
        <Title order={4}>{snapshot ? `${snapshot.apps.length} applications on ${snapshot.cluster}` : "Cluster"}</Title>
        <Group>
          <Select aria-label="Namespace" placeholder="All namespaces" clearable data={snapshot?.namespaces ?? []} value={namespace} onChange={setNamespace} />
          <Button variant="default" loading={busy} onClick={() => void load()}>Refresh</Button>
        </Group>
      </Group>
      {error && <Alert color="red">{error}</Alert>}
      {snapshot?.truncated && <Alert color="yellow">The cluster has more applications than one page shows.</Alert>}
      <Table.ScrollContainer minWidth={900}>
        <Table striped>
          <Table.Thead><Table.Tr><Table.Th>Application</Table.Th><Table.Th>Image</Table.Th><Table.Th>Ready</Table.Th><Table.Th>Deployed by</Table.Th><Table.Th>Code</Table.Th></Table.Tr></Table.Thead>
          <Table.Tbody>
            {apps.map((a) => (
              <Table.Tr key={`${a.namespace}/${a.name}`}>
                <Table.Td><Text size="sm" fw={600}>{a.name}</Text><Text size="xs" c="dimmed">{a.namespace}</Text></Table.Td>
                <Table.Td><Text size="xs" ff="monospace">{a.image}</Text></Table.Td>
                <Table.Td><Badge color={a.ready >= a.desired && a.desired > 0 ? "green" : "red"} variant="light">{a.ready}/{a.desired}</Badge></Table.Td>
                <Table.Td><Text size="xs">{a.managed ? "This platform" : "Outside the platform"}</Text></Table.Td>
                <Table.Td><Text size="xs">{a.repositoryId || a.ref || a.commitSha ? [repos[a.repositoryId] ?? a.repositoryId, a.ref, a.commitSha.slice(0, 8)].filter(Boolean).join(" @ ") : "Not recorded"}</Text></Table.Td>
              </Table.Tr>
            ))}
          </Table.Tbody>
        </Table>
      </Table.ScrollContainer>
    </Stack>
  );
}
