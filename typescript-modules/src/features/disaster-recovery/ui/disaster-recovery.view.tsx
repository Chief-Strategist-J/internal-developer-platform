"use client";

import React, { useCallback, useEffect, useMemo, useState } from "react";
import { DR_TIER_LIMITS } from "../../../shared/field-rules";
import { Alert, Badge, Code, Grid, Group, Paper, SimpleGrid, Stack, Table, Text } from "@mantine/core";
import { AppButton } from "../../../shared/ui/action-button";
import { AppNumberInput, AppSelect, AppSwitch, AppTextInput } from "../../../shared/ui/inputs";
import { NoticeAlert } from "../../../shared/ui/problem-alert";
import { RefInput } from "../../../shared/ui/ref-input";
import { RegionInput } from "../../../shared/ui/inputs/region-input";
import { SectionHeader } from "../../../shared/ui/section-header";
import { SignInRequired } from "../../../shared/ui/sign-in-required";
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

// The person's address or name, never the identity provider's internal subject.
function subjectOf(token: string): string {
  try {
    const claims = JSON.parse(atob((token.split(".")[1] ?? "").replaceAll("-", "+").replaceAll("_", "/"))) as { email?: string; preferred_username?: string; name?: string };
    return claims.email ?? claims.preferred_username ?? claims.name ?? "";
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
  const [primaryClusterId, setPrimaryClusterId] = useState("");
  const [drClusterId, setDrClusterId] = useState("");

  const [opPlanId, setOpPlanId] = useState("");
  const [incidentScope, setIncidentScope] = useState<DisasterScope>("REGION");
  const [declarer, setDeclarer] = useState("");
  const sameCluster = drClusterId.trim() && drClusterId.trim() === primaryClusterId.trim() ? "Choose a cluster other than the primary" : undefined;
  const [evidenceLink, setEvidenceLink] = useState("");
  const [incidentId, setIncidentId] = useState("");
  const [failoverMode, setFailoverMode] = useState<FailoverMode>("SWITCHOVER");
  const [syntheticOnly, setSyntheticOnly] = useState(true);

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
    if (firstPlan) {
      setOpPlanId((current) => current || firstPlan.id || firstPlan.publicId);
    }
  }, [api, token]);

  useEffect(() => {
    void load();
  }, [load]);

  const handleCreatePlan = async (e: React.FormEvent) => {
    e.preventDefault();
    if (sameCluster) return;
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
    if (!declarer.trim()) {
      setNotice({ ok: false, text: "Fill in Declarer under Declare incident before running a drill." });
      return;
    }
    setBusy(true);
    const res = await api.runDrill(token, {
      planId: id,
      scope: "REGION",
      initiator: declarer.trim(),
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
    <Stack gap={16} w="100%">
      {notice && <NoticeAlert notice={notice} onClose={() => setNotice(null)} />}
      <Alert color="yellow" title="Recovery probes are not all connected">
        Plans can be saved. Cluster, secret and replication checks have no backend yet, so readiness reports not ready and live Recovery Point Objective and drills are unavailable.
      </Alert>
      <SimpleGrid cols={{ base: 1, lg: 2 }} spacing={16} verticalSpacing={16}>
        <Paper withBorder p={16} w="100%" h="100%" style={{ display: "flex", flexDirection: "column" }}>
          <Stack gap={16} style={{ flex: 1 }}>
            <SectionHeader title="Create Disaster Recovery plan" />
            <form onSubmit={(e) => void handleCreatePlan(e)} style={{ display: "flex", flexDirection: "column", flex: 1 }}>
              <Stack gap={16} style={{ flex: 1 }}>
                <SimpleGrid cols={{ base: 1, sm: 2 }} spacing={16} verticalSpacing={16}>
                  <AppTextInput clearable label="Plan name" description="Unique name for this failover and backup plan" required value={planName} onChange={(e) => setPlanName(e.currentTarget.value)} />
                  <AppSelect searchable label="Incident tier" description="Criticality tier governing recovery objectives" value={incidentTier} onChange={(v) => setIncidentTier((v as "TIER_0" | "TIER_1" | "TIER_2") || "TIER_1")} data={["TIER_0", "TIER_1", "TIER_2"]} />
                  <RegionInput label="Primary region" description="Region serving normal production traffic" required value={primaryRegion} onChange={(e) => setPrimaryRegion(e.currentTarget.value)} />
                  <RegionInput label="Disaster Recovery region" description="Standby region receiving traffic during failover" required value={drRegion} onChange={(e) => setDrRegion(e.currentTarget.value)} />
                  <RefInput label="Primary cluster" description="Active Kubernetes cluster in the primary region" required value={primaryClusterId} onChange={(e) => setPrimaryClusterId(e.currentTarget.value)} />
                  <RefInput label="DR cluster" description="Standby Kubernetes cluster in the recovery region" required error={sameCluster} value={drClusterId} onChange={(e) => setDrClusterId(e.currentTarget.value)} />
                </SimpleGrid>
                <SimpleGrid cols={{ base: 1, sm: 3 }} spacing={16} verticalSpacing={16}>
                  <AppSelect searchable label="Topology" description="Replication and standby capacity model" value={topology} onChange={(v) => setTopology((v as DRTopology) || "WARM_STANDBY")} data={["ACTIVE_ACTIVE", "WARM_STANDBY", "PILOT_LIGHT", "RESTORE_TO_NEW"]} />
                  <AppSelect searchable label="Data store" description="Managed database engine protected by this plan" value={dataStoreType} onChange={(v) => setDataStoreType((v as DRDataStoreType) || "CLOUD_SQL")} data={["CLOUD_SQL", "ALLOYDB", "SPANNER", "SELF_MANAGED"]} />
                  <AppSelect searchable label="Secrets sync" description="Source keeping standby secrets synchronized" value={secretSyncSource} onChange={(v) => setSecretSyncSource((v as DRSecretSyncSource) || "GOOGLE_SECRET_MANAGER")} data={["GOOGLE_SECRET_MANAGER", "VAULT_REPLICATED"]} />
                </SimpleGrid>
                <SimpleGrid cols={{ base: 1, sm: 2 }} spacing={16} verticalSpacing={16}>
                  <AppNumberInput showStepper label="Target Recovery Time Objective (seconds)" description="Maximum acceptable recovery duration after declaration" min={0} max={DR_TIER_LIMITS[incidentTier].rto} value={targetRtoSeconds} onChange={(v) => setTargetRtoSeconds(Number(v) || 0)} />
                  <AppNumberInput showStepper label="Target Recovery Point Objective (seconds)" description="Maximum acceptable data replication lag window" min={0} max={DR_TIER_LIMITS[incidentTier].rpo} value={targetRpoSeconds} onChange={(v) => setTargetRpoSeconds(Number(v) || 0)} />
                </SimpleGrid>
                <Group justify="flex-end" gap={8} mt="auto" pt={8} style={{ borderTop: "1px solid var(--border-subtle)" }}>
                  <AppButton type="submit" loading={busy}>Create Disaster Recovery plan</AppButton>
                </Group>
              </Stack>
            </form>
          </Stack>
        </Paper>
        <Paper withBorder p={16} w="100%" h="100%" style={{ display: "flex", flexDirection: "column" }}>
          <Stack gap={16} style={{ flex: 1 }}>
            <SectionHeader title="Incident declaration & failover" />
            <form onSubmit={(e) => void handleDeclareIncident(e)}>
              <Stack gap={16}>
                <SimpleGrid cols={{ base: 1, sm: 2 }} spacing={16} verticalSpacing={16}>
                  <AppSelect label="Plan" description="Disaster Recovery plan invoked for this incident" required searchable clearable data={plans.map((p) => ({ value: p.id || p.publicId, label: `${p.planName} (${p.primaryRegion} → ${p.drRegion})` }))} emptyMessage="Create a Disaster Recovery plan first" value={opPlanId || null} onChange={(v) => setOpPlanId(v ?? "")} />
                  <AppSelect searchable label="Scope" description="Blast radius of the service disruption" value={incidentScope} onChange={(v) => setIncidentScope((v as DisasterScope) || "REGION")} data={["ZONE", "REGION", "PROVIDER_GLOBAL", "DATA_CORRUPTION", "SECURITY_COMPROMISE"]} />
                  <AppTextInput clearable label="Declarer" description="Operator authorizing the incident declaration" required value={declarer} onChange={(e) => setDeclarer(e.currentTarget.value)} />
                  <AppTextInput clearable label="Evidence link" type="url" description="Dashboard or runbook link documenting the outage" required value={evidenceLink} onChange={(e) => setEvidenceLink(e.currentTarget.value)} />
                </SimpleGrid>
                <Group justify="flex-end" gap={8}>
                  <AppButton type="submit" intent="secondary" loading={busy}>Declare incident</AppButton>
                </Group>
              </Stack>
            </form>
            <form onSubmit={(e) => void handleInitiateFailover(e)} style={{ marginTop: "auto", paddingTop: 12, borderTop: "1px solid var(--border-subtle)" }}>
              <Grid align="flex-end" gap={16}>
                <Grid.Col span={{ base: 12, sm: 5 }}>
                  <AppTextInput clearable label="Incident ID" description="Filled in when you declare an incident above" required value={incidentId} onChange={(e) => setIncidentId(e.currentTarget.value)} />
                </Grid.Col>
                <Grid.Col span={{ base: 12, sm: 3 }}>
                  <AppSelect searchable label="Mode" description="Planned switchover or emergency failover" value={failoverMode} onChange={(v) => setFailoverMode((v as FailoverMode) || "SWITCHOVER")} data={["SWITCHOVER", "FAILOVER"]} />
                </Grid.Col>
                <Grid.Col span={{ base: 12, sm: 4 }}>
                  <AppButton
                    type="submit"
                    color="orange"
                    fullWidth
                    loading={busy}
                    confirmTitle="Initiate disaster recovery failover"
                    confirmMessage="Shift traffic to the standby Disaster Recovery cluster for this incident?"
                    confirmLabel="Initiate failover"
                  >
                    Initiate failover
                  </AppButton>
                </Grid.Col>
              </Grid>
            </form>
            <AppSwitch label="Synthetic-only drills" description="Run validation drills against synthetic probes without affecting live data" checked={syntheticOnly} onChange={(e) => setSyntheticOnly(e.currentTarget.checked)} />
          </Stack>
        </Paper>
      </SimpleGrid>
      <Paper withBorder p={16} w="100%">
        <Stack gap={8}>
          <SectionHeader
            title="Disaster Recovery plans"
            count={plans.length}
            actions={<AppButton intent="secondary" compact loading={busy} onClick={() => void load()}>Refresh</AppButton>}
          />
          <Table.ScrollContainer minWidth={720}>
            <Table>
              <Table.Thead>
                <Table.Tr>
                  <Table.Th>Plan</Table.Th>
                  <Table.Th>Tier</Table.Th>
                  <Table.Th>Regions</Table.Th>
                  <Table.Th ta="right">Recovery Time / Point Objective</Table.Th>
                  <Table.Th>Status</Table.Th>
                  <Table.Th ta="right">Actions</Table.Th>
                </Table.Tr>
              </Table.Thead>
              <Table.Tbody>
                {plans.map((p) => {
                  const id = p.id || p.publicId;
                  return (
                    <Table.Tr key={id}>
                      <Table.Td><Code>{p.planName}</Code></Table.Td>
                      <Table.Td>{p.incidentTier}</Table.Td>
                      <Table.Td>{p.primaryRegion} → {p.drRegion}</Table.Td>
                      <Table.Td ta="right" className="tabular-nums" style={{ whiteSpace: "nowrap" }}>{p.targetRtoSeconds}s / {p.targetRpoSeconds}s</Table.Td>
                      <Table.Td><Badge size="xs" variant="dot" color={statusColor(p.status)}>{p.status}</Badge></Table.Td>
                      <Table.Td ta="right">
                        <Group gap={8} justify="flex-end" wrap="nowrap">
                          <AppButton compact intent="secondary" onClick={() => void handleReadiness(id)}>Readiness</AppButton>
                          <AppButton compact intent="secondary" onClick={() => void handleRpo(id)}>Live Recovery Point Objective</AppButton>
                          <AppButton compact intent="subtle" onClick={() => void handleRunDrill(id)}>Run drill</AppButton>
                        </Group>
                      </Table.Td>
                    </Table.Tr>
                  );
                })}
              </Table.Tbody>
            </Table>
          </Table.ScrollContainer>
          {!plans.length && <Alert variant="light" color="gray">No Disaster Recovery plans configured yet.</Alert>}
        </Stack>
      </Paper>
      {readiness && (
        <Alert color={readiness.overallStatus === "READY" ? "green" : "orange"} title={`Readiness check (${readiness.overallStatus})`} withCloseButton onClose={() => setReadiness(null)}>
          <Text size="sm">Probes: {(readiness.dependencyProbes ?? []).map((pr) => `${pr.dependencyName}: ${pr.status}`).join(" · ")}</Text>
        </Alert>
      )}
      {liveRpo && (
        <Alert color={liveRpo.withinSla ? "green" : "red"} title={`Live Recovery Point Objective: ${liveRpo.planName}`} withCloseButton onClose={() => setLiveRpo(null)}>
          <Text size="sm" className="tabular-nums">Current lag: {liveRpo.currentLagSecs}s / Target: {liveRpo.targetRpoSecs}s ({liveRpo.withinSla ? "Within Service Level Agreement" : "Service Level Agreement breached"})</Text>
        </Alert>
      )}
    </Stack>
  );
}
