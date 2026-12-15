"use client";

import React, { useCallback, useEffect, useMemo, useState } from "react";
import { Alert, Badge, Code, Grid, Group, Paper, ScrollArea, SimpleGrid, Stack, Table, Text } from "@mantine/core";
import { AppButton } from "../../../shared/ui/action-button";
import { AppSelect, AppSwitch, AppTextInput } from "../../../shared/ui/inputs";
import { RefInput } from "../../../shared/ui/ref-input";
import { SectionHeader } from "../../../shared/ui/section-header";
import { SignInRequired } from "../../../shared/ui/sign-in-required";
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
  const [projectId, setProjectId] = useState("");
  const [location, setLocation] = useState("us-central1");
  const [releaseChannel, setReleaseChannel] = useState<ReleaseChannel>("REGULAR");
  const [kmsKeyName, setKmsKeyName] = useState("");
  const [privateCluster, setPrivateCluster] = useState(true);
  const [backupAgentEnabled, setBackupAgentEnabled] = useState(true);

  const [gsaEmail, setGsaEmail] = useState("");
  const [ksaName, setKsaName] = useState("");
  const [namespace, setNamespace] = useState("");
  const [owner, setOwner] = useState("");
  const [costCenter, setCostCenter] = useState("");
  const [workloadId, setWorkloadId] = useState("");
  const [activeIds, setActiveIds] = useState("");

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
    <Stack gap={16} w="100%">
      {notice && (
        <Alert p={8} color={notice.ok ? "green" : "red"} withCloseButton onClose={() => setNotice(null)}>
          {notice.text}
        </Alert>
      )}
      <SimpleGrid cols={{ base: 1, lg: 2 }} spacing={16} verticalSpacing={16}>
        <Paper withBorder p={16} w="100%">
          <Stack gap={8}>
            <SectionHeader title="Provision hardened Google Kubernetes Engine cluster" />
            <form onSubmit={(e) => void handleProvisionCluster(e)}>
              <Stack gap={8}>
                <SimpleGrid cols={{ base: 1, sm: 2 }} spacing={8} verticalSpacing={8}>
                  <RefInput label="Cluster ID" description="Unique identifier for the Kubernetes cluster" required value={clusterId} onChange={(e) => setClusterId(e.currentTarget.value)} />
                  <AppTextInput clearable label="Project ID" description="Google Cloud project hosting the cluster" required value={projectId} onChange={(e) => setProjectId(e.currentTarget.value)} />
                  <AppTextInput clearable label="Location" description="Cloud region or zone for cluster control plane and nodes" required value={location} onChange={(e) => setLocation(e.currentTarget.value)} />
                  <AppSelect searchable label="Release channel" description="Managed Kubernetes upgrade cadence" value={releaseChannel} onChange={(v) => setReleaseChannel((v as ReleaseChannel) || "REGULAR")} data={["RAPID", "REGULAR", "STABLE"]} />
                </SimpleGrid>
                <AppTextInput clearable label="Etcd Key Management Service key" description="Customer-managed encryption key protecting cluster etcd secrets" required value={kmsKeyName} onChange={(e) => setKmsKeyName(e.currentTarget.value)} />
                <Group justify="space-between" align="center" wrap="wrap" gap={8}>
                  <Group wrap="wrap" gap={16}>
                    <AppSwitch label="Private nodes & endpoint" description="Disable public worker node addresses and restrict control plane access" checked={privateCluster} onChange={(e) => setPrivateCluster(e.currentTarget.checked)} />
                    <AppSwitch label="Backup for Google Kubernetes Engine" description="Enable scheduled cluster state and volume backups" checked={backupAgentEnabled} onChange={(e) => setBackupAgentEnabled(e.currentTarget.checked)} />
                  </Group>
                  <AppButton type="submit" loading={busy}>Provision cluster</AppButton>
                </Group>
              </Stack>
            </form>
          </Stack>
        </Paper>
        <Paper withBorder p={16} w="100%">
          <Stack gap={8}>
            <SectionHeader title="Provision Workload Identity binding" />
            <form onSubmit={(e) => void handleProvisionResource(e)}>
              <Stack gap={8}>
                <AppTextInput clearable label="Google Service Account email" description="Cloud Identity and Access Management service account email" required value={gsaEmail} onChange={(e) => setGsaEmail(e.currentTarget.value)} />
                <SimpleGrid cols={{ base: 1, sm: 2 }} spacing={8} verticalSpacing={8}>
                  <AppTextInput clearable label="Kubernetes Service Account name" description="In-cluster service account impersonating the cloud account" required value={ksaName} onChange={(e) => setKsaName(e.currentTarget.value)} />
                  <RefInput label="Namespace" description="Namespace owning the Kubernetes Service Account" required value={namespace} onChange={(e) => setNamespace(e.currentTarget.value)} />
                </SimpleGrid>
                <SimpleGrid cols={{ base: 1, sm: 3 }} spacing={8} verticalSpacing={8}>
                  <AppTextInput clearable label="Workload ID" description="Workload linked to this identity binding" required value={workloadId} onChange={(e) => setWorkloadId(e.currentTarget.value)} />
                  <AppTextInput clearable label="Owner" description="Team or engineer responsible for this cloud resource" required value={owner} onChange={(e) => setOwner(e.currentTarget.value)} />
                  <AppTextInput clearable label="Cost center" description="Billing cost center attributed to this resource" required value={costCenter} onChange={(e) => setCostCenter(e.currentTarget.value)} />
                </SimpleGrid>
                <Group justify="flex-end" gap={8}>
                  <AppButton type="submit" intent="secondary" loading={busy}>Provision cloud resource</AppButton>
                </Group>
              </Stack>
            </form>
          </Stack>
        </Paper>
      </SimpleGrid>
      <Paper withBorder p={16} w="100%">
        <Stack gap={8}>
          <SectionHeader
            title="Clusters"
            count={clusters.length}
            actions={<AppButton intent="secondary" compact loading={busy} onClick={() => void load()}>Refresh</AppButton>}
          />
          <Table.ScrollContainer minWidth={700}>
            <Table striped highlightOnHover fz="sm" verticalSpacing={8}>
              <Table.Thead>
                <Table.Tr>
                  <Table.Th>Cluster</Table.Th>
                  <Table.Th>Project</Table.Th>
                  <Table.Th>Location</Table.Th>
                  <Table.Th>Status</Table.Th>
                  <Table.Th>Posture</Table.Th>
                  <Table.Th ta="right">Actions</Table.Th>
                </Table.Tr>
              </Table.Thead>
              <Table.Tbody>
                {clusters.map((c) => (
                  <Table.Tr key={c.spec.clusterId}>
                    <Table.Td><Code>{c.spec.clusterId}</Code></Table.Td>
                    <Table.Td>{c.spec.projectId}</Table.Td>
                    <Table.Td>{c.spec.location}</Table.Td>
                    <Table.Td><Badge size="xs" variant="dot" color={STATUS_COLORS[c.status]}>{c.status}</Badge></Table.Td>
                    <Table.Td><Badge size="xs" variant="light" color={c.posture.compliant ? "green" : "red"} className="tabular-nums">{c.posture.compliant ? "Compliant" : `Drift (${c.posture.driftCount})`}</Badge></Table.Td>
                    <Table.Td ta="right">
                      <AppButton compact intent="secondary" onClick={() => void handleValidatePosture(c.spec.clusterId)}>Validate posture</AppButton>
                    </Table.Td>
                  </Table.Tr>
                ))}
              </Table.Tbody>
            </Table>
          </Table.ScrollContainer>
          {!clusters.length && <Alert p={8} variant="light" color="gray">No clusters provisioned yet.</Alert>}
        </Stack>
      </Paper>
      {posture && (
        <Alert p={8} color={posture.compliant ? "green" : "red"} title={`Posture report: ${posture.clusterId}`} withCloseButton onClose={() => setPosture(null)}>
          <Text size="sm" className="tabular-nums">Checks passed: {posture.checks.filter((ch) => ch.passed).length}/{posture.checks.length} · Drift count: {posture.driftCount}</Text>
        </Alert>
      )}
      {manifest && (
        <Paper withBorder p={16} w="100%">
          <Stack gap={8}>
            <SectionHeader title="Generated Kubernetes Config Connector manifest" badge={<Code className="tabular-nums">{manifest.resource_id}</Code>} />
            <ScrollArea.Autosize mah={320}>
              <Code block>{manifest.manifest_yaml}</Code>
            </ScrollArea.Autosize>
          </Stack>
        </Paper>
      )}
      <Paper withBorder p={16} w="100%">
        <Stack gap={8}>
          <SectionHeader title="Reconcile cloud resource ledger" />
          <form onSubmit={(e) => void handleReconcile(e)}>
            <Grid align="flex-end" gutter={8}>
              <Grid.Col span={{ base: 12, sm: 9 }}>
                <AppTextInput clearable label="Active workload IDs (comma-separated)" description="Identifiers of currently active workloads used to detect orphaned cloud resources" value={activeIds} onChange={(e) => setActiveIds(e.currentTarget.value)} />
              </Grid.Col>
              <Grid.Col span={{ base: 12, sm: 3 }}>
                <AppButton type="submit" intent="secondary" fullWidth loading={busy}>Reconcile ledger</AppButton>
              </Grid.Col>
            </Grid>
          </form>
          {ledgerReport && (
            <Text size="sm" className="tabular-nums">Managed: {ledgerReport.total_managed} · Active: {ledgerReport.active_count} · Orphaned: {ledgerReport.orphaned_count}</Text>
          )}
        </Stack>
      </Paper>
    </Stack>
  );
}
