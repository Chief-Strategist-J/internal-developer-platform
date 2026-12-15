"use client";

import { RefInput } from "../../../shared/ui/ref-input";
import { SignInRequired } from "../../../shared/ui/sign-in-required";
import React, { useCallback, useEffect, useMemo, useState } from "react";
import { Alert, Badge, Button, Code, Fieldset, Group, Paper, ScrollArea, Select, SimpleGrid, Stack, Switch, Table, Text, TextInput, Title } from "@mantine/core";
import {
  ClusterPostureReportModel,
  ClusterStatus,
  GKEClusterRecordModel,
  LedgerReconciliationReportModel,
  ReleaseChannel,
  ResourceManifestResultModel,
  SelfServiceProvisioningHttpAdapter
} from "../adapter/self-service-provisioning.adapter";

const STATUS_COLORS: Record<ClusterStatus, string> = {
  PROVISIONING: "olive",
  READY: "green",
  DEGRADED: "orange",
  NON_COMPLIANT: "red",
  FAILED: "red"
};

export function SelfServiceProvisioningViewComponent({ token, baseUrl, onSignIn }: { token: string; baseUrl: string; onSignIn: () => void }) {
  const api = useMemo(() => new SelfServiceProvisioningHttpAdapter(baseUrl), [baseUrl]);
  const [clusters, setClusters] = useState<readonly GKEClusterRecordModel[]>([]);
  const [posture, setPosture] = useState<ClusterPostureReportModel | null>(null);
  const [manifest, setManifest] = useState<ResourceManifestResultModel | null>(null);
  const [ledgerReport, setLedgerReport] = useState<LedgerReconciliationReportModel | null>(null);
  const [notice, setNotice] = useState<{ ok: boolean; text: string } | null>(null);
  const [busy, setBusy] = useState(false);

  const [clusterId, setClusterId] = useState("");
  const [projectId, setProjectId] = useState("idp-platform-dev");
  const [location, setLocation] = useState("us-central1");
  const [releaseChannel, setReleaseChannel] = useState<ReleaseChannel>("REGULAR");
  const [kmsKeyName, setKmsKeyName] = useState("projects/idp/locations/us-central1/keyRings/gke/cryptoKeys/etcd");
  const [privateCluster, setPrivateCluster] = useState(true);
  const [backupAgentEnabled, setBackupAgentEnabled] = useState(true);

  const [gsaEmail, setGsaEmail] = useState("app-worker@idp-platform-dev.iam.gserviceaccount.com");
  const [ksaName, setKsaName] = useState("app-worker");
  const [namespace, setNamespace] = useState("payments");
  const [owner, setOwner] = useState("platform-team");
  const [costCenter, setCostCenter] = useState("cc-engineering");
  const [workloadId, setWorkloadId] = useState("payments-worker");
  const [activeIds, setActiveIds] = useState("payments-worker");

  const load = useCallback(async () => {
    if (!token) {
      setClusters([]);
      return;
    }
    const res = await api.listClusters(token);
    if (!res.success) {
      setNotice({ ok: false, text: res.error.message });
      return;
    }
    setClusters(res.data);
  }, [api, token]);

  useEffect(() => {
    void load();
  }, [load]);

  const handleProvisionCluster = async (e: React.FormEvent) => {
    e.preventDefault();
    setBusy(true);
    const trimmedProject = projectId.trim();
    const res = await api.provisionCluster(token, {
      clusterId: clusterId.trim(),
      projectId: trimmedProject,
      location: location.trim(),
      releaseChannel,
      workloadPool: `${trimmedProject}.svc.id.goog`,
      privateCluster: {
        enablePrivateNodes: privateCluster,
        enablePrivateEndpoint: privateCluster,
        masterIpv4CidrBlock: "172.16.0.0/28"
      },
      shieldedNodes: { enabled: true, secureBoot: true, integrityMonitoring: true },
      databaseEncryption: { state: "ENCRYPTED", keyName: kmsKeyName.trim() },
      binaryAuthorization: { evaluationMode: "PROJECT_SINGLETON_POLICY_ENFORCE" },
      backupAgentEnabled,
      cloudServiceMeshMode: "MANAGED",
      dataAccessLogsActive: true
    });
    setBusy(false);
    if (!res.success) {
      setNotice({ ok: false, text: res.error.message });
      return;
    }
    setClusterId("");
    setNotice({ ok: true, text: `Cluster ${res.data.spec.clusterId} provisioned (${res.data.status}).` });
    await load();
  };

  const handleValidatePosture = async (id: string) => {
    setBusy(true);
    const res = await api.validatePosture(token, id);
    setBusy(false);
    if (!res.success) {
      setNotice({ ok: false, text: res.error.message });
      return;
    }
    setPosture(res.data);
  };

  const handleProvisionResource = async (e: React.FormEvent) => {
    e.preventDefault();
    setBusy(true);
    const res = await api.provisionCloudResource(token, {
      gsa_email: gsaEmail.trim(),
      ksa_name: ksaName.trim(),
      namespace: namespace.trim(),
      project_id: projectId.trim(),
      role_bindings: ["roles/cloudsql.client", "roles/secretmanager.secretAccessor"],
      metadata: {
        request_id: `req-${Date.now()}`,
        owner: owner.trim(),
        cost_center: costCenter.trim(),
        workload_id: workloadId.trim(),
        environment: "staging"
      }
    });
    setBusy(false);
    if (!res.success) {
      setNotice({ ok: false, text: res.error.message });
      return;
    }
    setManifest(res.data);
    setNotice({ ok: true, text: `Cloud resource ${res.data.resource_id} provisioned.` });
  };

  const handleReconcile = async (e: React.FormEvent) => {
    e.preventDefault();
    setBusy(true);
    const ids = activeIds.split(",").map((id) => id.trim()).filter(Boolean);
    const res = await api.reconcileLedger(token, ids);
    setBusy(false);
    if (!res.success) {
      setNotice({ ok: false, text: res.error.message });
      return;
    }
    setLedgerReport(res.data);
  };

  if (!token) {
    return <SignInRequired title="Sign in to provision clusters and cloud resources" onSignIn={onSignIn} />;
  }

  return (
    <Stack>
      {notice && (
        <Alert color={notice.ok ? "green" : "red"} withCloseButton onClose={() => setNotice(null)}>
          {notice.text}
        </Alert>
      )}
      <SimpleGrid cols={{ base: 1, md: 2 }}>
        <Fieldset legend="Provision hardened GKE cluster">
          <form onSubmit={(e) => void handleProvisionCluster(e)}>
            <Stack gap="xs">
              <SimpleGrid cols={{ base: 1, sm: 2 }}>
                <RefInput label="Cluster ID" placeholder="gke-prod-us-c1" required value={clusterId} onChange={(e) => setClusterId(e.currentTarget.value)} />
                <TextInput label="Project ID" required value={projectId} onChange={(e) => setProjectId(e.currentTarget.value)} />
              </SimpleGrid>
              <SimpleGrid cols={{ base: 1, sm: 2 }}>
                <TextInput label="Location" required value={location} onChange={(e) => setLocation(e.currentTarget.value)} />
                <Select label="Release channel" value={releaseChannel} onChange={(v) => setReleaseChannel((v as ReleaseChannel) || "REGULAR")} data={["RAPID", "REGULAR", "STABLE"]} />
              </SimpleGrid>
              <TextInput label="Etcd KMS key" required value={kmsKeyName} onChange={(e) => setKmsKeyName(e.currentTarget.value)} />
              <Group wrap="wrap" gap="md">
                <Switch label="Private nodes & endpoint" checked={privateCluster} onChange={(e) => setPrivateCluster(e.currentTarget.checked)} />
                <Switch label="Backup for GKE" checked={backupAgentEnabled} onChange={(e) => setBackupAgentEnabled(e.currentTarget.checked)} />
              </Group>
              <Button type="submit" loading={busy} w="fit-content">Provision cluster</Button>
            </Stack>
          </form>
        </Fieldset>
        <Fieldset legend="Provision Workload Identity binding">
          <form onSubmit={(e) => void handleProvisionResource(e)}>
            <Stack gap="xs">
              <TextInput label="GSA email" required value={gsaEmail} onChange={(e) => setGsaEmail(e.currentTarget.value)} />
              <SimpleGrid cols={{ base: 1, sm: 2 }}>
                <TextInput label="KSA name" required value={ksaName} onChange={(e) => setKsaName(e.currentTarget.value)} />
                <RefInput label="Namespace" required value={namespace} onChange={(e) => setNamespace(e.currentTarget.value)} />
              </SimpleGrid>
              <SimpleGrid cols={{ base: 1, sm: 3 }}>
                <TextInput label="Workload ID" required value={workloadId} onChange={(e) => setWorkloadId(e.currentTarget.value)} />
                <TextInput label="Owner" required value={owner} onChange={(e) => setOwner(e.currentTarget.value)} />
                <TextInput label="Cost center" required value={costCenter} onChange={(e) => setCostCenter(e.currentTarget.value)} />
              </SimpleGrid>
              <Button type="submit" variant="default" loading={busy} w="fit-content">Provision cloud resource</Button>
            </Stack>
          </form>
        </Fieldset>
      </SimpleGrid>
      <Paper withBorder p="md">
        <Stack gap="sm">
          <Group justify="space-between" wrap="wrap" gap="sm">
            <Title order={4}>Clusters ({clusters.length})</Title>
            <Button variant="default" size="xs" loading={busy} onClick={() => void load()}>Refresh</Button>
          </Group>
          <Table.ScrollContainer minWidth={700}>
            <Table striped highlightOnHover>
              <Table.Thead>
                <Table.Tr><Table.Th>Cluster</Table.Th><Table.Th>Project</Table.Th><Table.Th>Location</Table.Th><Table.Th>Status</Table.Th><Table.Th>Posture</Table.Th><Table.Th ta="right">Actions</Table.Th></Table.Tr>
              </Table.Thead>
              <Table.Tbody>
                {clusters.map((c) => (
                  <Table.Tr key={c.spec.clusterId}>
                    <Table.Td><Code>{c.spec.clusterId}</Code></Table.Td>
                    <Table.Td>{c.spec.projectId}</Table.Td>
                    <Table.Td>{c.spec.location}</Table.Td>
                    <Table.Td><Badge size="xs" variant="dot" color={STATUS_COLORS[c.status]}>{c.status}</Badge></Table.Td>
                    <Table.Td><Badge size="xs" variant="light" color={c.posture.compliant ? "green" : "red"} style={{ fontVariantNumeric: "tabular-nums" }}>{c.posture.compliant ? "Compliant" : `Drift (${c.posture.driftCount})`}</Badge></Table.Td>
                    <Table.Td ta="right">
                      <Button size="compact-xs" variant="default" onClick={() => void handleValidatePosture(c.spec.clusterId)}>Validate posture</Button>
                    </Table.Td>
                  </Table.Tr>
                ))}
              </Table.Tbody>
            </Table>
          </Table.ScrollContainer>
          {!clusters.length && <Alert variant="light" color="gray">No clusters provisioned yet.</Alert>}
        </Stack>
      </Paper>
      {posture && (
        <Alert color={posture.compliant ? "green" : "red"} title={`Posture report: ${posture.clusterId}`} withCloseButton onClose={() => setPosture(null)}>
          <Text size="sm" style={{ fontVariantNumeric: "tabular-nums" }}>Checks passed: {posture.checks.filter((ch) => ch.passed).length}/{posture.checks.length} · Drift count: {posture.driftCount}</Text>
        </Alert>
      )}
      {manifest && (
        <Paper withBorder p="md">
          <Stack gap="xs">
            <Title order={5}>Generated KCC manifest (<Code>{manifest.resource_id}</Code>)</Title>
            <ScrollArea.Autosize mah={320}>
              <Code block>{manifest.manifest_yaml}</Code>
            </ScrollArea.Autosize>
          </Stack>
        </Paper>
      )}
      <Paper withBorder p="md">
        <Stack gap="sm">
          <Title order={4}>Reconcile cloud resource ledger</Title>
          <form onSubmit={(e) => void handleReconcile(e)}>
            <Group align="flex-end" wrap="wrap" gap="sm">
              <TextInput label="Active workload IDs (comma-separated)" value={activeIds} onChange={(e) => setActiveIds(e.currentTarget.value)} style={{ flex: "1 1 260px" }} />
              <Button type="submit" variant="default" loading={busy}>Reconcile ledger</Button>
            </Group>
          </form>
          {ledgerReport && (
            <Text size="sm" style={{ fontVariantNumeric: "tabular-nums" }}>Managed: {ledgerReport.total_managed} · Active: {ledgerReport.active_count} · Orphaned: {ledgerReport.orphaned_count}</Text>
          )}
        </Stack>
      </Paper>
    </Stack>
  );
}
