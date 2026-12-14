"use client";

import { RefInput } from "../../../shared/ui/ref-input";
import { SignInRequired } from "../../../shared/ui/sign-in-required";
import React, { useCallback, useEffect, useMemo, useState } from "react";
import { Alert, Badge, Button, Code, Group, NumberInput, Paper, ScrollArea, Select, SimpleGrid, Stack, Table, Text, TextInput, Title } from "@mantine/core";
import {
  BudgetGateDecisionDTO,
  CRDFamily,
  CRDExportResponseDTO,
  DeploymentType,
  FreezeMode,
  MonthlyScorecardResponseDTO,
  SLIKind,
  SLODefinitionResponseDTO,
  SLOEvaluationResponseDTO,
  SLOStatus,
  SloManagementHttpAdapter
} from "../adapter/slo-management.adapter";

const STATUS_COLOR: Record<SLOStatus, string> = {
  DRAFT: "gray",
  ACTIVE: "green",
  FROZEN: "red",
  RETIRED: "dark"
};

export function SloManagementViewComponent({ token, baseUrl, onSignIn }: { token: string; baseUrl: string; onSignIn: () => void }) {
  const api = useMemo(() => new SloManagementHttpAdapter(baseUrl), [baseUrl]);
  const [slos, setSlos] = useState<readonly SLODefinitionResponseDTO[]>([]);
  const [nextCursor, setNextCursor] = useState("");
  const [scorecards, setScorecards] = useState<readonly MonthlyScorecardResponseDTO[]>([]);
  const [notice, setNotice] = useState<{ ok: boolean; text: string } | null>(null);
  const [busy, setBusy] = useState(false);

  const [serviceName, setServiceName] = useState("payments-api");
  const [namespace, setNamespace] = useState("payments-prod");
  const [ownerGroup, setOwnerGroup] = useState("payments-sre");
  const [name, setName] = useState("");
  const [sliKind, setSliKind] = useState<SLIKind>("AVAILABILITY");
  const [targetPpm, setTargetPpm] = useState<number>(999000);
  const [windowDays, setWindowDays] = useState<number>(28);
  const [goodQuery, setGoodQuery] = useState('sum(rate(http_requests_total{status!~"5.."}[5m]))');
  const [totalQuery, setTotalQuery] = useState("sum(rate(http_requests_total[5m]))");
  const [freezeMode, setFreezeMode] = useState<FreezeMode>("ENFORCE");
  const [crdFamily, setCrdFamily] = useState<CRDFamily>("SLOTH");

  const [lastEvaluation, setLastEvaluation] = useState<SLOEvaluationResponseDTO | null>(null);
  const [exportedCrd, setExportedCrd] = useState<CRDExportResponseDTO | null>(null);

  const [gateService, setGateService] = useState("payments-api");
  const [gateType, setGateType] = useState<DeploymentType>("FEATURE");
  const [gateDeploymentId, setGateDeploymentId] = useState("dep-001");
  const [gateOverrideToken, setGateOverrideToken] = useState("");
  const [gateDecision, setGateDecision] = useState<BudgetGateDecisionDTO | null>(null);

  const [overrideSloId, setOverrideSloId] = useState("");
  const [overrideJustification, setOverrideJustification] = useState("");
  const [overrideTtl, setOverrideTtl] = useState<number>(1800);
  const [issuedToken, setIssuedToken] = useState("");

  const [periodMonth, setPeriodMonth] = useState("2026-12");

  const load = useCallback(async (cursor = "") => {
    if (!token) {
      setSlos([]);
      setScorecards([]);
      setNextCursor("");
      return;
    }
    const [sRes, cRes] = await Promise.all([
      api.listSLOs(token, { cursor }),
      cursor ? Promise.resolve(null) : api.listScorecards(token)
    ]);
    if (sRes.success) {
      setSlos((current) => (cursor ? [...current, ...sRes.data.items] : sRes.data.items));
      setNextCursor(sRes.data.nextCursor);
    } else {
      setNotice({ ok: false, text: sRes.error.message });
    }
    if (cRes && cRes.success) {
      setScorecards(cRes.data.items);
    }
  }, [api, token]);

  useEffect(() => {
    void load();
  }, [load]);

  const handleCreateSLO = async (e: React.FormEvent) => {
    e.preventDefault();
    setBusy(true);
    const res = await api.createSLO(token, {
      serviceName,
      namespace,
      ownerGroup,
      name,
      sliKind,
      targetPpm,
      windowDays,
      goodEventsQuery: goodQuery,
      totalEventsQuery: totalQuery,
      latencyThresholdMs: sliKind === "LATENCY" ? 250 : 0,
      minTrafficFloor: 100,
      minAbsoluteErrorCount: 5,
      freezeMode,
      crdFamily
    });
    setBusy(false);
    if (!res.success) {
      setNotice({ ok: false, text: res.error.message });
      return;
    }
    setName("");
    setNotice({ ok: true, text: `SLO ${res.data.name} created.` });
    await load();
  };

  const handleTransition = async (slo: SLODefinitionResponseDTO, targetStatus: string) => {
    setBusy(true);
    const res = await api.transitionSLOLifecycle(token, slo.id, targetStatus, slo.version);
    setBusy(false);
    setNotice(res.success ? { ok: true, text: `SLO ${slo.name} moved to ${res.data.status}.` } : { ok: false, text: res.error.message });
    if (res.success) await load();
  };

  const handleEvaluate = async (slo: SLODefinitionResponseDTO) => {
    setBusy(true);
    const res = await api.evaluateSLO(token, slo.id);
    setBusy(false);
    if (!res.success) {
      setNotice({ ok: false, text: res.error.message });
      return;
    }
    setLastEvaluation(res.data);
    setNotice({ ok: true, text: `Evaluated ${slo.name}: ${res.data.burnClassification}.` });
  };

  const handleExportCRD = async (slo: SLODefinitionResponseDTO) => {
    setBusy(true);
    const res = await api.exportSLOCRD(token, slo.id);
    setBusy(false);
    if (!res.success) {
      setNotice({ ok: false, text: res.error.message });
      return;
    }
    setExportedCrd(res.data);
  };

  const handleBudgetGate = async (enforce: boolean) => {
    setBusy(true);
    const res = enforce
      ? await api.enforceBudgetGate(token, {
        serviceName: gateService,
        deploymentType: gateType,
        deploymentId: gateDeploymentId,
        ...(gateOverrideToken.trim() ? { overrideToken: gateOverrideToken.trim() } : {})
      })
      : await api.checkBudgetGate(token, gateService, gateType);
    setBusy(false);
    if (!res.success) {
      setNotice({ ok: false, text: res.error.message });
      return;
    }
    setGateDecision(res.data);
  };

  const handleCreateOverride = async (e: React.FormEvent) => {
    e.preventDefault();
    setBusy(true);
    const res = await api.createOverride(token, {
      sloId: overrideSloId,
      justification: overrideJustification,
      ttlSeconds: overrideTtl
    });
    setBusy(false);
    if (!res.success) {
      setNotice({ ok: false, text: res.error.message });
      return;
    }
    setIssuedToken(res.data.rawToken ?? "");
    setOverrideJustification("");
    setNotice({ ok: true, text: `Override ${res.data.publicId} issued.` });
  };

  const handleGenerateScorecard = async (e: React.FormEvent) => {
    e.preventDefault();
    setBusy(true);
    const res = await api.generateScorecard(token, periodMonth);
    setBusy(false);
    setNotice(res.success ? { ok: true, text: `Generated scorecard for ${res.data.periodMonth}.` } : { ok: false, text: res.error.message });
    if (res.success) await load();
  };

  if (!token) return <SignInRequired title="Sign in to manage SLOs" onSignIn={onSignIn} />;

  return (
    <Stack>
      {notice && <Alert color={notice.ok ? "green" : "red"} withCloseButton onClose={() => setNotice(null)}>{notice.text}</Alert>}

      <Paper withBorder p="md">
        <Stack gap="sm">
          <Title order={4}>Create SLO definition</Title>
          <form onSubmit={(e) => void handleCreateSLO(e)}>
            <Stack gap="sm">
              <SimpleGrid cols={{ base: 1, sm: 2, md: 4 }}>
                <TextInput label="SLO name" placeholder="availability-99-9" required value={name} onChange={(e) => setName(e.currentTarget.value)} />
                <RefInput label="Service" required value={serviceName} onChange={(e) => setServiceName(e.currentTarget.value)} />
                <RefInput label="Namespace" required value={namespace} onChange={(e) => setNamespace(e.currentTarget.value)} />
                <TextInput label="Owner group" required value={ownerGroup} onChange={(e) => setOwnerGroup(e.currentTarget.value)} />
              </SimpleGrid>
              <SimpleGrid cols={{ base: 2, sm: 3, md: 5 }}>
                <Select label="SLI kind" data={["AVAILABILITY", "LATENCY"]} value={sliKind} onChange={(v) => setSliKind((v as SLIKind) ?? "AVAILABILITY")} />
                <NumberInput label="Target (ppm)" min={1} max={1000000} value={targetPpm} onChange={(v) => setTargetPpm(typeof v === "number" ? v : 999000)} />
                <NumberInput label="Window (days)" min={1} max={90} value={windowDays} onChange={(v) => setWindowDays(typeof v === "number" ? v : 28)} />
                <Select label="Freeze mode" data={["ENFORCE", "AUDIT_ONLY"]} value={freezeMode} onChange={(v) => setFreezeMode((v as FreezeMode) ?? "ENFORCE")} />
                <Select label="CRD family" data={["SLOTH", "PYRRA"]} value={crdFamily} onChange={(v) => setCrdFamily((v as CRDFamily) ?? "SLOTH")} />
              </SimpleGrid>
              <SimpleGrid cols={{ base: 1, sm: 2 }}>
                <TextInput label="Good events query" required value={goodQuery} onChange={(e) => setGoodQuery(e.currentTarget.value)} />
                <TextInput label="Total events query" required value={totalQuery} onChange={(e) => setTotalQuery(e.currentTarget.value)} />
              </SimpleGrid>
              <Group justify="flex-end"><Button type="submit" loading={busy}>Create SLO</Button></Group>
            </Stack>
          </form>
        </Stack>
      </Paper>

      <Paper withBorder p="md">
        <Stack gap="sm">
          <Group justify="space-between" wrap="wrap" gap="sm">
            <Title order={4}>SLO definitions ({slos.length})</Title>
            <Button variant="default" size="xs" onClick={() => void load()}>Refresh</Button>
          </Group>

          <Table.ScrollContainer minWidth={720}>
            <Table striped>
              <Table.Thead>
                <Table.Tr><Table.Th>Name</Table.Th><Table.Th>Service</Table.Th><Table.Th>Kind</Table.Th><Table.Th ta="right">Target (ppm)</Table.Th><Table.Th>Freeze</Table.Th><Table.Th>Status</Table.Th><Table.Th ta="right">Actions</Table.Th></Table.Tr>
              </Table.Thead>
              <Table.Tbody>
                {slos.map((s) => (
                  <Table.Tr key={s.id}>
                    <Table.Td><Code>{s.name}</Code></Table.Td>
                    <Table.Td>{s.serviceName}</Table.Td>
                    <Table.Td>{s.sliKind}</Table.Td>
                    <Table.Td ta="right" style={{ fontVariantNumeric: "tabular-nums" }}>{s.targetPpm}</Table.Td>
                    <Table.Td>{s.freezeMode}</Table.Td>
                    <Table.Td><Badge size="xs" variant="dot" color={STATUS_COLOR[s.status]}>{s.status}</Badge></Table.Td>
                    <Table.Td ta="right">
                      <Group gap="xs" justify="flex-end" wrap="nowrap">
                        {s.status === "DRAFT" && (
                          <Button size="compact-xs" variant="default" loading={busy} onClick={() => void handleTransition(s, "ACTIVE")}>Activate</Button>
                        )}
                        {s.status === "ACTIVE" && (
                          <Button size="compact-xs" variant="default" loading={busy} onClick={() => void handleEvaluate(s)}>Evaluate</Button>
                        )}
                        <Button size="compact-xs" variant="subtle" onClick={() => void handleExportCRD(s)}>CRD</Button>
                        {s.status !== "RETIRED" && (
                          <Button size="compact-xs" variant="light" color="red" loading={busy} onClick={() => void handleTransition(s, "RETIRED")}>Retire</Button>
                        )}
                      </Group>
                    </Table.Td>
                  </Table.Tr>
                ))}
              </Table.Tbody>
            </Table>
          </Table.ScrollContainer>
          {!slos.length && <Alert variant="light" color="gray">No SLO definitions registered yet.</Alert>}
          {nextCursor && <Button variant="default" w="fit-content" onClick={() => void load(nextCursor)}>Load more</Button>}
        </Stack>
      </Paper>

      {lastEvaluation && (
        <Alert color={lastEvaluation.burnClassification === "OK" ? "green" : "orange"} title={`Evaluation: ${lastEvaluation.serviceName} (${lastEvaluation.burnClassification})`}>
          <Text size="sm" style={{ fontVariantNumeric: "tabular-nums" }}>SLI: {lastEvaluation.sliPpm} ppm · Remaining budget: {lastEvaluation.remainingBudgetPpm} ppm · State: {lastEvaluation.budgetState} · Errors: {lastEvaluation.consumedErrors}/{lastEvaluation.allowableErrors}</Text>
        </Alert>
      )}

      {exportedCrd && (
        <Paper withBorder p="md">
          <Stack gap="xs">
            <Title order={5}>{exportedCrd.crdFamily} CRD Manifest (<Code>{exportedCrd.sloId}</Code>)</Title>
            <ScrollArea.Autosize mah={320}>
              <Code block>{exportedCrd.manifest}</Code>
            </ScrollArea.Autosize>
          </Stack>
        </Paper>
      )}

      <SimpleGrid cols={{ base: 1, md: 2 }}>
        <Paper withBorder p="md">
          <Stack gap="sm">
            <Title order={4}>Error budget gate</Title>
            <SimpleGrid cols={{ base: 1, sm: 2 }}>
              <RefInput label="Service name" required value={gateService} onChange={(e) => setGateService(e.currentTarget.value)} />
              <Select label="Deployment type" data={["FEATURE", "RELIABILITY", "HOTFIX", "BUGFIX", "ROLLBACK"]} value={gateType} onChange={(v) => setGateType((v as DeploymentType) ?? "FEATURE")} />
            </SimpleGrid>
            <SimpleGrid cols={{ base: 1, sm: 2 }}>
              <TextInput label="Deployment ID" value={gateDeploymentId} onChange={(e) => setGateDeploymentId(e.currentTarget.value)} />
              <TextInput label="Override token (optional)" value={gateOverrideToken} onChange={(e) => setGateOverrideToken(e.currentTarget.value)} />
            </SimpleGrid>
            <Group justify="flex-end" wrap="wrap" gap="xs">
              <Button variant="default" loading={busy} onClick={() => void handleBudgetGate(false)}>Check gate</Button>
              <Button loading={busy} onClick={() => void handleBudgetGate(true)}>Enforce gate</Button>
            </Group>
            {gateDecision && (
              <Alert color={gateDecision.allowed ? "green" : "red"} title={gateDecision.allowed ? "Deployment Allowed" : "Deployment Blocked"}>
                <Text size="sm" style={{ fontVariantNumeric: "tabular-nums" }}>{gateDecision.reason} ({gateDecision.reasonCode}) · Remaining: {gateDecision.remainingBudgetPpm} ppm</Text>
              </Alert>
            )}
          </Stack>
        </Paper>

        <Paper withBorder p="md">
          <Stack gap="sm">
            <Title order={4}>Issue budget override</Title>
            <form onSubmit={(e) => void handleCreateOverride(e)}>
              <Stack gap="xs">
                <TextInput label="SLO ID" placeholder="slo_..." required value={overrideSloId} onChange={(e) => setOverrideSloId(e.currentTarget.value)} />
                <TextInput label="Justification" required value={overrideJustification} onChange={(e) => setOverrideJustification(e.currentTarget.value)} />
                <NumberInput label="TTL (seconds)" min={60} max={86400} value={overrideTtl} onChange={(v) => setOverrideTtl(typeof v === "number" ? v : 1800)} />
                <Group justify="flex-end"><Button type="submit" loading={busy}>Issue override</Button></Group>
                {issuedToken && <Alert color="yellow" title="One-time override token"><Code>{issuedToken}</Code></Alert>}
              </Stack>
            </form>
          </Stack>
        </Paper>
      </SimpleGrid>

      <Paper withBorder p="md">
        <Stack gap="sm">
          <Title order={4}>Monthly reliability scorecards ({scorecards.length})</Title>
          <form onSubmit={(e) => void handleGenerateScorecard(e)}>
            <Group align="flex-end" wrap="wrap" gap="sm">
              <TextInput label="Period month" placeholder="2026-12" required w={{ base: "100%", sm: 200 }} value={periodMonth} onChange={(e) => setPeriodMonth(e.currentTarget.value)} />
              <Button type="submit" variant="default" loading={busy}>Generate scorecard</Button>
            </Group>
          </form>
          <Table.ScrollContainer minWidth={600}>
            <Table striped>
              <Table.Thead><Table.Tr><Table.Th>Month</Table.Th><Table.Th ta="right">Services</Table.Th><Table.Th ta="right">Met</Table.Th><Table.Th ta="right">Breached</Table.Th><Table.Th>Generated</Table.Th></Table.Tr></Table.Thead>
              <Table.Tbody>
                {scorecards.map((sc) => (
                  <Table.Tr key={sc.id}>
                    <Table.Td style={{ fontVariantNumeric: "tabular-nums" }}>{sc.periodMonth}</Table.Td>
                    <Table.Td ta="right" style={{ fontVariantNumeric: "tabular-nums" }}>{sc.serviceCount}</Table.Td>
                    <Table.Td ta="right"><Badge size="xs" color="green" style={{ fontVariantNumeric: "tabular-nums" }}>{sc.metCount}</Badge></Table.Td>
                    <Table.Td ta="right"><Badge size="xs" color={sc.breachedCount > 0 ? "red" : "gray"} style={{ fontVariantNumeric: "tabular-nums" }}>{sc.breachedCount}</Badge></Table.Td>
                    <Table.Td style={{ fontVariantNumeric: "tabular-nums", whiteSpace: "nowrap" }}>{new Date(sc.generatedAt).toLocaleString()}</Table.Td>
                  </Table.Tr>
                ))}
              </Table.Tbody>
            </Table>
          </Table.ScrollContainer>
          {!scorecards.length && <Alert variant="light" color="gray">No monthly scorecards generated yet.</Alert>}
        </Stack>
      </Paper>
    </Stack>
  );
}
