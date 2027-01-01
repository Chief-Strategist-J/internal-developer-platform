"use client";

import React, { useCallback, useEffect, useMemo, useState } from "react";
import { FIELD_RULES } from "../../../shared/field-rules";
import { newIdempotencyKey } from "../../../shared/utils.keys";
import { Alert, Badge, Code, Grid, Group, Paper, ScrollArea, SimpleGrid, Stack, Table, Text } from "@mantine/core";
import { AppButton } from "../../../shared/ui/action-button";
import { AppNumberInput, AppSelect, AppTextInput } from "../../../shared/ui/inputs";
import { NoticeAlert } from "../../../shared/ui/problem-alert";
import { RefInput } from "../../../shared/ui/ref-input";
import { SectionHeader } from "../../../shared/ui/section-header";
import { SignInRequired } from "../../../shared/ui/sign-in-required";
import {
  DeploymentStrategy,
  extractWorkloadDefaults,
  IncidentTier,
  IncidentTimelineEventModel,
  KubernetesWorkloadProvisioningHttpAdapter,
  WorkloadProvisionRecordModel,
  WorkloadProvisionResultModel,
  WorkloadStatus
} from "../adapter/kubernetes-workload-provisioning.adapter";

const STATUS_COLORS: Record<WorkloadStatus, string> = {
  SUBMITTED: "olive",
  VALIDATED: "olive",
  ADMITTED: "olive",
  PROVISIONING: "olive",
  ACTIVE: "green",
  OBSERVED_READY: "green",
  DEGRADED: "orange",
  REJECTED: "red",
  DECOMMISSIONING: "orange",
  DECOMMISSIONED: "gray"
};

