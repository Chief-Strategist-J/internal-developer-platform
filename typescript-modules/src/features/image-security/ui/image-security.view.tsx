"use client";

import React, { useCallback, useEffect, useMemo, useState } from "react";
import { FIELD_RULES } from "../../../shared/field-rules";
import { newIdempotencyKey } from "../../../shared/utils.keys";
import { Alert, Badge, Code, Grid, Group, Paper, SimpleGrid, Stack, Table, Text } from "@mantine/core";
import { IconAlertTriangle, IconContainer, IconRefresh, IconShieldCheck } from "@tabler/icons-react";
import { AppButton } from "../../../shared/ui/action-button";
import { AppSelect, AppTextInput } from "../../../shared/ui/inputs";
import { NoticeAlert } from "../../../shared/ui/problem-alert";
import { RefInput } from "../../../shared/ui/ref-input";
import { SectionHeader } from "../../../shared/ui/section-header";
import { SignInRequired } from "../../../shared/ui/sign-in-required";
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

  const [imageRepo, setImageRepo] = useState("");
  const [imageDigest, setImageDigest] = useState("");
  const [namespace, setNamespace] = useState("");
  const [exposure, setExposure] = useState<WorkloadExposure>("INTERNAL_ONLY");
  const [assessMode, setAssessMode] = useState<ScanAssessMode>("default");
  const [verdict, setVerdict] = useState<ImageAdmissionVerdict | null>(null);

  const [waiverDigest, setWaiverDigest] = useState("");
  const [waiverCve, setWaiverCve] = useState("");
  const [waiverApprover, setWaiverApprover] = useState("");
  const [waiverReason, setWaiverReason] = useState("");
  const [waiverControls, setWaiverControls] = useState("");

  const [invCluster, setInvCluster] = useState("");
  const [invWorkload, setInvWorkload] = useState("");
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
    setWaiverDigest(imageDigest);
    setNotice({ ok: true, text: `Scan verdict: ${res.data.scanStatus}` });
  };

  const handleWaiver = async (e: React.FormEvent) => {
    e.preventDefault();
    setBusy(true);
    const res = await api.createWaiver(token, waiverDigest, {
      exceptionId: `waiv_${newIdempotencyKey()}`,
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
      ? { ok: true, text: `Quarantined ${digest} (${(res.data.affectedWorkloads ?? []).length} workloads affected).` }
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
    <Stack gap={16} w="100%">
      {notice && <NoticeAlert notice={notice} onClose={() => setNotice(null)} />}

      <Paper withBorder w="100%" p={16} bg="var(--bg-surface-elevated)">
        <SectionHeader
          title="Scanner backends"
          icon={<IconShieldCheck size={15} aria-hidden="true" />}
          badge={
            backends ? (
              <Group gap={8} wrap="wrap">
                <Badge size="xs" variant="dot" color="olive">Mode: {backends.activeMode}</Badge>
                <Badge size="xs" variant="light" color={backends.selfHostedConfigured ? "green" : "gray"}>Self-hosted: {backends.selfHostedConfigured ? "Ready" : "Off"}</Badge>
                <Badge size="xs" variant="light" color={backends.cloudGcpConfigured ? "green" : "gray"}>Cloud GCP: {backends.cloudGcpConfigured ? "Ready" : "Off"}</Badge>
              </Group>
            ) : undefined
          }
          actions={
            <Group gap={8} wrap="wrap">
              <AppButton intent="secondary" compact loading={busy} onClick={() => void handleRescan()}>Trigger stale rescan</AppButton>
              <AppButton intent="secondary" compact leftSection={<IconRefresh size={12} aria-hidden="true" />} onClick={() => void load()}>Refresh</AppButton>
            </Group>
          }
        />
      </Paper>

      <Paper withBorder w="100%" p={16}>
        <Stack gap={16}>
          <SectionHeader title="Assess image admission" icon={<IconShieldCheck size={15} aria-hidden="true" />} />
          <form onSubmit={(e) => void handleAssess(e)}>
            <Stack gap={8}>
              <SimpleGrid cols={{ base: 1, sm: 2 }} spacing={8} verticalSpacing={8}>
                <RefInput copyable label="Image repository" description="Container registry path hosting the image" required value={imageRepo} onChange={(e) => setImageRepo(e.currentTarget.value)} />
                <RefInput copyable label="Image digest" description="Immutable SHA-256 digest to inspect for vulnerabilities" required {...FIELD_RULES.imageDigest} value={imageDigest} onChange={(e) => setImageDigest(e.currentTarget.value)} />
              </SimpleGrid>
              <SimpleGrid cols={{ base: 1, sm: 3 }} spacing={8} verticalSpacing={8}>
                <RefInput label="Namespace" description="Target Kubernetes namespace for admission evaluation" required value={namespace} onChange={(e) => setNamespace(e.currentTarget.value)} />
                <AppSelect searchable label="Exposure" description="Network exposure level governing admission strictness" data={["INTERNAL_ONLY", "INTERNET_FACING", "PRIVILEGED"]} value={exposure} onChange={(v) => setExposure((v as WorkloadExposure) ?? "INTERNAL_ONLY")} />
                <AppSelect searchable label="Scanner mode" description="Vulnerability scanner backend used to evaluate the image" data={[{ value: "default", label: "Default" }, { value: "self-hosted", label: "Self-hosted" }, { value: "cloud-gcp", label: "Cloud GCP" }]} value={assessMode} onChange={(v) => setAssessMode((v as ScanAssessMode) ?? "default")} />
              </SimpleGrid>
              <Group justify="flex-end" gap={8}>
                <AppButton type="submit" loading={busy}>Assess image</AppButton>
              </Group>
            </Stack>
          </form>
          {verdict && (
            <Alert color={verdict.admitted ? "green" : "red"} title={`Verdict: ${verdict.scanStatus}`}>
              <Text size="sm" className="tabular-nums">Admitted: {verdict.admitted ? "Yes" : "No"} · Critical vulnerabilities: {verdict.criticalCveCount} · High vulnerabilities: {verdict.highCveCount} · Secrets: {verdict.secretsCount} · Software Bill of Materials: {verdict.hasValidSbom ? "Valid" : "Missing"}</Text>
              {verdict.blockReason && <Text size="sm" fw={600}>{verdict.blockReason}</Text>}
            </Alert>
          )}
        </Stack>
      </Paper>

      <Paper withBorder w="100%" p={16}>
        <Stack gap={16}>
          <SectionHeader
            title="Runtime digest inventory"
            count={inventory.length}
            icon={<IconContainer size={15} aria-hidden="true" />}
          />
          <Grid gap={8} align="flex-end">
            <Grid.Col span={{ base: 12, sm: 10 }}>
              <RefInput isSearch label="Filter by digest" description="Match runtime inventory entries by SHA-256 digest" value={digestFilter} onChange={(e) => setDigestFilter(e.currentTarget.value)} />
            </Grid.Col>
            <Grid.Col span={{ base: 12, sm: 2 }}>
              <AppButton intent="secondary" fullWidth onClick={() => void handleLookupDigest()}>Search digest</AppButton>
            </Grid.Col>
          </Grid>
          <Table.ScrollContainer minWidth={720}>
            <Table>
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
                    <Table.Td><Code className="tabular-nums">{entry.imageDigest.slice(0, 20)}…</Code></Table.Td>
                    <Table.Td className="tabular-nums" style={{ whiteSpace: "nowrap" }}>{Date.parse(entry.lastScannedAt) > 0 ? new Date(entry.lastScannedAt).toLocaleString() : "Not scanned yet"}</Table.Td>
                    <Table.Td ta="right">
                      <AppButton
                        compact
                        intent="danger"
                        loading={busy}
                        confirmTitle="Quarantine image digest"
                        confirmMessage={`Quarantine ${entry.imageDigest.slice(0, 20)}…? Future deployments using this digest will be blocked.`}
                        confirmLabel="Quarantine digest"
                        onClick={() => void handleQuarantine(entry.imageDigest)}
                      >
                        Quarantine
                      </AppButton>
                    </Table.Td>
                  </Table.Tr>
                ))}
              </Table.Tbody>
            </Table>
          </Table.ScrollContainer>
          {!inventory.length && <Alert variant="light" color="gray">No runtime image digests recorded yet.</Alert>}
          {nextCursor && <AppButton compact intent="secondary" w="fit-content" onClick={() => void load(nextCursor)}>Load more</AppButton>}
        </Stack>
      </Paper>

      <SimpleGrid w="100%" cols={{ base: 1, md: 2 }} spacing={16} verticalSpacing={16}>
        <Paper withBorder w="100%" p={16}>
          <Stack gap={16}>
            <SectionHeader title="Record runtime inventory entry" icon={<IconContainer size={15} aria-hidden="true" />} />
            <form onSubmit={(e) => void handleRecordInventory(e)}>
              <Stack gap={8}>
                <RefInput label="Cluster ID" description="Cluster running the container workload" required value={invCluster} onChange={(e) => setInvCluster(e.currentTarget.value)} />
                <RefInput label="Workload name" description="Kubernetes workload consuming the image" required value={invWorkload} onChange={(e) => setInvWorkload(e.currentTarget.value)} />
                <RefInput label="Namespace" description="Kubernetes namespace of the workload" required value={namespace} onChange={(e) => setNamespace(e.currentTarget.value)} />
                <RefInput label="Image digest" description="SHA-256 digest the workload is running" required {...FIELD_RULES.imageDigest} value={imageDigest} onChange={(e) => setImageDigest(e.currentTarget.value)} />
                <AppSelect searchable label="Pod slot" description="Container execution role inside the pod specification" data={["CONTAINER", "INIT_CONTAINER", "NATIVE_SIDECAR", "IMAGE_VOLUME", "EPHEMERAL_DEBUG"]} value={invSlot} onChange={(v) => setInvSlot((v as PodContainerSlot) ?? "CONTAINER")} />
                <Group justify="flex-end" gap={8}><AppButton type="submit" intent="secondary" loading={busy}>Record entry</AppButton></Group>
              </Stack>
            </form>
          </Stack>
        </Paper>

        <Paper withBorder w="100%" p={16}>
          <Stack gap={16}>
            <SectionHeader title="Create vulnerability waiver" icon={<IconAlertTriangle size={15} aria-hidden="true" />} />
            <form onSubmit={(e) => void handleWaiver(e)}>
              <Stack gap={8}>
                <RefInput label="Image digest" description="SHA-256 image digest granted a temporary exception" required {...FIELD_RULES.imageDigest} value={waiverDigest} onChange={(e) => setWaiverDigest(e.currentTarget.value)} />
                <SimpleGrid cols={{ base: 1, sm: 2 }} spacing={8} verticalSpacing={8}>
                  <AppTextInput clearable label="Vulnerability identifier" description="Common Vulnerabilities and Exposures identifier being waived" required value={waiverCve} onChange={(e) => setWaiverCve(e.currentTarget.value)} />
                  <RefInput label="Approver ID" description="Security reviewer authorizing the waiver" required value={waiverApprover} onChange={(e) => setWaiverApprover(e.currentTarget.value)} />
                </SimpleGrid>
                <AppTextInput clearable label="Reason" description="Operational justification for deferring remediation" required value={waiverReason} onChange={(e) => setWaiverReason(e.currentTarget.value)} />
                <AppTextInput clearable label="Compensating controls" description="Mitigations reducing risk while the vulnerability remains present" required value={waiverControls} onChange={(e) => setWaiverControls(e.currentTarget.value)} />
                <Group justify="flex-end" gap={8}><AppButton type="submit" loading={busy}>Create waiver</AppButton></Group>
              </Stack>
            </form>
          </Stack>
        </Paper>
      </SimpleGrid>
    </Stack>
  );
}
