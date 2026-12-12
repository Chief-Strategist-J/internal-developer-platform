"use client";

import { SignInRequired } from "../../../shared/ui/sign-in-required";
import React, { useCallback, useEffect, useMemo, useState } from "react";
import { Alert, Badge, Button, Fieldset, Group, NumberInput, Select, SimpleGrid, Stack, Table, Text, TextInput } from "@mantine/core";
import {
  ClusterMode,
  KMSCustodyMode,
  PlatformRegimeHttpAdapter,
  PlatformRegimePolicyRecord,
  TenancyMode
} from "../adapter/platform-regime.adapter";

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
    <Stack>
      {notice && <Alert color={notice.ok ? "green" : "red"} withCloseButton onClose={() => setNotice(null)}>{notice.text}</Alert>}

      <Group justify="space-between">
        <Group gap="xs">
          <Text fw={700}>Active regulatory regime</Text>
          {active && <Badge variant="dot" color={active.status === "ACTIVE" ? "green" : "gray"}>{active.status}</Badge>}
        </Group>
        <Button variant="default" size="xs" onClick={() => void load()}>Refresh</Button>
      </Group>

      {active ? (
        <Table.ScrollContainer minWidth={600}>
  <Table striped>
            <Table.Thead><Table.Tr><Table.Th>Attribute</Table.Th><Table.Th>Policy Value</Table.Th></Table.Tr></Table.Thead>
            <Table.Tbody>
              <Table.Tr><Table.Td>Public ID</Table.Td><Table.Td>{active.publicId}</Table.Td></Table.Tr>
              <Table.Tr><Table.Td>Jurisdiction</Table.Td><Table.Td>{active.jurisdiction}</Table.Td></Table.Tr>
              <Table.Tr><Table.Td>Data residency regions</Table.Td><Table.Td>{active.dataResidencyRegions.join(", ")}</Table.Td></Table.Tr>
              <Table.Tr><Table.Td>Audit retention (days)</Table.Td><Table.Td>{active.auditRetentionDays}</Table.Td></Table.Tr>
              <Table.Tr><Table.Td>KMS key custody</Table.Td><Table.Td><Badge variant="light">{active.kmsKeyCustodyMode}</Badge></Table.Td></Table.Tr>
              <Table.Tr><Table.Td>Cluster mode</Table.Td><Table.Td>{active.clusterMode}</Table.Td></Table.Tr>
              <Table.Tr><Table.Td>Tenant isolation</Table.Td><Table.Td>{active.tenantIsolationMode}</Table.Td></Table.Tr>
              <Table.Tr><Table.Td>Tier-0 RTO / RPO (min)</Table.Td><Table.Td>{active.rtoMinutesTier0} / {active.rpoMinutesTier0}</Table.Td></Table.Tr>
              <Table.Tr><Table.Td>Tier-1 RTO / RPO (min)</Table.Td><Table.Td>{active.rtoMinutesTier1} / {active.rpoMinutesTier1}</Table.Td></Table.Tr>
              <Table.Tr><Table.Td>Topology (primary / standby regions)</Table.Td><Table.Td>{active.primaryRegionCount} / {active.standbyRegionCount}</Table.Td></Table.Tr>
              <Table.Tr><Table.Td>Version / Updated</Table.Td><Table.Td>v{active.version} · {new Date(active.updatedAt).toLocaleString()}</Table.Td></Table.Tr>
            </Table.Tbody>
          </Table>
        </Table.ScrollContainer>
      ) : (
        <Text size="sm" c="dimmed">No active regime policy registered for this tenant yet.</Text>
      )}

      <Fieldset legend="Register and activate regime policy">
        <form onSubmit={(e) => void handleRegister(e)}>
          <Stack gap="sm">
            <SimpleGrid cols={{ base: 1, sm: 3 }}>
              <TextInput label="Jurisdiction" required value={jurisdiction} onChange={(e) => setJurisdiction(e.currentTarget.value)} />
              <TextInput label="External ID (optional)" placeholder="auto-generated" value={externalId} onChange={(e) => setExternalId(e.currentTarget.value)} />
              <NumberInput label="Audit retention (days, min 30)" min={30} required value={auditRetentionDays} onChange={(v) => setAuditRetentionDays(typeof v === "number" ? v : 30)} />
            </SimpleGrid>
            <TextInput label="Allowed residency regions (comma-separated)" required value={regionsInput} onChange={(e) => setRegionsInput(e.currentTarget.value)} />
            <SimpleGrid cols={{ base: 1, sm: 3 }}>
              <Select label="KMS custody mode" data={["CMEK", "EKM", "DOD_KMS"]} value={kmsMode} onChange={(v) => setKmsMode((v as KMSCustodyMode) ?? "CMEK")} />
              <Select label="Cluster mode" data={["GKE_STANDARD", "GKE_AUTOPILOT"]} value={clusterMode} onChange={(v) => setClusterMode((v as ClusterMode) ?? "GKE_STANDARD")} />
              <Select label="Tenant isolation" data={["INTERNAL_ONLY", "SHARED_EXTERNAL"]} value={isolationMode} onChange={(v) => setIsolationMode((v as TenancyMode) ?? "INTERNAL_ONLY")} />
            </SimpleGrid>
            <SimpleGrid cols={{ base: 2, sm: 6 }}>
              <NumberInput label="Tier-0 RTO (m)" min={1} value={rtoTier0} onChange={(v) => setRtoTier0(typeof v === "number" ? v : 15)} />
              <NumberInput label="Tier-0 RPO (m)" min={0} value={rpoTier0} onChange={(v) => setRpoTier0(typeof v === "number" ? v : 5)} />
              <NumberInput label="Tier-1 RTO (m)" min={1} value={rtoTier1} onChange={(v) => setRtoTier1(typeof v === "number" ? v : 60)} />
              <NumberInput label="Tier-1 RPO (m)" min={0} value={rpoTier1} onChange={(v) => setRpoTier1(typeof v === "number" ? v : 15)} />
              <NumberInput label="Primary regions" min={1} value={primaryRegions} onChange={(v) => setPrimaryRegions(typeof v === "number" ? v : 1)} />
              <NumberInput label="Standby regions" min={1} value={standbyRegions} onChange={(v) => setStandbyRegions(typeof v === "number" ? v : 1)} />
            </SimpleGrid>
            <Group justify="end"><Button type="submit" loading={busy}>Register regime</Button></Group>
          </Stack>
        </form>
      </Fieldset>
    </Stack>
  );
}
