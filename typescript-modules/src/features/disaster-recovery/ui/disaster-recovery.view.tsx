"use client";

import { RefInput } from "../../../shared/ui/ref-input";
import { SignInRequired } from "../../../shared/ui/sign-in-required";
import React, { useCallback, useEffect, useMemo, useState } from "react";
import { Alert, Autocomplete, Badge, Button, Code, Grid, Group, NumberInput, Paper, Select, SimpleGrid, Stack, Switch, Table, Text, TextInput, Title } from "@mantine/core";
import {
  DisasterRecoveryHttpAdapter,
  DisasterScope,
  DRDataStoreType,
  DRPlanModel,
  DRSecretSyncSource,
  DRTopology,
  FailoverMode,
  LiveRPOResultModel,
  ReadinessCheckResultModel
} from "../adapter/disaster-recovery.adapter";

function subjectOf(token: string): string {
  try {
    const claims = JSON.parse(atob((token.split(".")[1] ?? "").replaceAll("-", "+").replaceAll("_", "/"))) as { sub?: string };
    return claims.sub ?? "";
  } catch {
    return "";
  }
}

function statusColor(status: string): string {
  if (status === "READY" || status === "NORMAL") return "green";
  if (status === "NOT_READY" || status === "DEGRADED" || status === "ABORTED") return "red";
  if (status === "FAILED_OVER" || status === "DECLARED") return "orange";
  return "olive";
}

