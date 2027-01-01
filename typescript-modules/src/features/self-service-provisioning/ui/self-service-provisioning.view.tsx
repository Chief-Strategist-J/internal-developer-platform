"use client";

import React, { useCallback, useEffect, useMemo, useState } from "react";
import { Alert, Badge, Box, Code, Grid, Group, Paper, ScrollArea, SimpleGrid, Stack, Table, Text } from "@mantine/core";
import { THEME_STATUS_COLOR } from "../../../shared/theme/theme";
import { AppButton } from "../../../shared/ui/action-button";
import { AppAutocomplete, AppNumberInput, AppSelect, AppSwitch, AppTextInput } from "../../../shared/ui/inputs";
import { AppSecretInput } from "../../../shared/ui/inputs/secret-input";
import { NoticeAlert } from "../../../shared/ui/problem-alert";
import { RefInput } from "../../../shared/ui/ref-input";
import { SectionHeader } from "../../../shared/ui/section-header";
import { SignInRequired } from "../../../shared/ui/sign-in-required";
import {
  ClusterPostureReportModel,
  ClusterStatus,
  GCPConnectionModel,
  GCPConnectionRequest,
  GKEClusterRecordModel,
  LedgerReconciliationReportModel,
  ReleaseChannel,
  ResourceManifestResultModel,
  SelfServiceProvisioningHttpAdapter,
  buildGkeClusterSpec,
  validateGcpConnectionInput
} from "../adapter/self-service-provisioning.adapter";
import { VotingPanel } from "./self-service-provisioning.voting.view";
import { RegionInput } from "../../../shared/ui/inputs/region-input";

const STATUS_COLORS: Record<ClusterStatus, string> = {
  PROVISIONING: THEME_STATUS_COLOR.active,
  READY: THEME_STATUS_COLOR.ok,
  DEGRADED: THEME_STATUS_COLOR.warn,
  NON_COMPLIANT: THEME_STATUS_COLOR.danger,
  FAILED: THEME_STATUS_COLOR.danger
};

export interface GcpConnectionPanelProps {
  connection: GCPConnectionModel | null;
  busy: boolean;
  onRefresh: () => void;
  onSave: (input: GCPConnectionRequest) => Promise<boolean>;
}

