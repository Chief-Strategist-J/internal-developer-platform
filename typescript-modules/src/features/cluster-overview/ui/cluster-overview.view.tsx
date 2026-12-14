"use client";

import React, { useCallback, useEffect, useState } from "react";
import { Alert, Badge, Button, Code, Group, Paper, Select, Stack, Table, Text, Title } from "@mantine/core";
import { toSnapshot, type ClusterSnapshot, type InventoryWire } from "../../../shared/cluster-inventory";

interface Props { token: string; baseUrl: string; repositoryNames: (token: string) => Promise<Record<string, string>> }

export function ClusterOverviewView({ token, baseUrl, repositoryNames }: Props) {
  const [snapshot, setSnapshot] = useState<ClusterSnapshot | null>(null);
  const [repos, setRepos] = useState<Record<string, string>>({});
  const [namespace, setNamespace] = useState<string | null>(null);
  const [error, setError] = useState("");
  const [busy, setBusy] = useState(false);

  const load = useCallback(async (hard = false) => {
    if (!token) return;
    setBusy(true);
    const res = await fetch(`${baseUrl}/api/v1/deployments/workloads${hard ? "?refresh=hard" : ""}`, { headers: { Authorization: `Bearer ${token}` }, cache: "no-store" }).catch(() => null);
    const body = await res?.json().catch(() => null);
    if (res?.ok) { setSnapshot(toSnapshot(body.data as InventoryWire)); setError(""); } else setError(body?.detail ?? "The cluster could not be read.");
    setRepos(await repositoryNames(token));
    setBusy(false);
  }, [token, baseUrl, repositoryNames]);

  useEffect(() => { void load(); }, [load]);

  if (!token) return <Text size="sm" c="dimmed">Sign in to see the cluster.</Text>;
  const apps = (snapshot?.apps ?? []).filter((a) => !namespace || a.namespace === namespace);
  return (
    <Paper withBorder p="md">
      <Stack gap="sm">
        <Group justify="space-between" wrap="wrap" gap="sm">
          <Title order={4}>{snapshot ? `${snapshot.apps.length} applications on ${snapshot.cluster}` : "Cluster"}</Title>
          <Group wrap="wrap" gap="xs">
            <Select w={{ base: "100%", sm: 200 }} aria-label="Namespace" placeholder="All namespaces" clearable data={snapshot?.namespaces ?? []} value={namespace} onChange={setNamespace} />
            <Button variant="default" loading={busy} onClick={() => void load()}>Refresh</Button>
            <Button variant="light" loading={busy} onClick={() => void load(true)}>Hard refresh</Button>
          </Group>
        </Group>
        {snapshot && <Text size="xs" c="dimmed" style={{ fontVariantNumeric: "tabular-nums" }}>Cluster scanned {new Date(snapshot.scannedAt).toLocaleString()}. Saved for 24 hours; Hard refresh scans again now.</Text>}
        {error && <Alert color="red">{error}</Alert>}
        {snapshot?.truncated && <Alert color="yellow">The cluster has more applications than one page shows.</Alert>}
        <Table.ScrollContainer minWidth={900}>
          <Table striped>
            <Table.Thead><Table.Tr><Table.Th>Application</Table.Th><Table.Th>Image</Table.Th><Table.Th ta="right">Ready</Table.Th><Table.Th>Deployed by</Table.Th><Table.Th>Code</Table.Th></Table.Tr></Table.Thead>
            <Table.Tbody>
              {apps.map((a) => (
                <Table.Tr key={`${a.namespace}/${a.name}`}>
                  <Table.Td><Text size="sm" fw={600}>{a.name}</Text><Text size="xs" c="dimmed">{a.namespace}</Text></Table.Td>
                  <Table.Td><Code style={{ fontVariantNumeric: "tabular-nums" }}>{a.image}</Code></Table.Td>
                  <Table.Td ta="right"><Badge size="xs" color={a.ready >= a.desired && a.desired > 0 ? "green" : "red"} variant="light" style={{ fontVariantNumeric: "tabular-nums" }}>{a.ready}/{a.desired}</Badge></Table.Td>
                  <Table.Td><Text size="xs">{a.managed ? "This platform" : "Outside the platform"}</Text></Table.Td>
                  <Table.Td><Text size="xs" style={{ fontVariantNumeric: "tabular-nums" }}>{a.repositoryId || a.ref || a.commitSha ? [repos[a.repositoryId] ?? a.repositoryId, a.ref, a.commitSha.slice(0, 8)].filter(Boolean).join(" @ ") : "Not recorded"}</Text></Table.Td>
                </Table.Tr>
              ))}
            </Table.Tbody>
          </Table>
        </Table.ScrollContainer>
        {snapshot && apps.length === 0 && <Alert variant="light" color="gray">No applications match the selected namespace.</Alert>}
      </Stack>
    </Paper>
  );
}
