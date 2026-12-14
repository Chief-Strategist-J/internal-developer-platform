"use client";

import { RefInput } from "../../../shared/ui/ref-input";
import { SignInRequired } from "../../../shared/ui/sign-in-required";
import React, { useCallback, useEffect, useMemo, useState } from "react";
import { Alert, Badge, Button, Code, Group, Paper, Select, SimpleGrid, Stack, Table, Text, TextInput, Title } from "@mantine/core";
import {
  BackendStatusReport,
  ImageAdmissionVerdict,
  ImageSecurityHttpAdapter,
  PodContainerSlot,
  RuntimeDigestInventoryEntry,
  ScanAssessMode,
  WorkloadExposure
} from "../adapter/image-security.adapter";

export function ImageSecurityViewComponent({ token, baseUrl, onSignIn }: { token: string; baseUrl: string; onSignIn: () => void }) {
  const api = useMemo(() => new ImageSecurityHttpAdapter(baseUrl), [baseUrl]);
  const [backends, setBackends] = useState<BackendStatusReport | null>(null);
  const [inventory, setInventory] = useState<readonly RuntimeDigestInventoryEntry[]>([]);
  const [nextCursor, setNextCursor] = useState("");
  const [notice, setNotice] = useState<{ ok: boolean; text: string } | null>(null);
  const [busy, setBusy] = useState(false);

  const [imageRepo, setImageRepo] = useState("gcr.io/platform/api");
  const [imageDigest, setImageDigest] = useState("sha256:0000000000000000000000000000000000000000000000000000000000000000");
  const [namespace, setNamespace] = useState("payments-prod");
  const [exposure, setExposure] = useState<WorkloadExposure>("INTERNAL_ONLY");
  const [assessMode, setAssessMode] = useState<ScanAssessMode>("default");
  const [verdict, setVerdict] = useState<ImageAdmissionVerdict | null>(null);

  const [waiverDigest, setWaiverDigest] = useState("");
  const [waiverCve, setWaiverCve] = useState("CVE-2025-0001");
  const [waiverApprover, setWaiverApprover] = useState("sec-lead");
  const [waiverReason, setWaiverReason] = useState("");
  const [waiverControls, setWaiverControls] = useState("NetworkPolicy egress deny + non-root");

  const [invCluster, setInvCluster] = useState("prod-us-1");
  const [invWorkload, setInvWorkload] = useState("checkout-api");
  const [invSlot, setInvSlot] = useState<PodContainerSlot>("CONTAINER");
  const [digestFilter, setDigestFilter] = useState("");

  const load = useCallback(async (cursor = "") => {
    if (!token) {
      setBackends(null);
      setInventory([]);
      setNextCursor("");
      return;
    }
    const [bRes, iRes] = await Promise.all([
      api.getBackends(token),
      api.listInventory(token, "", cursor)
    ]);
    if (bRes.success) setBackends(bRes.data);
    if (iRes.success) {
      setInventory((current) => (cursor ? [...current, ...iRes.data.items] : iRes.data.items));
      setNextCursor(iRes.data.nextCursor);
    } else {
      setNotice({ ok: false, text: iRes.error.message });
    }
  }, [api, token]);

  useEffect(() => {
    void load();
  }, [load]);

  const handleAssess = async (e: React.FormEvent) => {
    e.preventDefault();
    setBusy(true);
    const res = await api.assessScan(token, {
      imageRepository: imageRepo,
      imageDigest,
      namespace,
      exposure,
      vulnerabilities: []
    }, assessMode);
    setBusy(false);
    if (!res.success) {
      setVerdict(null);
      setNotice({ ok: false, text: res.error.message });
      return;
    }
    setVerdict(res.data);
    setNotice({ ok: true, text: `Scan verdict: ${res.data.scanStatus}` });
  };

  const handleWaiver = async (e: React.FormEvent) => {
    e.preventDefault();
    setBusy(true);
    const res = await api.createWaiver(token, waiverDigest, {
      exceptionId: `waiv_${crypto.randomUUID()}`,
      cveId: waiverCve,
      approvedBy: waiverApprover,
      reason: waiverReason,
      compensatingControls: waiverControls,
      expiresAt: new Date(Date.now() + 14 * 24 * 3600 * 1000).toISOString()
    });
    setBusy(false);
    setNotice(res.success ? { ok: true, text: "Security waiver created." } : { ok: false, text: res.error.message });
    if (res.success) setWaiverReason("");
  };

  const handleRecordInventory = async (e: React.FormEvent) => {
    e.preventDefault();
    setBusy(true);
    const res = await api.recordInventory(token, {
      tenantId: "",
      clusterId: invCluster,
      namespace,
      workloadName: invWorkload,
      slot: invSlot,
      imageDigest
    });
    setBusy(false);
    setNotice(res.success ? { ok: true, text: "Runtime digest recorded." } : { ok: false, text: res.error.message });
    if (res.success) await load();
  };

  const handleQuarantine = async (digest: string) => {
    setBusy(true);
    const res = await api.quarantineDigest(token, {
      imageDigest: digest,
      reason: "Quarantined from console",
      playbookRef: "PB-IMG-01",
      revokedBy: "security-operator"
    });
    setBusy(false);
    setNotice(res.success
      ? { ok: true, text: `Quarantined ${digest} (${res.data.affectedWorkloads.length} workloads affected).` }
      : { ok: false, text: res.error.message });
    if (res.success) await load();
  };

  const handleLookupDigest = async () => {
    if (!digestFilter.trim()) {
      await load();
      return;
    }
    setBusy(true);
    const res = await api.findWorkloadsByDigest(token, digestFilter.trim());
    setBusy(false);
    if (!res.success) {
      setNotice({ ok: false, text: res.error.message });
      return;
    }
    setInventory(res.data.workloads);
    setNextCursor("");
  };

  const handleRescan = async () => {
    setBusy(true);
    const res = await api.triggerRescan(token);
    setBusy(false);
    setNotice(res.success ? { ok: true, text: `Triggered stale rescan (${res.data.rescannedCount} rescanned).` } : { ok: false, text: res.error.message });
    if (res.success) await load();
  };

  if (!token) return <SignInRequired title="Sign in to manage image security" onSignIn={onSignIn} />;

  return (
    <Stack>
      {notice && <Alert color={notice.ok ? "green" : "red"} withCloseButton onClose={() => setNotice(null)}>{notice.text}</Alert>}

      <Paper withBorder p="md">
        <Group justify="space-between" wrap="wrap" gap="sm">
          <Group gap="xs" wrap="wrap">
            <Title order={4}>Scanner backends</Title>
            {backends && (
              <>
                <Badge size="xs" variant="dot" color="olive">Mode: {backends.activeMode}</Badge>
                <Badge size="xs" variant="light" color={backends.selfHostedConfigured ? "green" : "gray"}>Self-hosted: {backends.selfHostedConfigured ? "Ready" : "Off"}</Badge>
                <Badge size="xs" variant="light" color={backends.cloudGcpConfigured ? "green" : "gray"}>Cloud GCP: {backends.cloudGcpConfigured ? "Ready" : "Off"}</Badge>
              </>
            )}
          </Group>
          <Group gap="xs" wrap="wrap">
            <Button variant="default" size="xs" loading={busy} onClick={() => void handleRescan()}>Trigger stale rescan</Button>
            <Button variant="default" size="xs" onClick={() => void load()}>Refresh</Button>
          </Group>
        </Group>
      </Paper>

      <Paper withBorder p="md">
        <Stack gap="sm">
          <Title order={4}>Assess image admission</Title>
          <form onSubmit={(e) => void handleAssess(e)}>
            <Stack gap="sm">
              <SimpleGrid cols={{ base: 1, sm: 2 }}>
                <RefInput label="Image repository" required value={imageRepo} onChange={(e) => setImageRepo(e.currentTarget.value)} />
                <RefInput label="Image digest" required value={imageDigest} onChange={(e) => setImageDigest(e.currentTarget.value)} />
              </SimpleGrid>
              <SimpleGrid cols={{ base: 1, sm: 3 }}>
                <RefInput label="Namespace" required value={namespace} onChange={(e) => setNamespace(e.currentTarget.value)} />
                <Select label="Exposure" data={["INTERNAL_ONLY", "INTERNET_FACING", "PRIVILEGED"]} value={exposure} onChange={(v) => setExposure((v as WorkloadExposure) ?? "INTERNAL_ONLY")} />
                <Select label="Scanner mode" data={[{ value: "default", label: "Default" }, { value: "self-hosted", label: "Self-hosted" }, { value: "cloud-gcp", label: "Cloud GCP" }]} value={assessMode} onChange={(v) => setAssessMode((v as ScanAssessMode) ?? "default")} />
              </SimpleGrid>
              <Group justify="flex-end">
                <Button type="submit" loading={busy}>Assess image</Button>
              </Group>
            </Stack>
          </form>
          {verdict && (
            <Alert mt="sm" color={verdict.admitted ? "green" : "red"} title={`Verdict: ${verdict.scanStatus}`}>
              <Text size="sm" style={{ fontVariantNumeric: "tabular-nums" }}>Admitted: {verdict.admitted ? "Yes" : "No"} · Critical CVEs: {verdict.criticalCveCount} · High CVEs: {verdict.highCveCount} · Secrets: {verdict.secretsCount} · SBOM: {verdict.hasValidSbom ? "Valid" : "Missing"}</Text>
              {verdict.blockReason && <Text size="sm" fw={600}>{verdict.blockReason}</Text>}
            </Alert>
          )}
        </Stack>
      </Paper>

      <Paper withBorder p="md">
        <Stack gap="sm">
          <Title order={4}>Runtime digest inventory</Title>
          <Group align="flex-end" wrap="wrap" gap="sm">
            <RefInput label="Filter by digest" placeholder="sha256:..." style={{ flex: "1 1 240px" }} value={digestFilter} onChange={(e) => setDigestFilter(e.currentTarget.value)} />
            <Button variant="default" onClick={() => void handleLookupDigest()}>Search digest</Button>
          </Group>
          <Table.ScrollContainer minWidth={720}>
            <Table striped>
              <Table.Thead>
                <Table.Tr><Table.Th>Workload</Table.Th><Table.Th>Namespace</Table.Th><Table.Th>Cluster</Table.Th><Table.Th>Slot</Table.Th><Table.Th>Digest</Table.Th><Table.Th>Scanned</Table.Th><Table.Th ta="right">Actions</Table.Th></Table.Tr>
              </Table.Thead>
              <Table.Tbody>
                {inventory.map((entry) => (
                  <Table.Tr key={entry.id}>
                    <Table.Td>{entry.workloadName}</Table.Td>
                    <Table.Td>{entry.namespace}</Table.Td>
                    <Table.Td><Code>{entry.clusterId}</Code></Table.Td>
                    <Table.Td><Badge size="xs" variant="outline">{entry.slot}</Badge></Table.Td>
                    <Table.Td><Code style={{ fontVariantNumeric: "tabular-nums" }}>{entry.imageDigest.slice(0, 20)}…</Code></Table.Td>
                    <Table.Td style={{ fontVariantNumeric: "tabular-nums", whiteSpace: "nowrap" }}>{new Date(entry.lastScannedAt).toLocaleString()}</Table.Td>
                    <Table.Td ta="right">
                      <Button size="compact-xs" color="red" variant="light" loading={busy} onClick={() => void handleQuarantine(entry.imageDigest)}>Quarantine</Button>
                    </Table.Td>
                  </Table.Tr>
                ))}
              </Table.Tbody>
            </Table>
          </Table.ScrollContainer>
          {!inventory.length && <Alert variant="light" color="gray">No runtime image digests recorded yet.</Alert>}
          {nextCursor && <Button variant="default" w="fit-content" onClick={() => void load(nextCursor)}>Load more</Button>}
        </Stack>
      </Paper>

      <SimpleGrid cols={{ base: 1, md: 2 }}>
        <Paper withBorder p="md">
          <Stack gap="sm">
            <Title order={4}>Record runtime inventory entry</Title>
            <form onSubmit={(e) => void handleRecordInventory(e)}>
              <Stack gap="xs">
                <RefInput label="Cluster ID" required value={invCluster} onChange={(e) => setInvCluster(e.currentTarget.value)} />
                <RefInput label="Workload name" required value={invWorkload} onChange={(e) => setInvWorkload(e.currentTarget.value)} />
                <Select label="Pod slot" data={["CONTAINER", "INIT_CONTAINER", "NATIVE_SIDECAR", "IMAGE_VOLUME", "EPHEMERAL_DEBUG"]} value={invSlot} onChange={(v) => setInvSlot((v as PodContainerSlot) ?? "CONTAINER")} />
                <Group justify="flex-end"><Button type="submit" variant="default" loading={busy}>Record entry</Button></Group>
              </Stack>
            </form>
          </Stack>
        </Paper>

        <Paper withBorder p="md">
          <Stack gap="sm">
            <Title order={4}>Create CVE waiver</Title>
            <form onSubmit={(e) => void handleWaiver(e)}>
              <Stack gap="xs">
                <RefInput label="Image digest" placeholder="sha256:..." required value={waiverDigest} onChange={(e) => setWaiverDigest(e.currentTarget.value)} />
                <SimpleGrid cols={{ base: 1, sm: 2 }}>
                  <TextInput label="CVE ID" required value={waiverCve} onChange={(e) => setWaiverCve(e.currentTarget.value)} />
                  <TextInput label="Approved by" required value={waiverApprover} onChange={(e) => setWaiverApprover(e.currentTarget.value)} />
                </SimpleGrid>
                <TextInput label="Reason" required value={waiverReason} onChange={(e) => setWaiverReason(e.currentTarget.value)} />
                <TextInput label="Compensating controls" required value={waiverControls} onChange={(e) => setWaiverControls(e.currentTarget.value)} />
                <Group justify="flex-end"><Button type="submit" loading={busy}>Create waiver</Button></Group>
              </Stack>
            </form>
          </Stack>
        </Paper>
      </SimpleGrid>
    </Stack>
  );
}
