"use client";

import React, { useCallback, useEffect, useMemo, useState } from "react";
import { FIELD_RULES } from "../../../shared/field-rules";
import { Alert, Badge, Code, Group, Paper, SimpleGrid, Stack, Table, Text } from "@mantine/core";
import { AppButton } from "../../../shared/ui/action-button";
import { AppSelect, AppSwitch, AppTextInput } from "../../../shared/ui/inputs";
import { NoticeAlert } from "../../../shared/ui/problem-alert";
import { RefInput } from "../../../shared/ui/ref-input";
import { SectionHeader } from "../../../shared/ui/section-header";
import { SignInRequired } from "../../../shared/ui/sign-in-required";
import {
  ClusterRing,
  DetailedDriftReportModel,
  FleetRolloutResultModel,
  GitOpsReconciliationHttpAdapter,
  HealthStatus,
  ReconciliationRecordModel,
  SyncPhase
} from "../adapter/gitops-reconciliation.adapter";
import { GitOpsWebhookSecretPanel } from "./gitops-webhook-secret";

const PHASE_COLORS: Record<SyncPhase, string> = {
  PENDING: "gray",
  SYNCING: "olive",
  SYNCED: "green",
  FAILED: "red",
  DRIFT_DETECTED: "orange",
  ROLLING_BACK: "yellow"
};

const HEALTH_COLORS: Record<HealthStatus, string> = {
  HEALTHY: "green",
  PROGRESSING: "olive",
  DEGRADED: "red",
  MISSING: "orange",
  UNKNOWN: "gray"
};