export function GcpConnectionPanel({ connection, busy, onRefresh, onSave }: Readonly<GcpConnectionPanelProps>) {
  const [gcpProjectId, setGcpProjectId] = useState(connection?.projectId ?? "");
  const [apiBaseUrl, setApiBaseUrl] = useState(connection?.apiBaseUrl ?? "");
  const [credential, setCredential] = useState("");
  const [pollIntervalSeconds, setPollIntervalSeconds] = useState<number | "">(connection?.pollIntervalSeconds ?? "");
  const [operationTimeoutSeconds, setOperationTimeoutSeconds] = useState<number | "">(connection?.operationTimeoutSeconds ?? "");
  const [shown, setShown] = useState(false);

  useEffect(() => {
    if (!connection) return;
    setGcpProjectId(connection.projectId);
    setApiBaseUrl(connection.apiBaseUrl);
    setPollIntervalSeconds(connection.pollIntervalSeconds);
    setOperationTimeoutSeconds(connection.operationTimeoutSeconds);
  }, [connection]);

  const errors = validateGcpConnectionInput({
    projectId: gcpProjectId,
    apiBaseUrl,
    credential,
    pollIntervalSeconds,
    operationTimeoutSeconds
  });

  const handleSubmit = async (e: React.FormEvent) => {
    e.preventDefault();
    setShown(true);
    if (Object.keys(errors).length > 0) return;
    const saved = await onSave({
      projectId: gcpProjectId,
      apiBaseUrl,
      credential,
      pollIntervalSeconds: Number(pollIntervalSeconds),
      operationTimeoutSeconds: Number(operationTimeoutSeconds)
    });
    if (saved) {
      setCredential("");
      setShown(false);
    }
  };

  return (
    <Paper withBorder p={16} w="100%">
      <Stack gap={8}>
        <SectionHeader
          title="Google Cloud Platform connection"
          badge={<Badge size="xs" variant="dot" color={connection ? "green" : "gray"}>{connection ? "Connected" : "Not configured"}</Badge>}
          actions={<AppButton intent="secondary" compact loading={busy} onClick={onRefresh}>Refresh</AppButton>}
        />
        {connection ? (
          <Paper
            withBorder
            radius="md"
            p={12}
            bg="var(--bg-canvas)"
            style={{ borderLeft: `3px solid var(--mantine-color-${THEME_STATUS_COLOR.ok}-6)` }}
          >
            <Stack gap={10}>
              <Group justify="space-between" wrap="wrap" gap={8}>
                <Text size="sm" fw={600} c="var(--text-primary)" style={{ letterSpacing: "-0.01em" }}>
                  Active project: <Code>{connection.projectId}</Code>
                </Text>
                <Badge size="xs" radius="sm" variant="dot" color={THEME_STATUS_COLOR.ok}>Healthy</Badge>
              </Group>
              <SimpleGrid cols={{ base: 1, sm: 2, lg: 4 }} spacing={12} verticalSpacing={10}>
                <Stack gap={4}>
                  <Text fz={11} c="var(--text-muted)" fw={500} tt="uppercase" style={{ letterSpacing: "0.05em" }}>API base URL</Text>
                  <Code>{connection.apiBaseUrl}</Code>
                </Stack>
                <Stack gap={4}>
                  <Text fz={11} c="var(--text-muted)" fw={500} tt="uppercase" style={{ letterSpacing: "0.05em" }}>Credential ref</Text>
                  <Code>{connection.credentialRef}</Code>
                </Stack>
                <Stack gap={4}>
                  <Text fz={11} c="var(--text-muted)" fw={500} tt="uppercase" style={{ letterSpacing: "0.05em" }}>Polling &amp; timeout</Text>
                  <Group gap={6} wrap="wrap">
                    <Badge size="xs" radius="sm" variant="light" color={THEME_STATUS_COLOR.ok} className="tabular-nums">Poll: {connection.pollIntervalSeconds}s</Badge>
                    <Badge size="xs" radius="sm" variant="light" color={THEME_STATUS_COLOR.neutral} className="tabular-nums">Timeout: {connection.operationTimeoutSeconds}s</Badge>
                  </Group>
                </Stack>
                <Stack gap={4}>
                  <Text fz={11} c="var(--text-muted)" fw={500} tt="uppercase" style={{ letterSpacing: "0.05em" }}>Updated</Text>
                  <Text size="xs" c="var(--text-secondary)" className="tabular-nums">{new Date(connection.updatedAt).toLocaleString()}</Text>
                </Stack>
              </SimpleGrid>
            </Stack>
          </Paper>
        ) : (
          <Alert variant="light" color={THEME_STATUS_COLOR.warn}>
            Save a tenant Google Cloud Platform connection before provisioning Google Kubernetes Engine clusters.
          </Alert>
        )}
        <form onSubmit={(e) => void handleSubmit(e)}>
          <Stack gap={8}>
            <SimpleGrid cols={{ base: 1, sm: 2, lg: 3 }} spacing={8} verticalSpacing={8}>
              <AppTextInput
                clearable
                label="GCP Project ID"
                description="Google Cloud project configured for cluster provisioning"
                required
                error={shown ? errors.projectId : undefined}
                value={gcpProjectId}
                onChange={(e) => setGcpProjectId(e.currentTarget.value)}
              />
              <AppTextInput
                clearable
                label="Container API base URL"
                description="Allowed Google Kubernetes Engine API origin"
                required
                error={shown ? errors.apiBaseUrl : undefined}
                value={apiBaseUrl}
                onChange={(e) => setApiBaseUrl(e.currentTarget.value)}
              />
              <AppSecretInput
                label="GCP credential"
                description="Write-only credential stored in Secrets Management and never returned"
                required
                autoComplete="off"
                error={shown ? errors.credential : undefined}
                value={credential}
                onChange={(e) => setCredential(e.currentTarget.value)}
              />
            </SimpleGrid>
            <SimpleGrid cols={{ base: 1, sm: 2 }} spacing={8} verticalSpacing={8}>
              <AppNumberInput
                showStepper
                allowDecimal={false}
                min={1}
                label="Poll interval (seconds)"
                description="Seconds between Google Kubernetes Engine operation status polls"
                required
                error={shown ? errors.pollIntervalSeconds : undefined}
                value={pollIntervalSeconds}
                onChange={(v) => setPollIntervalSeconds(v === "" ? "" : Number(v))}
              />
              <AppNumberInput
                showStepper
                allowDecimal={false}
                min={1}
                label="Operation timeout (seconds)"
                description="Seconds a cluster create may run before it is abandoned"
                required
                error={shown ? errors.operationTimeoutSeconds : undefined}
                value={operationTimeoutSeconds}
                onChange={(v) => setOperationTimeoutSeconds(v === "" ? "" : Number(v))}
              />
            </SimpleGrid>
            <Group justify="flex-end" gap={8} pt={10} style={{ borderTop: "1px solid var(--border-subtle)" }}>
              <AppButton type="submit" loading={busy}>
                {connection ? "Update GCP connection" : "Save GCP connection"}
              </AppButton>
            </Group>
          </Stack>
        </form>
      </Stack>
    </Paper>
  );
}