export function KubernetesWorkloadProvisioningViewComponent({
  token,
  baseUrl,
  onSignIn,
  onOpenIncidents
}: {
  token: string;
  baseUrl: string;
  onSignIn: () => void;
  onOpenIncidents?: () => void;
}) {
  const api = useMemo(() => new KubernetesWorkloadProvisioningHttpAdapter(baseUrl), [baseUrl]);
  const [timeline, setTimeline] = useState<readonly IncidentTimelineEventModel[]>([]);
  const [lookupId, setLookupId] = useState("");
  const [workloads, setWorkloads] = useState<readonly WorkloadProvisionRecordModel[]>([]);
  const workloadOptions = workloads.map((w) => ({ value: w.id, label: `${w.workloadName} (${w.namespace}) · ${w.id}` }));
  const [inspected, setInspected] = useState<WorkloadProvisionRecordModel | null>(null);
  const [provisioned, setProvisioned] = useState<WorkloadProvisionResultModel | null>(null);
  const [notice, setNotice] = useState<{ ok: boolean; text: string } | null>(null);
  const [busy, setBusy] = useState(false);

  const [tenantId, setTenantId] = useState(() => extractWorkloadDefaults(token).tenantId);
  const [serviceId, setServiceId] = useState("");
  const [namespace, setNamespace] = useState("");
  const [workloadName, setWorkloadName] = useState("");
  const [image, setImage] = useState("");
  const [replicas, setReplicas] = useState(2);
  const [cpuRequest, setCpuRequest] = useState("100m");
  const [cpuLimit, setCpuLimit] = useState("500m");
  const [memoryRequest, setMemoryRequest] = useState("128Mi");
  const [memoryLimit, setMemoryLimit] = useState("512Mi");
  const [strategy, setStrategy] = useState<DeploymentStrategy>("Canary");
  const [incidentTier, setIncidentTier] = useState<IncidentTier>("TIER_2");
  const [onCallPager, setOnCallPager] = useState("");
  const [runbookUrl, setRunbookUrl] = useState("");

  const [eventWorkloadId, setEventWorkloadId] = useState("");
  const [eventType, setEventType] = useState("DEPLOYED");
  const [eventDescription, setEventDescription] = useState("");

  useEffect(() => {
    const defaults = extractWorkloadDefaults(token);
    if (defaults.tenantId) setTenantId(defaults.tenantId);
  }, [token]);

  const loadTimeline = useCallback(async () => {
    if (!token) {
      setTimeline([]);
      return;
    }
    const [listed, res] = await Promise.all([api.listWorkloads(token), api.listTimelineEvents(token)]);
    if (listed.success) setWorkloads(listed.data);
    if (!res.success) {
      setNotice({ ok: false, text: res.error.message });
      return;
    }
    setTimeline(res.data);
  }, [api, token]);

  useEffect(() => {
    void loadTimeline();
  }, [loadTimeline]);

  const handleProvision = async (e: React.FormEvent) => {
    e.preventDefault();
    setBusy(true);
    const idempotencyKey = newIdempotencyKey();
    const res = await api.provisionWorkload(token, {
      id: `wl-${Date.now()}`,
      tenantId: tenantId.trim(),
      serviceId: serviceId.trim(),
      namespace: namespace.trim(),
      workloadName: workloadName.trim(),
      image: image.trim(),
      cpuRequest: cpuRequest.trim(),
      cpuLimit: cpuLimit.trim(),
      memoryRequest: memoryRequest.trim(),
      memoryLimit: memoryLimit.trim(),
      replicas,
      strategy,
      idempotencyKey,
      incidentTier,
      ...(onCallPager.trim() ? { onCallPager: onCallPager.trim() } : {}),
      ...(runbookUrl.trim() ? { runbookUrl: runbookUrl.trim() } : {})
    });
    setBusy(false);
    if (!res.success) {
      setNotice({ ok: false, text: res.error.message });
      return;
    }
    setProvisioned(res.data);
    setInspected(res.data.provision);
    setLookupId(res.data.provision.id);
    setEventWorkloadId(res.data.provision.id);
    setNotice({ ok: true, text: res.data.message || `Workload ${res.data.provision.workloadName} provisioned.` });
    await loadTimeline();
  };

  const handleLookup = async (e: React.FormEvent) => {
    e.preventDefault();
    if (!lookupId.trim()) return;
    setBusy(true);
    const res = await api.getWorkload(token, lookupId.trim());
    setBusy(false);
    if (!res.success) {
      setNotice({ ok: false, text: res.error.message });
      return;
    }
    setInspected(res.data);
  };

  const handleRecordEvent = async (e: React.FormEvent) => {
    e.preventDefault();
    setBusy(true);
    const defaults = extractWorkloadDefaults(token);
    const res = await api.recordTimelineEvent(token, {
      id: `evt-${Date.now()}`,
      tenantId: tenantId.trim() || defaults.tenantId,
      workloadId: eventWorkloadId.trim(),
      eventType: eventType.trim(),
      description: eventDescription.trim(),
      actor: defaults.actor || "portal-operator",
      createdAt: new Date().toISOString()
    });
    setBusy(false);
    if (!res.success) {
      setNotice({ ok: false, text: res.error.message });
      return;
    }
    setEventDescription("");
    setNotice({ ok: true, text: `Timeline event ${res.data.eventType} recorded.` });
    await loadTimeline();
  };

  if (!token) {
    return <SignInRequired title="Sign in to provision Kubernetes workloads" onSignIn={onSignIn} />;
  }

  return (
    <Stack gap={16} w="100%">
      {notice && <NoticeAlert notice={notice} onClose={() => setNotice(null)} />}
      <Paper withBorder p={16} w="100%">
        <Stack gap={8}>
          <SectionHeader title="Provision hardened Kubernetes workload" />
          <form onSubmit={(e) => void handleProvision(e)}>
            <Stack gap={8}>
              <SimpleGrid cols={{ base: 1, sm: 2, lg: 4 }} spacing={8} verticalSpacing={8}>
                <RefInput label="Tenant ID" description="Tenant identifier owning this workload" required value={tenantId} onChange={(e) => setTenantId(e.currentTarget.value)} />
                <RefInput label="Service ID" description="Catalog service identifier mapped to this workload" required value={serviceId} onChange={(e) => setServiceId(e.currentTarget.value)} />
                <RefInput label="Namespace" description="Kubernetes namespace isolating the deployment" required {...FIELD_RULES.dnsLabel} value={namespace} onChange={(e) => setNamespace(e.currentTarget.value)} />
                <RefInput label="Workload name" description="Kubernetes Deployment name for the workload" required {...FIELD_RULES.dnsLabel} value={workloadName} onChange={(e) => setWorkloadName(e.currentTarget.value)} />
                <AppTextInput clearable label="Container image" description="Digest-pinned container image reference" required {...FIELD_RULES.stableImageRef} value={image} onChange={(e) => setImage(e.currentTarget.value)} />
                <AppNumberInput showStepper label="Replicas" description="Desired pod replica count for the workload" min={1} max={100} value={replicas} onChange={(v) => setReplicas(Number(v) || 1)} />
                <AppSelect
                  searchable
                  label="Strategy"
                  description="Rollout strategy used when updating pod revisions"
                  value={strategy}
                  onChange={(v) => setStrategy((v as DeploymentStrategy) || "Canary")}
                  data={["Canary", "RollingUpdate", "Recreate"]}
                />
                <AppSelect
                  searchable
                  label="Incident tier"
                  description="Reliability tier determining pager and runbook requirements"
                  value={incidentTier}
                  onChange={(v) => setIncidentTier((v as IncidentTier) || "TIER_2")}
                  data={["TIER_0", "TIER_1", "TIER_2", "TIER_3"]}
                />
                <AppTextInput clearable label="CPU request" description="Guaranteed processor allocation per pod" required {...FIELD_RULES.cpu} value={cpuRequest} onChange={(e) => setCpuRequest(e.currentTarget.value)} />
                <AppTextInput clearable label="CPU limit" description="Maximum processor ceiling per pod" required {...FIELD_RULES.cpu} value={cpuLimit} onChange={(e) => setCpuLimit(e.currentTarget.value)} />
                <AppTextInput clearable label="Memory request" description="Guaranteed memory reservation per pod" required {...FIELD_RULES.memory} value={memoryRequest} onChange={(e) => setMemoryRequest(e.currentTarget.value)} />
                <AppTextInput clearable label="Memory limit" description="Maximum memory ceiling per pod" required {...FIELD_RULES.memory} value={memoryLimit} onChange={(e) => setMemoryLimit(e.currentTarget.value)} />
              </SimpleGrid>
              <SimpleGrid cols={{ base: 1, sm: 2 }} spacing={8} verticalSpacing={8}>
                <AppTextInput clearable label="On-call pager (required for Tier 0 and Tier 1)" description="Escalation target notified for high-tier workload alerts" value={onCallPager} onChange={(e) => setOnCallPager(e.currentTarget.value)} />
                <AppTextInput clearable label="Runbook web address" description="Operational recovery guide linked in alert payloads" value={runbookUrl} onChange={(e) => setRunbookUrl(e.currentTarget.value)} />
              </SimpleGrid>
              <Group justify="flex-end" gap={8}>
                <AppButton type="submit" loading={busy}>Provision workload</AppButton>
              </Group>
            </Stack>
          </form>
        </Stack>
      </Paper>
      <SimpleGrid cols={{ base: 1, lg: 2 }} spacing={16} verticalSpacing={16}>
        <Paper withBorder p={16} w="100%" h="100%" style={{ display: "flex", flexDirection: "column" }}>
          <Stack gap={16} style={{ flex: 1 }}>
            <SectionHeader title="Inspect workload by ID" />
            <form onSubmit={(e) => void handleLookup(e)} style={{ marginTop: "auto" }}>
              <Grid align="flex-end" gap={16}>
                <Grid.Col span={{ base: 12, sm: 9 }}>
                  <AppSelect label="Workload" description="Provisioned workload to inspect" required searchable clearable data={workloadOptions} emptyMessage="Provision a workload first" value={lookupId || null} onChange={(v) => setLookupId(v ?? "")} />
                </Grid.Col>
                <Grid.Col span={{ base: 12, sm: 3 }}>
                  <AppButton type="submit" intent="secondary" fullWidth loading={busy}>Fetch</AppButton>
                </Grid.Col>
              </Grid>
            </form>
          </Stack>
        </Paper>
        <Paper withBorder p={16} w="100%" h="100%" style={{ display: "flex", flexDirection: "column" }}>
          <Stack gap={16} style={{ flex: 1 }}>
            <SectionHeader title="Record timeline event" />
            <form onSubmit={(e) => void handleRecordEvent(e)} style={{ marginTop: "auto" }}>
              <Grid align="flex-end" gap={16}>
                <Grid.Col span={{ base: 12, sm: 4 }}>
                  <AppSelect label="Workload" description="Target workload associated with this event" required searchable clearable data={workloadOptions} emptyMessage="Provision a workload first" value={eventWorkloadId || null} onChange={(v) => setEventWorkloadId(v ?? "")} />
                </Grid.Col>
                <Grid.Col span={{ base: 12, sm: 3 }}>
                  <AppTextInput clearable label="Type" description="Short event classification code" required value={eventType} onChange={(e) => setEventType(e.currentTarget.value)} />
                </Grid.Col>
                <Grid.Col span={{ base: 12, sm: 3 }}>
                  <AppTextInput clearable label="Description" description="Summary of what happened during the incident" required value={eventDescription} onChange={(e) => setEventDescription(e.currentTarget.value)} />
                </Grid.Col>
                <Grid.Col span={{ base: 12, sm: 2 }}>
                  <AppButton type="submit" intent="secondary" fullWidth loading={busy}>Record</AppButton>
                </Grid.Col>
              </Grid>
            </form>
          </Stack>
        </Paper>
      </SimpleGrid>
      {inspected && (
        <Alert color="olive" title={`Workload ${inspected.workloadName} (${inspected.id})`}>
          <Group wrap="wrap" gap={8}>
            <Badge size="xs" variant="dot" color={STATUS_COLORS[inspected.status]}>{inspected.status}</Badge>
            <Text size="sm" className="tabular-nums">Namespace: {inspected.namespace} · Strategy: {inspected.strategy} · Replicas: {inspected.replicas}</Text>
          </Group>
        </Alert>
      )}
      {provisioned && (
        <Paper withBorder p={16} w="100%">
          <Stack gap={8}>
            <SectionHeader title="Generated Deployment YAML" />
            <ScrollArea.Autosize mah={320}>
              <Code block>{provisioned.manifests.deploymentYaml}</Code>
            </ScrollArea.Autosize>
          </Stack>
        </Paper>
      )}
      <Paper withBorder p={16} w="100%">
        <Stack gap={8}>
          <SectionHeader
            title="Workload event history"
            subtitle="Deployment and lifecycle events scoped to provisioned workloads, separate from platform Incidents."
            count={timeline.length}
            actions={
              <Group gap={8} wrap="wrap">
                {onOpenIncidents && (
                  <AppButton intent="secondary" compact onClick={onOpenIncidents}>Open Incidents</AppButton>
                )}
                <AppButton intent="secondary" compact loading={busy} onClick={() => void loadTimeline()}>Refresh</AppButton>
              </Group>
            }
          />
          <Table.ScrollContainer minWidth={680}>
            <Table>
              <Table.Thead>
                <Table.Tr>
                  <Table.Th>Workload</Table.Th>
                  <Table.Th>Event</Table.Th>
                  <Table.Th>Description</Table.Th>
                  <Table.Th>Actor</Table.Th>
                  <Table.Th>Time</Table.Th>
                </Table.Tr>
              </Table.Thead>
              <Table.Tbody>
                {timeline.map((ev) => (
                  <Table.Tr key={ev.id}>
                    <Table.Td><Code className="tabular-nums">{ev.workloadId}</Code></Table.Td>
                    <Table.Td><Badge size="xs" variant="light">{ev.eventType}</Badge></Table.Td>
                    <Table.Td>{ev.description}</Table.Td>
                    <Table.Td>{ev.actor}</Table.Td>
                    <Table.Td className="tabular-nums" style={{ whiteSpace: "nowrap" }}>{new Date(ev.createdAt).toLocaleString()}</Table.Td>
                  </Table.Tr>
                ))}
              </Table.Tbody>
            </Table>
          </Table.ScrollContainer>
          {!timeline.length && <Alert variant="light" color="gray">No timeline events recorded yet.</Alert>}
        </Stack>
      </Paper>
    </Stack>
  );
}
