"use client";

import { RefInput } from "../../../shared/ui/ref-input";
import { SignInRequired } from "../../../shared/ui/sign-in-required";
import React, { useCallback, useEffect, useMemo, useState } from "react";
import { Alert, Badge, Button, Code, Grid, Group, NumberInput, Paper, ScrollArea, Select, SimpleGrid, Stack, Table, Text, TextInput, Title } from "@mantine/core";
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

export function KubernetesWorkloadProvisioningViewComponent({ token, baseUrl, onSignIn }: { token: string; baseUrl: string; onSignIn: () => void }) {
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
  const [namespace, setNamespace] = useState("payments");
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
    const listed = await api.listWorkloads(token);
    if (listed.success) setWorkloads(listed.data);
    const res = await api.listTimelineEvents(token);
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
    const idempotencyKey = crypto.randomUUID();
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
    <Stack>
      {notice && (
        <Alert color={notice.ok ? "green" : "red"} withCloseButton onClose={() => setNotice(null)}>
          {notice.text}
        </Alert>
      )}
      <Paper withBorder p="md">
        <Stack gap="sm">
          <Title order={4}>Provision hardened Kubernetes workload</Title>
          <form onSubmit={(e) => void handleProvision(e)}>
            <Stack gap="sm">
              <SimpleGrid cols={{ base: 1, sm: 3 }}>
                <RefInput label="Tenant ID" required value={tenantId} onChange={(e) => setTenantId(e.currentTarget.value)} />
                <RefInput label="Service ID" placeholder="payments-api" required value={serviceId} onChange={(e) => setServiceId(e.currentTarget.value)} />
                <RefInput label="Namespace" placeholder="payments" required value={namespace} onChange={(e) => setNamespace(e.currentTarget.value)} />
              </SimpleGrid>
              <SimpleGrid cols={{ base: 1, sm: 3 }}>
                <RefInput label="Workload name" placeholder="payments-worker" required value={workloadName} onChange={(e) => setWorkloadName(e.currentTarget.value)} />
                <TextInput label="Container image" placeholder="ghcr.io/org/app@sha256:..." required value={image} onChange={(e) => setImage(e.currentTarget.value)} />
                <NumberInput label="Replicas" min={1} max={100} value={replicas} onChange={(v) => setReplicas(Number(v) || 1)} />
              </SimpleGrid>
              <SimpleGrid cols={{ base: 2, sm: 4 }}>
                <TextInput label="CPU request" required value={cpuRequest} onChange={(e) => setCpuRequest(e.currentTarget.value)} />
                <TextInput label="CPU limit" required value={cpuLimit} onChange={(e) => setCpuLimit(e.currentTarget.value)} />
                <TextInput label="Memory request" required value={memoryRequest} onChange={(e) => setMemoryRequest(e.currentTarget.value)} />
                <TextInput label="Memory limit" required value={memoryLimit} onChange={(e) => setMemoryLimit(e.currentTarget.value)} />
              </SimpleGrid>
              <SimpleGrid cols={{ base: 1, sm: 2, md: 4 }}>
                <Select
                  label="Strategy"
                  value={strategy}
                  onChange={(v) => setStrategy((v as DeploymentStrategy) || "Canary")}
                  data={["Canary", "RollingUpdate", "Recreate"]}
                />
                <Select
                  label="Incident tier"
                  value={incidentTier}
                  onChange={(v) => setIncidentTier((v as IncidentTier) || "TIER_2")}
                  data={["TIER_0", "TIER_1", "TIER_2", "TIER_3"]}
                />
                <TextInput label="On-call pager (required T0/T1)" value={onCallPager} onChange={(e) => setOnCallPager(e.currentTarget.value)} />
                <TextInput label="Runbook URL" placeholder="https://runbooks.internal/..." value={runbookUrl} onChange={(e) => setRunbookUrl(e.currentTarget.value)} />
              </SimpleGrid>
              <Group justify="flex-end">
                <Button type="submit" loading={busy}>Provision workload</Button>
              </Group>
            </Stack>
          </form>
        </Stack>
      </Paper>
      <SimpleGrid cols={{ base: 1, md: 2 }}>
        <Paper withBorder p="md">
          <Stack gap="sm">
            <Title order={5}>Inspect workload by ID</Title>
            <form onSubmit={(e) => void handleLookup(e)}>
              <Group align="flex-end" wrap="wrap" gap="sm">
                <Select label="Workload" required searchable data={workloadOptions} nothingFoundMessage="Provision a workload first" value={lookupId || null} onChange={(v) => setLookupId(v ?? "")} style={{ flex: "1 1 220px" }} />
                <Button type="submit" variant="default" loading={busy}>Fetch</Button>
              </Group>
            </form>
          </Stack>
        </Paper>
        <Paper withBorder p="md">
          <Stack gap="sm">
            <Title order={5}>Record timeline event</Title>
            <form onSubmit={(e) => void handleRecordEvent(e)}>
              <Grid align="flex-end" gutter="sm">
                <Grid.Col span={{ base: 12, sm: 4 }}>
                  <Select label="Workload" required searchable data={workloadOptions} nothingFoundMessage="Provision a workload first" value={eventWorkloadId || null} onChange={(v) => setEventWorkloadId(v ?? "")} />
                </Grid.Col>
                <Grid.Col span={{ base: 12, sm: 3 }}>
                  <TextInput label="Type" required value={eventType} onChange={(e) => setEventType(e.currentTarget.value)} />
                </Grid.Col>
                <Grid.Col span={{ base: 12, sm: 3 }}>
                  <TextInput label="Description" required value={eventDescription} onChange={(e) => setEventDescription(e.currentTarget.value)} />
                </Grid.Col>
                <Grid.Col span={{ base: 12, sm: 2 }}>
                  <Button type="submit" variant="default" fullWidth loading={busy}>Record</Button>
                </Grid.Col>
              </Grid>
            </form>
          </Stack>
        </Paper>
      </SimpleGrid>
      {inspected && (
        <Alert color="olive" title={`Workload ${inspected.workloadName} (${inspected.id})`}>
          <Group wrap="wrap" gap="sm">
            <Badge size="xs" variant="dot" color={STATUS_COLORS[inspected.status]}>{inspected.status}</Badge>
            <Text size="sm" style={{ fontVariantNumeric: "tabular-nums" }}>Namespace: {inspected.namespace} · Strategy: {inspected.strategy} · Replicas: {inspected.replicas}</Text>
          </Group>
        </Alert>
      )}
      {provisioned && (
        <Paper withBorder p="md">
          <Stack gap="xs">
            <Title order={5}>Generated Deployment YAML</Title>
            <ScrollArea.Autosize mah={320}>
              <Code block>{provisioned.manifests.deploymentYaml}</Code>
            </ScrollArea.Autosize>
          </Stack>
        </Paper>
      )}
      <Paper withBorder p="md">
        <Stack gap="sm">
          <Group justify="space-between" wrap="wrap" gap="sm">
            <Title order={4}>Incident timeline events ({timeline.length})</Title>
            <Button variant="default" size="xs" loading={busy} onClick={() => void loadTimeline()}>Refresh</Button>
          </Group>
          <Table.ScrollContainer minWidth={680}>
            <Table striped>
              <Table.Thead>
                <Table.Tr><Table.Th>Workload</Table.Th><Table.Th>Event</Table.Th><Table.Th>Description</Table.Th><Table.Th>Actor</Table.Th><Table.Th>Time</Table.Th></Table.Tr>
              </Table.Thead>
              <Table.Tbody>
                {timeline.map((ev) => (
                  <Table.Tr key={ev.id}>
                    <Table.Td><Code style={{ fontVariantNumeric: "tabular-nums" }}>{ev.workloadId}</Code></Table.Td>
                    <Table.Td><Badge size="xs" variant="light">{ev.eventType}</Badge></Table.Td>
                    <Table.Td>{ev.description}</Table.Td>
                    <Table.Td>{ev.actor}</Table.Td>
                    <Table.Td style={{ fontVariantNumeric: "tabular-nums", whiteSpace: "nowrap" }}>{new Date(ev.createdAt).toLocaleString()}</Table.Td>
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