export function GitOpsReconciliationViewComponent({ token, baseUrl, onSignIn }: { token: string; baseUrl: string; onSignIn: () => void }) {
  const api = useMemo(() => new GitOpsReconciliationHttpAdapter(baseUrl), [baseUrl]);
  const [items, setItems] = useState<readonly ReconciliationRecordModel[]>([]);
  const [nextCursor, setNextCursor] = useState("");
  const [driftReport, setDriftReport] = useState<DetailedDriftReportModel | null>(null);
  const [fleetResult, setFleetResult] = useState<FleetRolloutResultModel | null>(null);
  const [notice, setNotice] = useState<{ ok: boolean; text: string } | null>(null);
  const [busy, setBusy] = useState(false);

  const [serviceId, setServiceId] = useState("");
  const [appName, setAppName] = useState("");
  const [targetRevision, setTargetRevision] = useState("main");
  const [prune, setPrune] = useState(false);
  // Starts as a simulation: changing the cluster is an explicit choice.
  const [dryRun, setDryRun] = useState(true);

  const [fleetApp, setFleetApp] = useState("");
  const [fleetRevision, setFleetRevision] = useState("");
  const [fleetCluster, setFleetCluster] = useState("");
  const [fleetRing, setFleetRing] = useState<ClusterRing>("CANARY");
  const [fleetNamespace, setFleetNamespace] = useState("default");
  const [fleetProject, setFleetProject] = useState("default");

  const load = useCallback(async (cursor = "") => {
    if (!token) {
      setItems([]);
      setNextCursor("");
      return;
    }
    const res = await api.listReconciliations(token, cursor ? { cursor } : undefined);
    if (!res.success) {
      setNotice({ ok: false, text: res.error.message });
      return;
    }
    setItems((current) => (cursor ? [...current, ...res.data.items] : res.data.items));
    setNextCursor(res.data.nextCursor);
  }, [api, token]);

  useEffect(() => {
    void load();
  }, [load]);

  const handleTriggerSync = async (e: React.FormEvent) => {
    e.preventDefault();
    setBusy(true);
    const res = await api.triggerSync(token, {
      serviceId: serviceId.trim(),
      appName: appName.trim(),
      targetRevision: targetRevision.trim(),
      prune,
      dryRun,
      isManualSync: true
    });
    setBusy(false);
    if (!res.success) {
      setNotice({ ok: false, text: res.error.message });
      return;
    }
    setNotice({ ok: true, text: res.data.message || `Sync triggered for ${res.data.reconciliation.appName}.` });
    setServiceId("");
    setAppName("");
    await load();
  };

  const handleFleetRollout = async (e: React.FormEvent) => {
    e.preventDefault();
    setBusy(true);
    const res = await api.executeFleetRollout(token, {
      appName: fleetApp.trim(),
      targetRevision: fleetRevision.trim(),
      targets: [{ clusterName: fleetCluster.trim(), ring: fleetRing, namespace: fleetNamespace.trim(), projectName: fleetProject.trim() }]
    });
    setBusy(false);
    if (!res.success) {
      setNotice({ ok: false, text: res.error.message });
      return;
    }
    setFleetResult(res.data);
    setNotice({ ok: !res.data.halted, text: res.data.halted ? `Fleet rollout halted at ring ${res.data.haltedRing ?? "unknown"}.` : `Fleet rollout completed for ${res.data.appName}.` });
  };

  const inspectDrift = async (id: string) => {
    setBusy(true);
    const res = await api.getDriftDiff(token, id);
    setBusy(false);
    if (!res.success) {
      setNotice({ ok: false, text: res.error.message });
      return;
    }
    setDriftReport(res.data);
  };

  if (!token) {
    return <SignInRequired title="Sign in to manage GitOps reconciliations" onSignIn={onSignIn} />;
  }

  return (
    <Stack gap={16} w="100%">
      {notice && <NoticeAlert notice={notice} onClose={() => setNotice(null)} />}
      <GitOpsWebhookSecretPanel api={api} token={token} />
      <SimpleGrid cols={{ base: 1, lg: 2 }} spacing={16} verticalSpacing={16}>
        <Paper withBorder p={16} w="100%" h="100%" style={{ display: "flex", flexDirection: "column" }}>
          <Stack gap={16} style={{ flex: 1 }}>
            <SectionHeader title="Trigger GitOps reconciliation" />
            <form onSubmit={(e) => void handleTriggerSync(e)} style={{ display: "flex", flexDirection: "column", flex: 1 }}>
              <Stack gap={16} style={{ flex: 1 }}>
                <SimpleGrid cols={{ base: 1, sm: 3 }} spacing={16} verticalSpacing={16}>
                  <RefInput label="Service ID" description="Catalog service identifier owning the manifests" required value={serviceId} onChange={(e) => setServiceId(e.currentTarget.value)} />
                  <RefInput clearable label="Application name" description="Argo CD application name to reconcile" required {...FIELD_RULES.dnsLabel} value={appName} onChange={(e) => setAppName(e.currentTarget.value)} />
                  <AppTextInput clearable label="Target revision" description="Git branch, tag, or commit hash to sync" placeholder="main or commit SHA" required {...FIELD_RULES.revision} value={targetRevision} onChange={(e) => setTargetRevision(e.currentTarget.value)} />
                </SimpleGrid>
                <Group wrap="wrap" gap={16}>
                  <AppSwitch label="Prune orphaned resources" description="Delete live cluster resources removed from Git" checked={prune} onChange={(e) => setPrune(e.currentTarget.checked)} />
                  <AppSwitch label="Dry run" description="Simulate reconciliation changes without modifying the cluster" checked={dryRun} onChange={(e) => setDryRun(e.currentTarget.checked)} />
                </Group>
                <Group justify="flex-end" gap={8} mt="auto" pt={8} style={{ borderTop: "1px solid var(--border-subtle)" }}>
                  <AppButton type="submit" loading={busy}>Trigger sync</AppButton>
                </Group>
              </Stack>
            </form>
          </Stack>
        </Paper>
        <Paper withBorder p={16} w="100%" h="100%" style={{ display: "flex", flexDirection: "column" }}>
          <Stack gap={16} style={{ flex: 1 }}>
            <SectionHeader title="Fleet ring rollout" />
            <form onSubmit={(e) => void handleFleetRollout(e)} style={{ display: "flex", flexDirection: "column", flex: 1 }}>
              <Stack gap={16} style={{ flex: 1 }}>
                <SimpleGrid cols={{ base: 1, sm: 2, md: 3 }} spacing={16} verticalSpacing={16}>
                  <RefInput clearable label="Application name" description="Argo CD application targeted across the ring" required {...FIELD_RULES.dnsLabel} value={fleetApp} onChange={(e) => setFleetApp(e.currentTarget.value)} />
                  <AppTextInput clearable label="Target revision" description="Git branch, tag, or commit hash for this wave" required {...FIELD_RULES.revision} value={fleetRevision} onChange={(e) => setFleetRevision(e.currentTarget.value)} />
                  <RefInput clearable label="Cluster ID" description="Destination cluster inside the ring" required value={fleetCluster} onChange={(e) => setFleetCluster(e.currentTarget.value)} />
                  <AppSelect
                    searchable
                    label="Ring"
                    description="Progressive fleet deployment ring stage"
                    value={fleetRing}
                    onChange={(v) => setFleetRing((v as ClusterRing) || "CANARY")}
                    data={["CANARY", "STAGING", "PROD_WAVE_1", "PROD_WAVE_2"]}
                  />
                  <RefInput label="Namespace" description="Kubernetes namespace receiving the synced manifests" required value={fleetNamespace} onChange={(e) => setFleetNamespace(e.currentTarget.value)} />
                  <AppTextInput clearable label="Project" description="Argo CD project scoping permissions and sources" required value={fleetProject} onChange={(e) => setFleetProject(e.currentTarget.value)} />
                </SimpleGrid>
                <Group justify="flex-end" gap={8} mt="auto" pt={8} style={{ borderTop: "1px solid var(--border-subtle)" }}>
                  <AppButton type="submit" intent="secondary" loading={busy}>Run fleet rollout</AppButton>
                </Group>
              </Stack>
            </form>
          </Stack>
        </Paper>
      </SimpleGrid>
      <Paper withBorder p={16} w="100%">
        <Stack gap={8}>
          <SectionHeader
            title="Reconciliations"
            count={items.length}
            actions={<AppButton intent="secondary" compact loading={busy} onClick={() => void load()}>Refresh</AppButton>}
          />
          <Table.ScrollContainer minWidth={720}>
            <Table>
              <Table.Thead>
                <Table.Tr>
                  <Table.Th>Application</Table.Th>
                  <Table.Th>Service</Table.Th>
                  <Table.Th>Target revision</Table.Th>
                  <Table.Th>Sync phase</Table.Th>
                  <Table.Th>Health</Table.Th>
                  <Table.Th>Updated</Table.Th>
                  <Table.Th ta="right">Actions</Table.Th>
                </Table.Tr>
              </Table.Thead>
              <Table.Tbody>
                {items.map((rec) => (
                  <Table.Tr key={rec.id}>
                    <Table.Td>{rec.appName}</Table.Td>
                    <Table.Td><Code>{rec.serviceId}</Code></Table.Td>
                    <Table.Td><Code className="tabular-nums">{rec.targetRevision}</Code></Table.Td>
                    <Table.Td>
                      <Badge size="xs" variant="dot" color={PHASE_COLORS[rec.syncPhase]}>{rec.syncPhase}</Badge>
                    </Table.Td>
                    <Table.Td>
                      <Badge size="xs" variant="light" color={HEALTH_COLORS[rec.healthStatus]}>{rec.healthStatus}</Badge>
                    </Table.Td>
                    <Table.Td className="tabular-nums" style={{ whiteSpace: "nowrap" }}>{new Date(rec.updatedAt).toLocaleString()}</Table.Td>
                    <Table.Td ta="right">
                      <Group gap={8} justify="flex-end" wrap="nowrap">
                        <AppButton compact intent="subtle" onClick={() => { setServiceId(rec.serviceId); setAppName(rec.appName); setTargetRevision(rec.targetRevision); }}>Fill sync form</AppButton>
                        <AppButton compact intent="secondary" onClick={() => void inspectDrift(rec.id)}>Drift diff</AppButton>
                      </Group>
                    </Table.Td>
                  </Table.Tr>
                ))}
              </Table.Tbody>
            </Table>
          </Table.ScrollContainer>
          {!items.length && <Alert variant="light" color="gray">No reconciliations yet.</Alert>}
          {nextCursor && (
            <Group justify="flex-end" gap={8}>
              <AppButton compact intent="secondary" onClick={() => void load(nextCursor)}>Load more</AppButton>
            </Group>
          )}
        </Stack>
      </Paper>
      {driftReport && (
        <Alert color={driftReport.hasDrift ? "orange" : "green"} title={`Drift diff: ${driftReport.appName} (${driftReport.targetRevision})`} withCloseButton onClose={() => setDriftReport(null)}>
          <Text size="sm" className="tabular-nums">Total drift: {driftReport.totalDriftCount} · Ignored: {driftReport.ignoredCount} · Auto-sync eligible: {driftReport.canAutoSync ? "Yes" : "No"}</Text>
        </Alert>
      )}
      {fleetResult && (
        <Alert color={fleetResult.halted ? "red" : "green"} title={`Fleet rollout: ${fleetResult.appName}`} withCloseButton onClose={() => setFleetResult(null)}>
          <Text size="sm" className="tabular-nums">Targets evaluated: {(fleetResult.results ?? []).length} · Halted: {fleetResult.halted ? "Yes" : "No"}</Text>
        </Alert>
      )}
    </Stack>
  );
}

export { GitOpsReconciliationViewComponent as GitopsReconciliationViewComponent };
