"use client";

import React, { useCallback, useEffect, useMemo, useState } from "react";
import { Alert, Badge, Code, Group, Paper, SimpleGrid, Stack, Table } from "@mantine/core";
import { IconRefresh, IconShieldCheck } from "@tabler/icons-react";
import { AppButton } from "../../../shared/ui/action-button";
import { AppNumberInput, AppSelect, AppTextInput } from "../../../shared/ui/inputs";
import { NoticeAlert } from "../../../shared/ui/problem-alert";
import { SectionHeader } from "../../../shared/ui/section-header";
import { SignInRequired } from "../../../shared/ui/sign-in-required";
import {
  ClusterMode,
  KMSCustodyMode,
  PlatformRegimeHttpAdapter,
  PlatformRegimePolicyRecord,
  TenancyMode
} from "../adapter/platform-regime.adapter";
import { RegionInput } from "../../../shared/ui/inputs/region-input";

export function PlatformRegimeViewComponent({ token, baseUrl, onSignIn }: { token: string; baseUrl: string; onSignIn: () => void }) {
  const api = useMemo(() => new PlatformRegimeHttpAdapter(baseUrl), [baseUrl]);
  const [active, setActive] = useState<PlatformRegimePolicyRecord | null>(null);
  const [notice, setNotice] = useState<{ ok: boolean; text: string } | null>(null);
  const [busy, setBusy] = useState(false);

  const [externalId, setExternalId] = useState("");
  const [jurisdiction, setJurisdiction] = useState("EU-GDPR");
  const [auditRetentionDays, setAuditRetentionDays] = useState<number>(365);
  const [regionsInput, setRegionsInput] = useState("europe-west1, europe-west3");
  const [kmsMode, setKmsMode] = useState<KMSCustodyMode>("CMEK");
  const [clusterMode, setClusterMode] = useState<ClusterMode>("GKE_STANDARD");
  const [isolationMode, setIsolationMode] = useState<TenancyMode>("INTERNAL_ONLY");
  const [rtoTier0, setRtoTier0] = useState<number>(15);
  const [rpoTier0, setRpoTier0] = useState<number>(5);
  const [rtoTier1, setRtoTier1] = useState<number>(60);
  const [rpoTier1, setRpoTier1] = useState<number>(15);
  const [primaryRegions, setPrimaryRegions] = useState<number>(1);
  const [standbyRegions, setStandbyRegions] = useState<number>(1);

  const load = useCallback(async () => {
    if (!token) {
      setActive(null);
      return;
    }
    const res = await api.getActiveRegime(token);
    if (!res.success) {
      setActive(null);
      if (!/not found|404/i.test(res.error.message)) {
        setNotice({ ok: false, text: res.error.message });
      }
      return;
    }
    setActive(res.data);
    // The next version starts from the active one.
    const a = res.data;
    setJurisdiction(a.jurisdiction);
    setAuditRetentionDays(a.auditRetentionDays);
    setRegionsInput((a.dataResidencyRegions ?? []).join(", "));
    setKmsMode(a.kmsKeyCustodyMode);
    setClusterMode(a.clusterMode);
    setIsolationMode(a.tenantIsolationMode);
    setRtoTier0(a.rtoMinutesTier0);
    setRpoTier0(a.rpoMinutesTier0);
    setRtoTier1(a.rtoMinutesTier1);
    setRpoTier1(a.rpoMinutesTier1);
    setPrimaryRegions(a.primaryRegionCount);
    setStandbyRegions(a.standbyRegionCount);
  }, [api, token]);

  useEffect(() => {
    void load();
  }, [load]);

  const handleRegister = async (e: React.FormEvent) => {
    e.preventDefault();
    const dataResidencyRegions = regionsInput.split(",").map((s) => s.trim()).filter(Boolean);
    setBusy(true);
    const res = await api.registerRegime(token, {
      externalId: externalId.trim() || undefined,
      jurisdiction,
      auditRetentionDays,
      dataResidencyRegions,
      kmsKeyCustodyMode: kmsMode,
      rtoMinutesTier0: rtoTier0,
      rpoMinutesTier0: rpoTier0,
      rtoMinutesTier1: rtoTier1,
      rpoMinutesTier1: rpoTier1,
      clusterMode,
      primaryRegionCount: primaryRegions,
      standbyRegionCount: standbyRegions,
      tenantIsolationMode: isolationMode
    });
    setBusy(false);
    if (!res.success) {
      setNotice({ ok: false, text: res.error.message });
      return;
    }
    setActive(res.data);
    setExternalId("");
    setNotice({ ok: true, text: `Regime policy ${res.data.publicId} activated.` });
  };

  if (!token) return <SignInRequired title="Sign in to manage regulatory regimes" onSignIn={onSignIn} />;

  return (
    <Stack gap={16} w="100%">
      {notice && <NoticeAlert notice={notice} onClose={() => setNotice(null)} />}

      <Paper withBorder w="100%" p={16}>
        <Stack gap={16}>
          <SectionHeader
            title="Active regulatory regime"
            icon={<IconShieldCheck size={15} aria-hidden="true" />}
            badge={active ? <Badge size="xs" variant="dot" color={active.status === "ACTIVE" ? "green" : "gray"}>{active.status}</Badge> : undefined}
            actions={<AppButton intent="secondary" compact leftSection={<IconRefresh size={12} aria-hidden="true" />} onClick={() => void load()}>Refresh</AppButton>}
          />

          {active ? (
            <Table.ScrollContainer minWidth={600}>
              <Table>
                <Table.Thead><Table.Tr><Table.Th>Attribute</Table.Th><Table.Th>Policy Value</Table.Th></Table.Tr></Table.Thead>
                <Table.Tbody>
                  <Table.Tr><Table.Td>Public ID</Table.Td><Table.Td><Code className="tabular-nums">{active.publicId}</Code></Table.Td></Table.Tr>
                  <Table.Tr><Table.Td>Jurisdiction</Table.Td><Table.Td>{active.jurisdiction}</Table.Td></Table.Tr>
                  <Table.Tr><Table.Td>Data residency regions</Table.Td><Table.Td>{(active.dataResidencyRegions ?? []).join(", ")}</Table.Td></Table.Tr>
                  <Table.Tr><Table.Td>Audit retention (days)</Table.Td><Table.Td className="tabular-nums">{active.auditRetentionDays}</Table.Td></Table.Tr>
                  <Table.Tr><Table.Td>Key Management Service custody</Table.Td><Table.Td><Badge size="xs" variant="light">{active.kmsKeyCustodyMode}</Badge></Table.Td></Table.Tr>
                  <Table.Tr><Table.Td>Cluster mode</Table.Td><Table.Td>{active.clusterMode}</Table.Td></Table.Tr>
                  <Table.Tr><Table.Td>Tenant isolation</Table.Td><Table.Td>{active.tenantIsolationMode}</Table.Td></Table.Tr>
                  <Table.Tr><Table.Td>Tier 0 Recovery Time / Point Objective (minutes)</Table.Td><Table.Td className="tabular-nums">{active.rtoMinutesTier0} / {active.rpoMinutesTier0}</Table.Td></Table.Tr>
                  <Table.Tr><Table.Td>Tier 1 Recovery Time / Point Objective (minutes)</Table.Td><Table.Td className="tabular-nums">{active.rtoMinutesTier1} / {active.rpoMinutesTier1}</Table.Td></Table.Tr>
                  <Table.Tr><Table.Td>Topology (primary / standby regions)</Table.Td><Table.Td className="tabular-nums">{active.primaryRegionCount} / {active.standbyRegionCount}</Table.Td></Table.Tr>
                  <Table.Tr><Table.Td>Version / Updated</Table.Td><Table.Td className="tabular-nums">v{active.version} · {new Date(active.updatedAt).toLocaleString()}</Table.Td></Table.Tr>
                </Table.Tbody>
              </Table>
            </Table.ScrollContainer>
          ) : (
            <Alert variant="light" color="gray">No active regime policy registered for this tenant yet.</Alert>
          )}
        </Stack>
      </Paper>

      <Paper withBorder w="100%" p={16} bg="var(--bg-surface-elevated)">
        <Stack gap={16}>
          <SectionHeader title="Register and activate regime policy" icon={<IconShieldCheck size={15} aria-hidden="true" />} />
          <form onSubmit={(e) => void handleRegister(e)}>
            <Stack gap={8}>
              <SimpleGrid cols={{ base: 1, sm: 3 }} spacing={8} verticalSpacing={8}>
                <AppTextInput clearable label="Jurisdiction" description="Regulatory framework governing tenant workloads and data" required value={jurisdiction} onChange={(e) => setJurisdiction(e.currentTarget.value)} />
                <AppTextInput clearable label="External ID (optional)" description="Optional external compliance reference identifier" placeholder="auto-generated" value={externalId} onChange={(e) => setExternalId(e.currentTarget.value)} />
                <AppNumberInput showStepper label="Audit retention (days, minimum 30)" description="Minimum number of days immutable audit logs are retained" min={30} required value={auditRetentionDays} onChange={(v) => setAuditRetentionDays(typeof v === "number" ? v : 30)} />
              </SimpleGrid>
              <RegionInput multiple label="Allowed residency regions (comma-separated)" description="Cloud regions permitted for storing and processing tenant data" required value={regionsInput} onChange={(e) => setRegionsInput(e.currentTarget.value)} />
              <SimpleGrid cols={{ base: 1, sm: 3 }} spacing={8} verticalSpacing={8}>
                <AppSelect searchable label="Key Management Service custody mode" description="Encryption key ownership and management boundary" data={["CMEK", "EKM", "DOD_KMS"]} value={kmsMode} onChange={(v) => setKmsMode((v as KMSCustodyMode) ?? "CMEK")} />
                <AppSelect searchable label="Cluster mode" description="Kubernetes control-plane and node management mode" data={["GKE_STANDARD", "GKE_AUTOPILOT"]} value={clusterMode} onChange={(v) => setClusterMode((v as ClusterMode) ?? "GKE_STANDARD")} />
                <AppSelect searchable label="Tenant isolation" description="Compute and network isolation posture for workloads" data={["INTERNAL_ONLY", "SHARED_EXTERNAL"]} value={isolationMode} onChange={(v) => setIsolationMode((v as TenancyMode) ?? "INTERNAL_ONLY")} />
              </SimpleGrid>
              <SimpleGrid cols={{ base: 1, sm: 2, lg: 3 }} spacing={8} verticalSpacing={8}>
                <AppNumberInput showStepper label="Tier 0 Recovery Time Objective (minutes)" description="Maximum recovery time for Tier 0 systems" min={1} value={rtoTier0} onChange={(v) => setRtoTier0(typeof v === "number" ? v : 15)} />
                <AppNumberInput showStepper label="Tier 0 Recovery Point Objective (minutes)" description="Maximum data loss window for Tier 0 systems" min={0} value={rpoTier0} onChange={(v) => setRpoTier0(typeof v === "number" ? v : 5)} />
                <AppNumberInput showStepper label="Tier 1 Recovery Time Objective (minutes)" description="Maximum recovery time for Tier 1 systems" min={1} value={rtoTier1} onChange={(v) => setRtoTier1(typeof v === "number" ? v : 60)} />
                <AppNumberInput showStepper label="Tier 1 Recovery Point Objective (minutes)" description="Maximum data loss window for Tier 1 systems" min={0} value={rpoTier1} onChange={(v) => setRpoTier1(typeof v === "number" ? v : 15)} />
                <AppNumberInput showStepper label="Primary regions" description="Count of active primary regions required" min={1} value={primaryRegions} onChange={(v) => setPrimaryRegions(typeof v === "number" ? v : 1)} />
                <AppNumberInput showStepper label="Standby regions" description="Count of failover standby regions required" min={1} value={standbyRegions} onChange={(v) => setStandbyRegions(typeof v === "number" ? v : 1)} />
              </SimpleGrid>
              <Group justify="flex-end" gap={8}><AppButton type="submit" loading={busy}>Register regime</AppButton></Group>
            </Stack>
          </form>
        </Stack>
      </Paper>
    </Stack>
  );
}