export function SelfServiceProvisioningViewComponent({
  token,
  baseUrl,
  onSignIn,
  onOpenConnectors,
  onOpenClusters
}: {
  token: string;
  baseUrl: string;
  onSignIn: () => void;
  onOpenConnectors?: () => void;
  onOpenClusters?: () => void;
}) {
  const api = useMemo(() => new SelfServiceProvisioningHttpAdapter(baseUrl), [baseUrl]);
  const [clusters, setClusters] = useState<readonly GKEClusterRecordModel[]>([]);
  const [gcpConnection, setGcpConnection] = useState<GCPConnectionModel | null>(null);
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
      setGcpConnection(null);
      return;
    }
    const [clustersRes, gcpRes] = await Promise.all([
      api.listClusters(token),
      api.getGcpConnection(token)
    ]);
    if (clustersRes.success) {
      setClusters(clustersRes.data);
      const key = clustersRes.data[0]?.spec.databaseEncryption?.keyName;
      if (key) setKmsKeyName((current) => current || key);
    } else {
      setNotice({ ok: false, text: clustersRes.error.message });
    }
    if (gcpRes.success) {
      setGcpConnection(gcpRes.data);
      const project = gcpRes.data?.projectId;
      if (project) setProjectId((current) => current || project);
    } else if (clustersRes.success) {
      setNotice({ ok: false, text: gcpRes.error.message });
    }
  }, [api, token]);

  useEffect(() => {
    void load();
  }, [load]);

  const handleSaveGcpConnection = async (input: GCPConnectionRequest): Promise<boolean> => {
    setBusy(true);
    const res = await api.putGcpConnection(token, input, gcpConnection?.version);
    setBusy(false);
    if (!res.success) {
      setNotice({ ok: false, text: res.error.message });
      return false;
    }
    setGcpConnection(res.data);
    setNotice({ ok: true, text: `GCP connection saved for project ${res.data.projectId} (${res.data.credentialRef}).` });
    return true;
  };

  const handleProvisionCluster = async (e: React.FormEvent) => {
    e.preventDefault();
    setBusy(true);
    const res = await api.provisionCluster(token, buildGkeClusterSpec({ clusterId, projectId, location, releaseChannel, kmsKeyName, privateCluster, backupAgentEnabled }));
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
      {notice && <NoticeAlert notice={notice} onClose={() => setNotice(null)} />}
      {onOpenConnectors ? (
        <Alert
          variant="light"
          color={gcpConnection ? THEME_STATUS_COLOR.ok : THEME_STATUS_COLOR.warn}
          title="Google Cloud Platform connection"
        >
          <Group justify="space-between" align="center" wrap="wrap" gap={8}>
            <Text size="sm">
              {gcpConnection
                ? <>Connected to project <Code>{gcpConnection.projectId}</Code>. Manage credentials and polling settings centrally in Connectors.</>
                : "Cloud provider credentials and connection settings are managed centrally in Connectors."}
            </Text>
            <AppButton intent="secondary" compact onClick={onOpenConnectors}>
              Manage cloud connections in Connectors
            </AppButton>
          </Group>
        </Alert>
      ) : (
        <GcpConnectionPanel
          connection={gcpConnection}
          busy={busy}
          onRefresh={() => void load()}
          onSave={handleSaveGcpConnection}
        />
      )}
      <SimpleGrid cols={{ base: 1, lg: 2 }} spacing={16} verticalSpacing={16}>
        <Paper withBorder p={16} w="100%" h="100%" style={{ display: "flex", flexDirection: "column" }}>
          <Stack gap={16} style={{ flex: 1 }}>
            <SectionHeader
              title="Provision hardened Google Kubernetes Engine cluster"
              actions={onOpenClusters ? (
                <AppButton intent="secondary" compact onClick={onOpenClusters}>
                  Manage existing clusters in Clusters &amp; Docker
                </AppButton>
              ) : undefined}
            />
            <form onSubmit={(e) => void handleProvisionCluster(e)} style={{ display: "flex", flexDirection: "column", flex: 1 }}>
              <Stack gap={16} style={{ flex: 1 }}>
                <SimpleGrid cols={{ base: 1, sm: 2 }} spacing={16} verticalSpacing={16}>
                  <AppTextInput clearable label="Cluster ID" description="Unique identifier for the Kubernetes cluster" required value={clusterId} onChange={(e) => setClusterId(e.currentTarget.value)} />
                  <AppTextInput clearable label="Project ID" description="Google Cloud project hosting the cluster" required value={projectId} onChange={(e) => setProjectId(e.currentTarget.value)} />
                  <RegionInput cloud="gcp" label="Location" description="Cloud region or zone for cluster control plane and nodes" required value={location} onChange={(e) => setLocation(e.currentTarget.value)} />
                  <AppSelect searchable label="Release channel" description="Managed Kubernetes upgrade cadence" value={releaseChannel} onChange={(v) => setReleaseChannel((v as ReleaseChannel) || "REGULAR")} data={["RAPID", "REGULAR", "STABLE"]} />
                </SimpleGrid>
                <AppAutocomplete label="Etcd Key Management Service key" description="Customer-managed encryption key protecting cluster etcd secrets" required data={[...new Set(clusters.map((c) => c.spec.databaseEncryption?.keyName ?? "").filter(Boolean))]} value={kmsKeyName} onChange={setKmsKeyName} />
                <Group wrap="wrap" gap={16}>
                  <AppSwitch label="Private nodes & endpoint" description="Disable public worker node addresses and restrict control plane access" checked={privateCluster} onChange={(e) => setPrivateCluster(e.currentTarget.checked)} />
                  <AppSwitch label="Backup for Google Kubernetes Engine" description="Enable scheduled cluster state and volume backups" checked={backupAgentEnabled} onChange={(e) => setBackupAgentEnabled(e.currentTarget.checked)} />
                </Group>
                <Group justify="flex-end" gap={8} mt="auto" pt={8} style={{ borderTop: "1px solid var(--border-subtle)" }}>
                  <AppButton type="submit" loading={busy}>Provision cluster</AppButton>
                </Group>
              </Stack>
            </form>
          </Stack>
        </Paper>
        <Paper withBorder p={16} w="100%" h="100%" style={{ display: "flex", flexDirection: "column" }}>
          <Stack gap={16} style={{ flex: 1 }}>
            <SectionHeader title="Provision Workload Identity binding" />
            <form onSubmit={(e) => void handleProvisionResource(e)} style={{ display: "flex", flexDirection: "column", flex: 1 }}>
              <Stack gap={16} style={{ flex: 1 }}>
                <AppTextInput clearable label="Google Service Account email" description="Cloud Identity and Access Management service account email" required value={gsaEmail} onChange={(e) => setGsaEmail(e.currentTarget.value)} />
                <SimpleGrid cols={{ base: 1, sm: 2 }} spacing={16} verticalSpacing={16}>
                  <AppTextInput clearable label="Kubernetes Service Account name" description="In-cluster service account impersonating the cloud account" required value={ksaName} onChange={(e) => setKsaName(e.currentTarget.value)} />
                  <RefInput label="Namespace" description="Namespace owning the Kubernetes Service Account" required value={namespace} onChange={(e) => setNamespace(e.currentTarget.value)} />
                </SimpleGrid>
                <SimpleGrid cols={{ base: 1, sm: 3 }} spacing={16} verticalSpacing={16}>
                  <RefInput label="Workload name" description="Workload linked to this identity binding" required value={workloadId} onChange={(e) => setWorkloadId(e.currentTarget.value)} />
                  <AppTextInput clearable label="Owner" description="Team or engineer responsible for this cloud resource" required value={owner} onChange={(e) => setOwner(e.currentTarget.value)} />
                  <AppTextInput clearable label="Cost center" description="Billing cost center attributed to this resource" required value={costCenter} onChange={(e) => setCostCenter(e.currentTarget.value)} />
                </SimpleGrid>
                <Group justify="flex-end" gap={8} mt="auto" pt={8} style={{ borderTop: "1px solid var(--border-subtle)" }}>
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
            <Table>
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
                    <Table.Td><Badge size="xs" variant="light" color={c.posture.compliant ? THEME_STATUS_COLOR.ok : THEME_STATUS_COLOR.danger} className="tabular-nums">{c.posture.compliant ? "Compliant" : `Drift (${c.posture.driftCount})`}</Badge></Table.Td>
                    <Table.Td ta="right">
                      <AppButton compact intent="secondary" onClick={() => void handleValidatePosture(c.spec.clusterId)}>Validate posture</AppButton>
                    </Table.Td>
                  </Table.Tr>
                ))}
              </Table.Tbody>
            </Table>
          </Table.ScrollContainer>
          {!clusters.length && <Alert variant="light" color={THEME_STATUS_COLOR.neutral}>No clusters provisioned yet.</Alert>}
        </Stack>
      </Paper>
      <VotingPanel token={token} baseUrl={baseUrl} />
      {posture && (
        <Paper
          withBorder
          p={16}
          radius="lg"
          bg="var(--bg-surface)"
          style={{ borderLeft: `3px solid var(--mantine-color-${posture.compliant ? THEME_STATUS_COLOR.ok : THEME_STATUS_COLOR.danger}-6)` }}
        >
          <Stack gap={12}>
            <Group justify="space-between" wrap="wrap" gap={8}>
              <Text size="sm" fw={600} c="var(--text-primary)" style={{ letterSpacing: "-0.015em" }}>
                Posture report: <Code>{posture.clusterId}</Code>
              </Text>
              <Group gap={8}>
                <Badge size="xs" radius="sm" variant="dot" color={posture.compliant ? THEME_STATUS_COLOR.ok : THEME_STATUS_COLOR.danger}>
                  {posture.compliant ? "Compliant" : "Non-compliant"}
                </Badge>
                <AppButton compact intent="ghost" onClick={() => setPosture(null)}>Dismiss</AppButton>
              </Group>
            </Group>
            <SimpleGrid cols={{ base: 1, sm: 3 }} spacing={8} verticalSpacing={8}>
              <Paper withBorder radius="md" p={12} bg="var(--bg-canvas)">
                <Stack gap={4}>
                  <Text fz={11} c="var(--text-muted)" fw={500} tt="uppercase" style={{ letterSpacing: "0.05em" }}>Status</Text>
                  <Text fz={20} lh={1.2} fw={600} c={posture.compliant ? THEME_STATUS_COLOR.ok : THEME_STATUS_COLOR.danger} style={{ letterSpacing: "-0.02em" }}>
                    {posture.compliant ? "Compliant" : "Drift"}
                  </Text>
                </Stack>
              </Paper>
              <Paper withBorder radius="md" p={12} bg="var(--bg-canvas)">
                <Stack gap={4}>
                  <Text fz={11} c="var(--text-muted)" fw={500} tt="uppercase" style={{ letterSpacing: "0.05em" }}>Checks passed</Text>
                  <Text fz={20} lh={1.2} fw={600} className="tabular-nums" style={{ letterSpacing: "-0.02em" }}>
                    {posture.checks.filter((ch) => ch.passed).length}/{posture.checks.length}
                  </Text>
                </Stack>
              </Paper>
              <Paper withBorder radius="md" p={12} bg="var(--bg-canvas)">
                <Stack gap={4}>
                  <Text fz={11} c="var(--text-muted)" fw={500} tt="uppercase" style={{ letterSpacing: "0.05em" }}>Drift count</Text>
                  <Text fz={20} lh={1.2} fw={600} c={posture.driftCount > 0 ? THEME_STATUS_COLOR.warn : THEME_STATUS_COLOR.ok} className="tabular-nums" style={{ letterSpacing: "-0.02em" }}>
                    {posture.driftCount}
                  </Text>
                </Stack>
              </Paper>
            </SimpleGrid>
          </Stack>
        </Paper>
      )}
      {manifest && (
        <Paper withBorder p={16} radius="lg" w="100%" bg="var(--bg-surface)">
          <Stack gap={12}>
            <SectionHeader title="Generated Kubernetes Config Connector manifest" badge={<Code className="tabular-nums">{manifest.resource_id}</Code>} />
            <Box
              style={{
                border: "1px solid var(--border-subtle)",
                borderRadius: "var(--mantine-radius-md)",
                overflow: "hidden",
                background: "var(--bg-terminal)"
              }}
            >
              <Group justify="space-between" px={12} py={6} style={{ borderBottom: "1px solid rgba(255, 255, 255, 0.08)" }}>
                <Text fz={11} fw={500} ff="var(--mantine-font-family-monospace)" c="var(--fg-terminal)">manifest.yaml</Text>
                <Text fz={11} ff="var(--mantine-font-family-monospace)" c="var(--fg-terminal-muted)">YAML</Text>
              </Group>
              <ScrollArea.Autosize mah={320}>
                <Code block bg="var(--bg-terminal)" c="var(--fg-terminal)" p={16} style={{ borderRadius: 0 }}>
                  {manifest.manifest_yaml}
                </Code>
              </ScrollArea.Autosize>
            </Box>
          </Stack>
        </Paper>
      )}
      <Paper withBorder p={16} radius="lg" w="100%" bg="var(--bg-surface)">
        <Stack gap={12}>
          <SectionHeader title="Reconcile cloud resource ledger" />
          <form onSubmit={(e) => void handleReconcile(e)}>
            <Grid align="flex-end" gap={8}>
              <Grid.Col span={{ base: 12, sm: 9 }}>
                <AppTextInput clearable label="Active workload IDs (comma-separated)" description="Identifiers of currently active workloads used to detect orphaned cloud resources" value={activeIds} onChange={(e) => setActiveIds(e.currentTarget.value)} />
              </Grid.Col>
              <Grid.Col span={{ base: 12, sm: 3 }}>
                <AppButton type="submit" intent="secondary" fullWidth loading={busy}>Reconcile ledger</AppButton>
              </Grid.Col>
            </Grid>
          </form>
          {ledgerReport && (
            <SimpleGrid cols={{ base: 1, sm: 3 }} spacing={8} verticalSpacing={8}>
              <Paper withBorder radius="md" p={12} bg="var(--bg-canvas)">
                <Stack gap={4}>
                  <Text fz={11} c="var(--text-muted)" fw={500} tt="uppercase" style={{ letterSpacing: "0.05em" }}>Managed</Text>
                  <Text fz={22} lh={1.15} fw={600} c="var(--text-primary)" className="tabular-nums" style={{ letterSpacing: "-0.02em" }}>{ledgerReport.total_managed}</Text>
                </Stack>
              </Paper>
              <Paper withBorder radius="md" p={12} bg="var(--bg-canvas)">
                <Stack gap={4}>
                  <Text fz={11} c="var(--text-muted)" fw={500} tt="uppercase" style={{ letterSpacing: "0.05em" }}>Active</Text>
                  <Text fz={22} lh={1.15} fw={600} c={ledgerReport.active_count > 0 ? THEME_STATUS_COLOR.ok : "var(--text-primary)"} className="tabular-nums" style={{ letterSpacing: "-0.02em" }}>{ledgerReport.active_count}</Text>
                </Stack>
              </Paper>
              <Paper withBorder radius="md" p={12} bg="var(--bg-canvas)">
                <Stack gap={4}>
                  <Text fz={11} c="var(--text-muted)" fw={500} tt="uppercase" style={{ letterSpacing: "0.05em" }}>Orphaned</Text>
                  <Group gap={8} align="center">
                    <Text fz={22} lh={1.15} fw={600} c={ledgerReport.orphaned_count > 0 ? THEME_STATUS_COLOR.warn : "var(--text-primary)"} className="tabular-nums" style={{ letterSpacing: "-0.02em" }}>{ledgerReport.orphaned_count}</Text>
                    <Badge size="xs" radius="sm" variant="light" color={ledgerReport.orphaned_count > 0 ? THEME_STATUS_COLOR.warn : THEME_STATUS_COLOR.ok}>
                      {ledgerReport.orphaned_count > 0 ? "Needs cleanup" : "Clean"}
                    </Badge>
                  </Group>
                </Stack>
              </Paper>
            </SimpleGrid>
          )}
        </Stack>
      </Paper>
    </Stack>
  );
}
