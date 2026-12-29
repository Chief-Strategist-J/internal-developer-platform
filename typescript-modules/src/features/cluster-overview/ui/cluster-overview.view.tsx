"use client";

import { useCallback, useEffect, useState } from "react";
import { Alert, Badge, Code, Collapse, Group, Paper, Stack, Table, Text } from "@mantine/core";
import { toSnapshot, type ClusterApp, type ClusterSnapshot, type InventoryWire } from "../../../shared/cluster-inventory";
import { THEME_STATUS_COLOR, UI_SPACE } from "../../../shared/theme/theme";
import { AppButton } from "../../../shared/ui/action-button";
import { AppSelect } from "../../../shared/ui/inputs";
import { NoticeAlert } from "../../../shared/ui/problem-alert";
import { SectionHeader } from "../../../shared/ui/section-header";
import { TableSkeleton } from "../../../shared/ui/shimmer";
import { SignInRequired } from "../../../shared/ui/sign-in-required";
import { SECTIONS } from "../constants/cluster-overview.constants";
import type { ClusterFocus } from "../models/cluster-overview.model";
import { Hint } from "./cluster-overview.resource";
import { ClusterOverviewShell } from "./cluster-overview.shell";

const SYSTEM_NAMESPACES = new Set([
  "kube-system",
  "kube-public",
  "kube-node-lease",
  "argocd",
  "istio-system",
  "cert-manager",
  "ingress-nginx",
  "monitoring",
  "kube-flannel"
]);

export function splitImageReference(image: string): { repository: string; version: string } {
  const trimmed = image.trim();
  if (!trimmed) return { repository: "—", version: "" };
  const atIdx = trimmed.indexOf("@");
  if (atIdx !== -1) {
    return { repository: trimmed.slice(0, atIdx), version: trimmed.slice(atIdx + 1) };
  }
  const slashIdx = trimmed.lastIndexOf("/");
  const colonIdx = trimmed.indexOf(":", slashIdx + 1);
  if (colonIdx !== -1) {
    return { repository: trimmed.slice(0, colonIdx), version: trimmed.slice(colonIdx + 1) };
  }
  return { repository: trimmed, version: "" };
}

export function partitionClusterApps(apps: ClusterApp[]): { deployed: ClusterApp[]; system: ClusterApp[] } {
  const deployed: ClusterApp[] = [];
  const system: ClusterApp[] = [];
  for (const app of apps) {
    if (app.managed && !SYSTEM_NAMESPACES.has(app.namespace)) {
      deployed.push(app);
    } else {
      system.push(app);
    }
  }
  return { deployed, system };
}

export function ImageSummaryTable({ apps, repos }: { apps: ClusterApp[]; repos: Record<string, string> }) {
  return (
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
          {apps.map((a) => {
            const img = splitImageReference(a.image);
            return (
              <Table.Tr key={`${a.namespace}/${a.name}`}>
                <Table.Td>
                  <Text size="sm" fw={600}>{a.name}</Text>
                  <Text size="xs" c="dimmed">{a.namespace}</Text>
                </Table.Td>
                <Table.Td>
                  <Group gap={6} wrap="wrap" align="center">
                    <Code className="tabular-nums">{img.repository}</Code>
                    {img.version && (
                      <Badge size="xs" variant="light" color="gray" className="tabular-nums">
                        {img.version}
                      </Badge>
                    )}
                  </Group>
                </Table.Td>
                <Table.Td ta="right">
                  <Badge size="xs" color={a.ready >= a.desired && a.desired > 0 ? "green" : "red"} variant="light" className="tabular-nums">
                    {a.ready}/{a.desired}
                  </Badge>
                </Table.Td>
                <Table.Td>
                  {a.managed ? (
                    <Badge size="xs" color="green" variant="light">Deployed by platform</Badge>
                  ) : (
                    <Badge size="xs" color="gray" variant="light">Outside the platform</Badge>
                  )}
                </Table.Td>
                <Table.Td>
                  <Text size="sm" className="tabular-nums">
                    {a.repositoryId || a.ref || a.commitSha
                      ? [repos[a.repositoryId] ?? a.repositoryId, a.ref, a.commitSha.slice(0, 8)].filter(Boolean).join(" @ ")
                      : "Not recorded"}
                  </Text>
                </Table.Td>
              </Table.Tr>
            );
          })}
        </Table.Tbody>
      </Table>
    </Table.ScrollContainer>
  );
}