export function DisasterRecoveryViewComponent({ token, baseUrl, onSignIn }: { token: string; baseUrl: string; onSignIn: () => void }) {
  const api = useMemo(() => new DisasterRecoveryHttpAdapter(baseUrl), [baseUrl]);
  const [plans, setPlans] = useState<readonly DRPlanModel[]>([]);
  const [readiness, setReadiness] = useState<ReadinessCheckResultModel | null>(null);
  const [liveRpo, setLiveRpo] = useState<LiveRPOResultModel | null>(null);
  const [notice, setNotice] = useState<{ ok: boolean; text: string } | null>(null);
  const [busy, setBusy] = useState(false);

  const [planName, setPlanName] = useState("");
  const [incidentTier, setIncidentTier] = useState<"TIER_0" | "TIER_1" | "TIER_2">("TIER_1");
  const [primaryRegion, setPrimaryRegion] = useState("us-central1");
  const [drRegion, setDrRegion] = useState("us-east1");
  const [topology, setTopology] = useState<DRTopology>("WARM_STANDBY");
  const [targetRtoSeconds, setTargetRtoSeconds] = useState(900);
  const [targetRpoSeconds, setTargetRpoSeconds] = useState(60);
  const [dataStoreType, setDataStoreType] = useState<DRDataStoreType>("CLOUD_SQL");
  const [secretSyncSource, setSecretSyncSource] = useState<DRSecretSyncSource>("GOOGLE_SECRET_MANAGER");
  const [primaryClusterId, setPrimaryClusterId] = useState("gke-primary-01");
  const [drClusterId, setDrClusterId] = useState("gke-dr-01");

  const [opPlanId, setOpPlanId] = useState("");
  const [incidentScope, setIncidentScope] = useState<DisasterScope>("REGION");
  const [declarer, setDeclarer] = useState("sre-lead");
  const [evidenceLink, setEvidenceLink] = useState("https://grafana.internal/d/dr");
  const [incidentId, setIncidentId] = useState("");
  const [failoverMode, setFailoverMode] = useState<FailoverMode>("SWITCHOVER");
  const [syntheticOnly, setSyntheticOnly] = useState(true);

  const regions = [...new Set([primaryRegion, drRegion, ...plans.flatMap((p) => [p.primaryRegion, p.drRegion])].filter(Boolean))];

  useEffect(() => {
    const subject = subjectOf(token);
    if (subject) setDeclarer(subject);
  }, [token]);

  const load = useCallback(async () => {
    if (!token) {
      setPlans([]);
      return;
    }
    const res = await api.listPlans(token);
    if (!res.success) {
      setNotice({ ok: false, text: res.error.message });
      return;
    }
    setPlans(res.data);
    const firstPlan = res.data[0];
    if (firstPlan && !opPlanId) {
      setOpPlanId(firstPlan.id || firstPlan.publicId);
    }
  }, [api, token, opPlanId]);

  useEffect(() => {
    void load();
  }, [load]);

  const handleCreatePlan = async (e: React.FormEvent) => {
    e.preventDefault();
    setBusy(true);
    const res = await api.createPlan(token, {
      planName: planName.trim(),
      incidentTier,
      primaryRegion: primaryRegion.trim(),
      drRegion: drRegion.trim(),
      topology,
      targetRtoSeconds,
      targetRpoSeconds,
      dataStoreType,
      secretSyncSource,
      primaryClusterId: primaryClusterId.trim(),
      drClusterId: drClusterId.trim()
    });
    setBusy(false);
    if (!res.success) {
      setNotice({ ok: false, text: res.error.message });
      return;
    }
    setPlanName("");
    setOpPlanId(res.data.id || res.data.publicId);
    setNotice({ ok: true, text: `DR plan ${res.data.planName} created.` });
    await load();
  };

  const handleReadiness = async (id: string) => {
    setBusy(true);
    const res = await api.checkReadiness(token, id);
    setBusy(false);
    if (!res.success) {
      setNotice({ ok: false, text: res.error.message });
      return;
    }
    setReadiness(res.data);
    await load();
  };

  const handleRpo = async (id: string) => {
    setBusy(true);
    const res = await api.getLiveRpo(token, id);
    setBusy(false);
    if (!res.success) {
      setNotice({ ok: false, text: res.error.message });
      return;
    }
    setLiveRpo(res.data);
  };

  const handleRunDrill = async (id: string) => {
    setBusy(true);
    const res = await api.runDrill(token, {
      planId: id,
      scope: "REGION",
      initiator: declarer.trim() || "sre-lead",
      syntheticOnly
    });
    setBusy(false);
    if (!res.success) {
      setNotice({ ok: false, text: res.error.message });
      return;
    }
    setNotice({
      ok: res.data.passed,
      text: `Drill ${res.data.publicId || res.data.id}: RTO ${res.data.measuredRtoSecs}s, RPO ${res.data.measuredRpoSecs}s (${res.data.passed ? "PASSED" : "FAILED"}).`
    });
    await load();
  };

  const handleDeclareIncident = async (e: React.FormEvent) => {
    e.preventDefault();
    setBusy(true);
    const res = await api.declareIncident(token, {
      planId: opPlanId.trim(),
      scope: incidentScope,
      declarer: declarer.trim(),
      evidenceLinks: [evidenceLink.trim()]
    });
    setBusy(false);
    if (!res.success) {
      setNotice({ ok: false, text: res.error.message });
      return;
    }
    setIncidentId(res.data.id || res.data.publicId);
    setNotice({ ok: true, text: `DR incident ${res.data.id || res.data.publicId} declared.` });
  };

  const handleInitiateFailover = async (e: React.FormEvent) => {
    e.preventDefault();
    setBusy(true);
    const res = await api.initiateFailover(token, {
      planId: opPlanId.trim(),
      incidentId: incidentId.trim(),
      mode: failoverMode,
      initiator: declarer.trim()
    });
    setBusy(false);
    if (!res.success) {
      setNotice({ ok: false, text: res.error.message });
      return;
    }
    setNotice({ ok: true, text: `Failover operation ${res.data.id || res.data.publicId} initiated (${res.data.state}).` });
  };

  if (!token) {
    return <SignInRequired title="Sign in to manage disaster recovery" onSignIn={onSignIn} />;
  }

  return (
    <Stack>
      {notice && (
        <Alert color={notice.ok ? "green" : "red"} withCloseButton onClose={() => setNotice(null)}>
          {notice.text}
        </Alert>
      )}
      <Alert color="yellow" title="Simulated results">
        No cloud provider is connected for disaster recovery. Readiness, live RPO, drills and failover are simulated and do not show the state of real clusters or databases.
      </Alert>
      <SimpleGrid cols={{ base: 1, md: 2 }}>
        <Paper withBorder p="md">
          <Stack gap="sm">
            <Title order={4}>Create DR plan</Title>
            <form onSubmit={(e) => void handleCreatePlan(e)}>
              <Stack gap="xs">
                <SimpleGrid cols={{ base: 1, sm: 2 }}>
                  <TextInput label="Plan name" placeholder="payments-core-dr" required value={planName} onChange={(e) => setPlanName(e.currentTarget.value)} />
                  <Select label="Incident tier" value={incidentTier} onChange={(v) => setIncidentTier((v as "TIER_0" | "TIER_1" | "TIER_2") || "TIER_1")} data={["TIER_0", "TIER_1", "TIER_2"]} />
                </SimpleGrid>
                <SimpleGrid cols={{ base: 1, sm: 2 }}>
                  <Autocomplete label="Primary region" required data={regions} value={primaryRegion} onChange={setPrimaryRegion} />
                  <Autocomplete label="DR region" required data={regions} value={drRegion} onChange={setDrRegion} />
                </SimpleGrid>
                <SimpleGrid cols={{ base: 1, sm: 2 }}>
                  <RefInput label="Primary cluster" required value={primaryClusterId} onChange={(e) => setPrimaryClusterId(e.currentTarget.value)} />
                  <RefInput label="DR cluster" required value={drClusterId} onChange={(e) => setDrClusterId(e.currentTarget.value)} />
                </SimpleGrid>
                <SimpleGrid cols={{ base: 1, sm: 3 }}>
                  <Select label="Topology" value={topology} onChange={(v) => setTopology((v as DRTopology) || "WARM_STANDBY")} data={["ACTIVE_ACTIVE", "WARM_STANDBY", "PILOT_LIGHT", "RESTORE_TO_NEW"]} />
                  <Select label="Data store" value={dataStoreType} onChange={(v) => setDataStoreType((v as DRDataStoreType) || "CLOUD_SQL")} data={["CLOUD_SQL", "ALLOYDB", "SPANNER", "SELF_MANAGED"]} />
                  <Select label="Secrets sync" value={secretSyncSource} onChange={(v) => setSecretSyncSource((v as DRSecretSyncSource) || "GOOGLE_SECRET_MANAGER")} data={["GOOGLE_SECRET_MANAGER", "VAULT_REPLICATED"]} />
                </SimpleGrid>
                <SimpleGrid cols={{ base: 1, sm: 2 }}>
                  <NumberInput label="Target RTO (s)" min={0} value={targetRtoSeconds} onChange={(v) => setTargetRtoSeconds(Number(v) || 0)} />
                  <NumberInput label="Target RPO (s)" min={0} value={targetRpoSeconds} onChange={(v) => setTargetRpoSeconds(Number(v) || 0)} />
                </SimpleGrid>
                <Group justify="flex-end">
                  <Button type="submit" loading={busy}>Create DR plan</Button>
                </Group>
              </Stack>
            </form>
          </Stack>
        </Paper>
        <Paper withBorder p="md">
          <Stack gap="sm">
            <Title order={4}>Incident declaration &amp; failover</Title>
            <form onSubmit={(e) => void handleDeclareIncident(e)}>
              <Stack gap="xs">
                <SimpleGrid cols={{ base: 1, sm: 2 }}>
                  <Select label="Plan" required searchable data={plans.map((p) => ({ value: p.id || p.publicId, label: `${p.planName} (${p.primaryRegion} → ${p.drRegion})` }))} nothingFoundMessage="Create a DR plan first" value={opPlanId || null} onChange={(v) => setOpPlanId(v ?? "")} />
                  <Select label="Scope" value={incidentScope} onChange={(v) => setIncidentScope((v as DisasterScope) || "REGION")} data={["ZONE", "REGION", "PROVIDER_GLOBAL", "DATA_CORRUPTION", "TRUST_ANCHOR_COMPROMISE"]} />
                </SimpleGrid>
                <SimpleGrid cols={{ base: 1, sm: 2 }}>
                  <TextInput label="Declarer" required value={declarer} onChange={(e) => setDeclarer(e.currentTarget.value)} />
                  <TextInput label="Evidence link" required value={evidenceLink} onChange={(e) => setEvidenceLink(e.currentTarget.value)} />
                </SimpleGrid>
                <Group justify="flex-end">
                  <Button type="submit" variant="default" loading={busy}>Declare incident</Button>
                </Group>
              </Stack>
            </form>
            <form onSubmit={(e) => void handleInitiateFailover(e)}>
              <Grid align="flex-end" gutter="sm">
                <Grid.Col span={{ base: 12, sm: 5 }}>
                  <TextInput label="Incident ID" placeholder="inc-..." required value={incidentId} onChange={(e) => setIncidentId(e.currentTarget.value)} />
                </Grid.Col>
                <Grid.Col span={{ base: 12, sm: 3 }}>
                  <Select label="Mode" value={failoverMode} onChange={(v) => setFailoverMode((v as FailoverMode) || "SWITCHOVER")} data={["SWITCHOVER", "FAILOVER"]} />
                </Grid.Col>
                <Grid.Col span={{ base: 12, sm: 4 }}>
                  <Button type="submit" color="orange" fullWidth loading={busy}>Initiate failover</Button>
                </Grid.Col>
              </Grid>
            </form>
            <Switch label="Synthetic-only drills" checked={syntheticOnly} onChange={(e) => setSyntheticOnly(e.currentTarget.checked)} />
          </Stack>
        </Paper>
      </SimpleGrid>
      <Paper withBorder p="md">
        <Stack gap="sm">
          <Group justify="space-between" wrap="wrap" gap="sm">
            <Title order={4}>DR plans ({plans.length})</Title>
            <Button variant="default" size="xs" loading={busy} onClick={() => void load()}>Refresh</Button>
          </Group>
          <Table.ScrollContainer minWidth={720}>
            <Table striped highlightOnHover>
              <Table.Thead>
                <Table.Tr><Table.Th>Plan</Table.Th><Table.Th>Tier</Table.Th><Table.Th>Regions</Table.Th><Table.Th ta="right">RTO / RPO</Table.Th><Table.Th>Status</Table.Th><Table.Th ta="right">Actions</Table.Th></Table.Tr>
              </Table.Thead>
              <Table.Tbody>
                {plans.map((p) => {
                  const id = p.id || p.publicId;
                  return (
                    <Table.Tr key={id}>
                      <Table.Td><Code>{p.planName}</Code></Table.Td>
                      <Table.Td>{p.incidentTier}</Table.Td>
                      <Table.Td>{p.primaryRegion} → {p.drRegion}</Table.Td>
                      <Table.Td ta="right" style={{ fontVariantNumeric: "tabular-nums", whiteSpace: "nowrap" }}>{p.targetRtoSeconds}s / {p.targetRpoSeconds}s</Table.Td>
                      <Table.Td><Badge size="xs" variant="dot" color={statusColor(p.status)}>{p.status}</Badge></Table.Td>
                      <Table.Td ta="right">
                        <Group gap="xs" justify="flex-end" wrap="nowrap">
                          <Button size="compact-xs" variant="default" onClick={() => void handleReadiness(id)}>Readiness</Button>
                          <Button size="compact-xs" variant="default" onClick={() => void handleRpo(id)}>Live RPO</Button>
                          <Button size="compact-xs" variant="light" onClick={() => void handleRunDrill(id)}>Run drill</Button>
                        </Group>
                      </Table.Td>
                    </Table.Tr>
                  );
                })}
              </Table.Tbody>
            </Table>
          </Table.ScrollContainer>
          {!plans.length && <Alert variant="light" color="gray">No DR plans configured yet.</Alert>}
        </Stack>
      </Paper>
      {readiness && (
        <Alert color={readiness.overallStatus === "READY" ? "green" : "orange"} title={`Readiness check (${readiness.overallStatus})`} withCloseButton onClose={() => setReadiness(null)}>
          <Text size="sm">Probes: {readiness.dependencyProbes.map((pr) => `${pr.dependencyName}: ${pr.status}`).join(" · ")}</Text>
        </Alert>
      )}
      {liveRpo && (
        <Alert color={liveRpo.withinSla ? "green" : "red"} title={`Live RPO: ${liveRpo.planName}`} withCloseButton onClose={() => setLiveRpo(null)}>
          <Text size="sm">Current lag: {liveRpo.currentLagSecs}s / Target: {liveRpo.targetRpoSecs}s ({liveRpo.withinSla ? "Within SLA" : "SLA breached"})</Text>
        </Alert>
      )}
    </Stack>
  );
}
