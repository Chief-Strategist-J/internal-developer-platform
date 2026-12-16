"use client";

import React, { useCallback, useEffect, useState } from "react";
import { Alert, Badge, Code, Group, Paper, Stack, Table, Text } from "@mantine/core";
import { toSnapshot, type ClusterSnapshot, type InventoryWire } from "../../../shared/cluster-inventory";
import { AppButton } from "../../../shared/ui/action-button";
import { AppSelect } from "../../../shared/ui/inputs";
import { SectionHeader } from "../../../shared/ui/section-header";
import { TableSkeleton } from "../../../shared/ui/shimmer";
import { SignInRequired } from "../../../shared/ui/sign-in-required";
import { SECTIONS } from "../constants/cluster-overview.constants";
import type { ClusterFocus } from "../models/cluster-overview.model";
import { Hint } from "./cluster-overview.resource";
import { ClusterOverviewShell } from "./cluster-overview.shell";

interface Props { token: string; baseUrl: string; repositoryNames: (token: string) => Promise<Record<string, string>>; focus?: ClusterFocus | null; onSignIn?: () => void }

function ApplicationsPanel({ token, baseUrl, repositoryNames, onSignIn }: Props) {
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

  if (!token) return <SignInRequired title="Sign in to see the cluster" onSignIn={onSignIn ?? (() => undefined)} />;
  const apps = (snapshot?.apps ?? []).filter((a) => !namespace || a.namespace === namespace);
  return (
    <Paper withBorder p={16} w="100%">
      <Stack gap={8}>
        <SectionHeader
          title={snapshot ? `Applications on ${snapshot.cluster}` : "Cluster"}
          count={snapshot ? apps.length : undefined}
          badge={<Hint id="apps" subject={SECTIONS.apps} />}
          subtitle={snapshot ? `Cluster scanned ${new Date(snapshot.scannedAt).toLocaleString()}. Saved for 24 hours; Hard refresh scans again now.` : undefined}
          actions={
            <Group wrap="wrap" gap={8}>
              <AppSelect searchable w={{ base: "100%", sm: 320 }} aria-label="Namespace" placeholder="All namespaces" clearable data={snapshot?.namespaces ?? []} value={namespace} onChange={setNamespace} />
              <AppButton compact intent="secondary" loading={busy} onClick={() => void load()}>Refresh</AppButton>
              <AppButton compact intent="subtle" loading={busy} onClick={() => void load(true)}>Hard refresh</AppButton>
            </Group>
          }
        />
        {error && <Alert p={8} color="red">{error}</Alert>}
        {snapshot?.truncated && <Alert p={8} color="yellow">The cluster has more applications than one page shows.</Alert>}
        {busy && !snapshot ? (
          <TableSkeleton rows={4} columns={5} />
        ) : (
          <Table.ScrollContainer minWidth={900}>
            <Table striped highlightOnHover fz="sm" verticalSpacing={8}>
              <Table.Thead>
                <Table.Tr>
                  <Table.Th>Application</Table.Th>
                  <Table.Th>Image</Table.Th>
                  <Table.Th ta="right">Ready</Table.Th>
                  <Table.Th>Deployed by</Table.Th>
                  <Table.Th>Code</Table.Th>
                </Table.Tr>
              </Table.Thead>
              <Table.Tbody>
                {apps.map((a) => (
                  <Table.Tr key={`${a.namespace}/${a.name}`}>
                    <Table.Td><Text size="sm" fw={600}>{a.name}</Text><Text size="xs" c="dimmed">{a.namespace}</Text></Table.Td>
                    <Table.Td><Code className="tabular-nums">{a.image}</Code></Table.Td>
                    <Table.Td ta="right"><Badge size="xs" color={a.ready >= a.desired && a.desired > 0 ? "green" : "red"} variant="light" className="tabular-nums">{a.ready}/{a.desired}</Badge></Table.Td>
                    <Table.Td><Text size="sm">{a.managed ? "This platform" : "Outside the platform"}</Text></Table.Td>
                    <Table.Td><Text size="sm" className="tabular-nums">{a.repositoryId || a.ref || a.commitSha ? [repos[a.repositoryId] ?? a.repositoryId, a.ref, a.commitSha.slice(0, 8)].filter(Boolean).join(" @ ") : "Not recorded"}</Text></Table.Td>
                  </Table.Tr>
                ))}
              </Table.Tbody>
            </Table>
          </Table.ScrollContainer>
        )}
        {snapshot && apps.length === 0 && <Alert p={8} variant="light" color="gray">No applications match the selected namespace.</Alert>}
      </Stack>
    </Paper>
  );
}

export function ClusterOverviewView(props: Props) {
  return <ClusterOverviewShell token={props.token} baseUrl={props.baseUrl} focus={props.focus} onSignIn={props.onSignIn} applications={<ApplicationsPanel {...props} />} />;
}