interface Props { token: string; baseUrl: string; repositoryNames: (token: string) => Promise<Record<string, string>>; focus?: ClusterFocus | null; onSignIn?: () => void }

function ApplicationsPanel({ token, baseUrl, repositoryNames, onSignIn }: Props) {
  const [snapshot, setSnapshot] = useState<ClusterSnapshot | null>(null);
  const [repos, setRepos] = useState<Record<string, string>>({});
  const [namespace, setNamespace] = useState<string | null>(null);
  const [showSystem, setShowSystem] = useState(false);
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
  const { deployed, system } = partitionClusterApps(apps);
  return (
    <Paper withBorder p={UI_SPACE.lg} w="100%">
      <Stack gap={UI_SPACE.lg}>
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
        {error && <NoticeAlert notice={{ ok: false, text: error }} onClose={() => setError("")} />}
        {snapshot?.truncated && <Alert color={THEME_STATUS_COLOR.pending} role="status">The cluster has more applications than one page shows.</Alert>}
        {busy && !snapshot ? (
          <TableSkeleton rows={4} columns={5} />
        ) : (
          <>
            {apps.length > 0 && (
              <Stack gap={UI_SPACE.sm}>
                <Group gap={UI_SPACE.sm} align="center" wrap="wrap">
                  <Text size="sm" fw={600}>Deployed images</Text>
                  <Badge size="sm" variant="light" color={THEME_STATUS_COLOR.ok} className="tabular-nums">{deployed.length}</Badge>
                  <Badge size="xs" variant="light" color={THEME_STATUS_COLOR.ok}>Deployed by platform</Badge>
                </Group>
                {deployed.length > 0 ? (
                  <ImageSummaryTable apps={deployed} repos={repos} />
                ) : (
                  <Alert variant="light" color={THEME_STATUS_COLOR.neutral}>
                    No platform-deployed applications{namespace ? " in this namespace" : " yet"}.
                  </Alert>
                )}
              </Stack>
            )}
            {system.length > 0 && (
              <Stack gap={UI_SPACE.sm}>
                <Group justify="space-between" align="center" wrap="wrap" gap={UI_SPACE.sm}>
                  <Group gap={UI_SPACE.sm} align="center" wrap="wrap">
                    <Text size="sm" fw={600} c="dimmed">System &amp; infrastructure images</Text>
                    <Badge size="sm" variant="light" color={THEME_STATUS_COLOR.neutral} className="tabular-nums">{system.length}</Badge>
                  </Group>
                  <AppButton compact intent="subtle" onClick={() => setShowSystem((prev) => !prev)}>
                    {showSystem ? "Hide system images" : "Show system images"}
                  </AppButton>
                </Group>
                <Collapse in={showSystem}>
                  <ImageSummaryTable apps={system} repos={repos} />
                </Collapse>
              </Stack>
            )}
          </>
        )}
        {snapshot && apps.length === 0 && <Alert variant="light" color={THEME_STATUS_COLOR.neutral}>No applications match the selected namespace.</Alert>}
      </Stack>
    </Paper>
  );
}

export function ClusterOverviewView(props: Props) {
  return <ClusterOverviewShell token={props.token} baseUrl={props.baseUrl} focus={props.focus} onSignIn={props.onSignIn} applications={<ApplicationsPanel {...props} />} />;
}
