"use client";

import { RefInput } from "../../../shared/ui/ref-input";
import React, { useCallback, useEffect, useMemo, useState } from "react";
import { Alert, Badge, Button, Fieldset, Group, Select, SimpleGrid, Stack, Switch, Table, Text, TextInput } from "@mantine/core";
import {
  ClusterRing,
  DetailedDriftReportModel,
  FleetRolloutResultModel,
  GitOpsReconciliationHttpAdapter,
  HealthStatus,
  ReconciliationRecordModel,
  SyncPhase
} from "../adapter/gitops-reconciliation.adapter";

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
  const [dryRun, setDryRun] = useState(false);

  const [fleetApp, setFleetApp] = useState("");
  const [fleetRevision, setFleetRevision] = useState("");
  const [fleetCluster, setFleetCluster] = useState("gke-canary-01");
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
    return (
      <Alert title="Sign in to manage GitOps reconciliations">
        <Button onClick={onSignIn}>Sign in</Button>
      </Alert>
    );
  }

  return (
    <Stack>
      {notice && (
        <Alert color={notice.ok ? "green" : "red"} withCloseButton onClose={() => setNotice(null)}>
          {notice.text}
        </Alert>
      )}
      <SimpleGrid cols={{ base: 1, md: 2 }}>
        <Fieldset legend="Trigger GitOps reconciliation">
          <form onSubmit={(e) => void handleTriggerSync(e)}>
            <Stack gap="xs">
              <RefInput label="Service ID" placeholder="payments-svc" required value={serviceId} onChange={(e) => setServiceId(e.currentTarget.value)} />
              <TextInput label="Application name" placeholder="payments-prod" required value={appName} onChange={(e) => setAppName(e.currentTarget.value)} />
              <TextInput label="Target revision" placeholder="main or commit SHA" required value={targetRevision} onChange={(e) => setTargetRevision(e.currentTarget.value)} />
              <Group>
                <Switch label="Prune orphaned resources" checked={prune} onChange={(e) => setPrune(e.currentTarget.checked)} />
                <Switch label="Dry run" checked={dryRun} onChange={(e) => setDryRun(e.currentTarget.checked)} />
              </Group>
              <Button type="submit" loading={busy} w="fit-content">Trigger sync</Button>
            </Stack>
          </form>
        </Fieldset>
        <Fieldset legend="Fleet ring rollout">
          <form onSubmit={(e) => void handleFleetRollout(e)}>
            <Stack gap="xs">
              <Group grow>
                <TextInput label="App name" placeholder="payments-prod" required value={fleetApp} onChange={(e) => setFleetApp(e.currentTarget.value)} />
                <TextInput label="Target revision" placeholder="abc1234" required value={fleetRevision} onChange={(e) => setFleetRevision(e.currentTarget.value)} />
              </Group>
              <Group grow>
                <TextInput label="Cluster" required value={fleetCluster} onChange={(e) => setFleetCluster(e.currentTarget.value)} />
                <Select
                  label="Ring"
                  value={fleetRing}
                  onChange={(v) => setFleetRing((v as ClusterRing) || "CANARY")}
                  data={["CANARY", "STAGING", "PROD_WAVE_1", "PROD_WAVE_2"]}
                />
              </Group>
              <Group grow>
                <RefInput label="Namespace" required value={fleetNamespace} onChange={(e) => setFleetNamespace(e.currentTarget.value)} />
                <TextInput label="Project" required value={fleetProject} onChange={(e) => setFleetProject(e.currentTarget.value)} />
              </Group>
              <Button type="submit" variant="default" loading={busy} w="fit-content">Run fleet rollout</Button>
            </Stack>
          </form>
        </Fieldset>
      </SimpleGrid>
      <Group justify="space-between">
        <Text fw={700}>Reconciliations</Text>
        <Button variant="default" size="xs" loading={busy} onClick={() => void load()}>Refresh</Button>
      </Group>
      <Table.ScrollContainer minWidth={600}>
  <Table striped highlightOnHover>
          <Table.Thead>
            <Table.Tr>
              <Table.Th>Application</Table.Th>
              <Table.Th>Service</Table.Th>
              <Table.Th>Target revision</Table.Th>
              <Table.Th>Sync phase</Table.Th>
              <Table.Th>Health</Table.Th>
              <Table.Th>Updated</Table.Th>
              <Table.Th />
            </Table.Tr>
          </Table.Thead>
          <Table.Tbody>
            {items.map((rec) => (
              <Table.Tr key={rec.id}>
                <Table.Td>{rec.appName}</Table.Td>
                <Table.Td>{rec.serviceId}</Table.Td>
                <Table.Td>{rec.targetRevision}</Table.Td>
                <Table.Td>
                  <Badge variant="dot" color={PHASE_COLORS[rec.syncPhase]}>{rec.syncPhase}</Badge>
                </Table.Td>
                <Table.Td>
                  <Badge variant="light" color={HEALTH_COLORS[rec.healthStatus]}>{rec.healthStatus}</Badge>
                </Table.Td>
                <Table.Td>{new Date(rec.updatedAt).toLocaleString()}</Table.Td>
                <Table.Td>
                  <Button size="compact-xs" variant="default" onClick={() => void inspectDrift(rec.id)}>Drift diff</Button>
                </Table.Td>
              </Table.Tr>
            ))}
          </Table.Tbody>
        </Table>
      </Table.ScrollContainer>
      {!items.length && <Text size="sm" c="dimmed">No reconciliations yet.</Text>}
      {nextCursor && <Button variant="default" w="fit-content" onClick={() => void load(nextCursor)}>Load more</Button>}
      {driftReport && (
        <Alert color={driftReport.hasDrift ? "orange" : "green"} title={`Drift diff: ${driftReport.appName} (${driftReport.targetRevision})`} withCloseButton onClose={() => setDriftReport(null)}>
          <Text size="sm">Total drift: {driftReport.totalDriftCount} · Ignored: {driftReport.ignoredCount} · Auto-sync eligible: {driftReport.canAutoSync ? "Yes" : "No"}</Text>
        </Alert>
      )}
      {fleetResult && (
        <Alert color={fleetResult.halted ? "red" : "green"} title={`Fleet rollout: ${fleetResult.appName}`} withCloseButton onClose={() => setFleetResult(null)}>
          <Text size="sm">Targets evaluated: {fleetResult.results.length} · Halted: {fleetResult.halted ? "Yes" : "No"}</Text>
        </Alert>
      )}
    </Stack>
  );
}

export { GitOpsReconciliationViewComponent as GitopsReconciliationViewComponent };
