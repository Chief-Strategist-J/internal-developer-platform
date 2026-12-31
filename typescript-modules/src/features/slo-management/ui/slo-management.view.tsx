"use client";

import React, { useCallback, useEffect, useMemo, useState } from "react";
import { FIELD_RULES } from "../../../shared/field-rules";
import { Alert, Badge, Box, Code, CopyButton, Grid, Group, Modal, Paper, ScrollArea, SimpleGrid, Stack, Table, Text } from "@mantine/core";
import { IconActivityHeartbeat, IconChartBar, IconCheck, IconCopy, IconEdit, IconHistory, IconKey, IconRefresh, IconShieldCheck } from "@tabler/icons-react";
import { THEME_STATUS_COLOR } from "../../../shared/theme/theme";
import { AppActionIcon, AppButton } from "../../../shared/ui/action-button";
import { AppAutocomplete, AppNumberInput, AppSelect, AppTextInput } from "../../../shared/ui/inputs";
import { NoticeAlert, ProblemCodeBadge } from "../../../shared/ui/problem-alert";
import { RefInput } from "../../../shared/ui/ref-input";
import { SectionHeader } from "../../../shared/ui/section-header";
import { SignInRequired } from "../../../shared/ui/sign-in-required";
import {
  BudgetGateDecisionDTO,
  CRDFamily,
  CRDExportResponseDTO,
  DeploymentType,
  FreezeMode,
  MonthlyScorecardResponseDTO,
  SLIKind,
  SLODefinitionResponseDTO,
  SLOEvaluationHistoryItemDTO,
  SLOEvaluationResponseDTO,
  SLOStatus,
  SloManagementHttpAdapter
} from "../adapter/slo-management.adapter";
import { allPages } from "../../../shared/utils.pages";

const STATUS_COLOR: Record<SLOStatus, string> = {
  DRAFT: THEME_STATUS_COLOR.neutral,
  ACTIVE: THEME_STATUS_COLOR.ok,
  FROZEN: THEME_STATUS_COLOR.danger,
  RETIRED: THEME_STATUS_COLOR.neutral
};

export function SloManagementViewComponent({ token, baseUrl, onSignIn }: { token: string; baseUrl: string; onSignIn: () => void }) {
  const api = useMemo(() => new SloManagementHttpAdapter(baseUrl), [baseUrl]);
  const [slos, setSlos] = useState<readonly SLODefinitionResponseDTO[]>([]);
  const [nextCursor, setNextCursor] = useState("");
  const [scorecards, setScorecards] = useState<readonly MonthlyScorecardResponseDTO[]>([]);
  const [notice, setNotice] = useState<{ ok: boolean; text: string } | null>(null);
  const [busy, setBusy] = useState(false);

  const [serviceName, setServiceName] = useState("");
  const [namespace, setNamespace] = useState("");
  const [ownerGroup, setOwnerGroup] = useState("");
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

  const [editingSlo, setEditingSlo] = useState<SLODefinitionResponseDTO | null>(null);
  const [editTargetPpm, setEditTargetPpm] = useState<number>(999000);
  const [editWindowDays, setEditWindowDays] = useState<number>(28);
  const [editDescription, setEditDescription] = useState("");

  const [budgetTarget, setBudgetTarget] = useState<SLODefinitionResponseDTO | null>(null);
  const [errorBudget, setErrorBudget] = useState<SLOEvaluationHistoryItemDTO | null>(null);
  const [historyItems, setHistoryItems] = useState<readonly SLOEvaluationHistoryItemDTO[]>([]);
  const [historyCursor, setHistoryCursor] = useState("");

  const [gateService, setGateService] = useState("");
  const [gateType, setGateType] = useState<DeploymentType>("FEATURE");
  const [gateDeploymentId, setGateDeploymentId] = useState("");
  const [gateOverrideToken, setGateOverrideToken] = useState("");
  const [gateDecision, setGateDecision] = useState<BudgetGateDecisionDTO | null>(null);

  const [overrideSloId, setOverrideSloId] = useState("");
  const [overrideJustification, setOverrideJustification] = useState("");
  const [overrideTtl, setOverrideTtl] = useState<number>(1800);
  const [issuedToken, setIssuedToken] = useState("");

  const [periodMonth, setPeriodMonth] = useState(() => new Date().toISOString().slice(0, 7));

  const load = useCallback(async (cursor = "") => {
    if (!token) {
      setSlos([]);
      setScorecards([]);
      setNextCursor("");
      return;
    }
    const [sRes, cRes] = await Promise.all([
      api.listSLOs(token, { cursor }),
      cursor ? Promise.resolve(null) : allPages((c) => api.listScorecards(token, c))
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

  const openEditSLO = (slo: SLODefinitionResponseDTO) => {
    setEditingSlo(slo);
    setEditTargetPpm(slo.targetPpm);
    setEditWindowDays(slo.windowDays);
    setEditDescription(slo.description ?? "");
  };

  const handlePatchSLO = async (e: React.FormEvent) => {
    e.preventDefault();
    if (!editingSlo) return;
    setBusy(true);
    const res = await api.patchSLO(
      token,
      editingSlo.id,
      {
        targetPpm: editTargetPpm,
        windowDays: editWindowDays,
        description: editDescription.trim()
      },
      editingSlo.version
    );
    setBusy(false);
    if (!res.success) {
      setNotice({ ok: false, text: res.error.message });
      return;
    }
    setEditingSlo(null);
    setNotice({ ok: true, text: `SLO ${res.data.name} updated.` });
    await load();
  };

  const handleLoadHistory = async (slo: SLODefinitionResponseDTO, cursor = "") => {
    setBusy(true);
    const [budgetRes, historyRes] = await Promise.all([
      cursor ? Promise.resolve(null) : api.getSLOErrorBudget(token, slo.id),
      api.getSLOHistory(token, slo.id, { cursor: cursor || undefined })
    ]);
    setBusy(false);
    setBudgetTarget(slo);
    if (budgetRes) {
      if (budgetRes.success) {
        setErrorBudget(budgetRes.data);
      } else {
        setErrorBudget(null);
        setNotice({ ok: false, text: budgetRes.error.message });
      }
    }
    if (historyRes.success) {
      setHistoryItems((current) => (cursor ? [...current, ...historyRes.data.items] : historyRes.data.items));
      setHistoryCursor(historyRes.data.hasMore ? historyRes.data.nextCursor : "");
    } else {
      setNotice({ ok: false, text: historyRes.error.message });
    }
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

  const activeSlos = slos.filter((s) => s.status === "ACTIVE").length;
  const frozenSlos = slos.filter((s) => s.status === "FROZEN").length;
  const enforcingSlos = slos.filter((s) => s.freezeMode === "ENFORCE").length;

  return (
    <Stack gap={16} w="100%">
      {notice && <NoticeAlert notice={notice} onClose={() => setNotice(null)} />}

      <SimpleGrid cols={{ base: 2, lg: 4 }} spacing={8} verticalSpacing={8}>
        <Paper withBorder radius="md" p={12} bg="var(--bg-surface)">
          <Stack gap={4}>
            <Text fz={11} c="var(--text-muted)" fw={500} tt="uppercase" style={{ letterSpacing: "0.05em" }}>Total objectives</Text>
            <Text fz={22} lh={1.15} fw={600} c="var(--text-primary)" className="tabular-nums" style={{ letterSpacing: "-0.02em" }}>{slos.length}</Text>
            <Text fz={11} c="var(--text-secondary)">Defined SLOs</Text>
          </Stack>
        </Paper>
        <Paper withBorder radius="md" p={12} bg="var(--bg-surface)">
          <Stack gap={4}>
            <Text fz={11} c="var(--text-muted)" fw={500} tt="uppercase" style={{ letterSpacing: "0.05em" }}>Active</Text>
            <Text fz={22} lh={1.15} fw={600} c={activeSlos > 0 ? THEME_STATUS_COLOR.ok : "var(--text-primary)"} className="tabular-nums" style={{ letterSpacing: "-0.02em" }}>{activeSlos}</Text>
            <Text fz={11} c="var(--text-secondary)">Evaluating budgets</Text>
          </Stack>
        </Paper>
        <Paper withBorder radius="md" p={12} bg="var(--bg-surface)">
          <Stack gap={4}>
            <Text fz={11} c="var(--text-muted)" fw={500} tt="uppercase" style={{ letterSpacing: "0.05em" }}>Frozen</Text>
            <Text fz={22} lh={1.15} fw={600} c={frozenSlos > 0 ? THEME_STATUS_COLOR.danger : "var(--text-primary)"} className="tabular-nums" style={{ letterSpacing: "-0.02em" }}>{frozenSlos}</Text>
            <Text fz={11} c="var(--text-secondary)">Budget exhausted</Text>
          </Stack>
        </Paper>
        <Paper withBorder radius="md" p={12} bg="var(--bg-surface)">
          <Stack gap={4}>
            <Text fz={11} c="var(--text-muted)" fw={500} tt="uppercase" style={{ letterSpacing: "0.05em" }}>Enforcing gate</Text>
            <Text fz={22} lh={1.15} fw={600} c="var(--text-primary)" className="tabular-nums" style={{ letterSpacing: "-0.02em" }}>{enforcingSlos}</Text>
            <Text fz={11} c="var(--text-secondary)">Blocking deploys</Text>
          </Stack>
        </Paper>
      </SimpleGrid>

      <Paper withBorder w="100%" p={16} radius="lg" bg="var(--bg-surface)">
        <Stack gap={12}>
          <SectionHeader title="Create Service Level Objective definition" icon={<IconActivityHeartbeat size={15} aria-hidden="true" />} />
          <form onSubmit={(e) => void handleCreateSLO(e)}>
            <Stack gap={10}>
              <SimpleGrid cols={{ base: 1, sm: 2, md: 4 }} spacing={8} verticalSpacing={8}>
                <AppTextInput clearable label="Service Level Objective name" description="Unique name identifying this reliability objective" required value={name} onChange={(e) => setName(e.currentTarget.value)} />
                <RefInput label="Service" description="Catalog service monitored by this objective" required {...FIELD_RULES.dnsLabel} value={serviceName} onChange={(e) => {
                  const next = e.currentTarget.value;
                  const known = slos.find((s) => s.serviceName === next);
                  setServiceName(next);
                  if (known) {
                    setNamespace(known.namespace);
                    setOwnerGroup(known.ownerGroup);
                  }
                }} />
                <RefInput label="Namespace" description="Kubernetes namespace running the service" required value={namespace} onChange={(e) => setNamespace(e.currentTarget.value)} />
                <AppAutocomplete label="Owner group" description="Team accountable for maintaining the error budget" required data={[...new Set(slos.map((s) => s.ownerGroup).filter(Boolean))]} value={ownerGroup} onChange={setOwnerGroup} />
              </SimpleGrid>
              <SimpleGrid cols={{ base: 1, sm: 2, lg: 3 }} spacing={8} verticalSpacing={8}>
                <AppSelect searchable label="Service Level Indicator kind" description="Reliability signal measured by the queries" data={["AVAILABILITY", "LATENCY"]} value={sliKind} onChange={(v) => setSliKind((v as SLIKind) ?? "AVAILABILITY")} />
                <AppNumberInput showStepper label="Target (parts per million)" description="Success threshold expressed in parts per million" min={1} max={999999} value={targetPpm} onChange={(v) => setTargetPpm(typeof v === "number" ? v : 999000)} />
                <AppNumberInput showStepper label="Window (days)" description="Rolling compliance evaluation window in days" min={1} max={90} value={windowDays} onChange={(v) => setWindowDays(typeof v === "number" ? v : 28)} />
                <AppSelect searchable label="Freeze mode" description="Whether exhausted budgets block or only audit deployments" data={["ENFORCE", "AUDIT_ONLY"]} value={freezeMode} onChange={(v) => setFreezeMode((v as FreezeMode) ?? "ENFORCE")} />
                <AppSelect searchable label="Custom Resource Definition family" description="Kubernetes operator format generated on export" data={["SLOTH", "PYRRA"]} value={crdFamily} onChange={(v) => setCrdFamily((v as CRDFamily) ?? "SLOTH")} />
              </SimpleGrid>
              <SimpleGrid cols={{ base: 1, sm: 2 }} spacing={8} verticalSpacing={8}>
                <AppAutocomplete label="Good events query" description="Prometheus metric query counting successful requests" required data={[...new Set(slos.map((s) => s.goodEventsQuery).filter(Boolean))]} value={goodQuery} onChange={setGoodQuery} />
                <AppAutocomplete label="Total events query" description="Prometheus metric query counting all eligible requests" required data={[...new Set(slos.map((s) => s.totalEventsQuery).filter(Boolean))]} value={totalQuery} onChange={setTotalQuery} />
              </SimpleGrid>
              <Group justify="flex-end" gap={8} pt={10} style={{ borderTop: "1px solid var(--border-subtle)" }}>
                <AppButton type="submit" loading={busy}>Create objective</AppButton>
              </Group>
            </Stack>
          </form>
        </Stack>
      </Paper>

      <Paper withBorder w="100%" p={16}>
        <Stack gap={16}>
          <SectionHeader
            title="Service Level Objective definitions"
            count={slos.length}
            icon={<IconActivityHeartbeat size={15} aria-hidden="true" />}
            actions={<AppButton intent="secondary" compact leftSection={<IconRefresh size={12} aria-hidden="true" />} onClick={() => void load()}>Refresh</AppButton>}
          />

          <Table.ScrollContainer minWidth={720}>
            <Table>
              <Table.Thead>
                <Table.Tr><Table.Th>Name</Table.Th><Table.Th>Service</Table.Th><Table.Th>Kind</Table.Th><Table.Th ta="right">Target (parts per million)</Table.Th><Table.Th>Freeze</Table.Th><Table.Th>Status</Table.Th><Table.Th ta="right">Actions</Table.Th></Table.Tr>
              </Table.Thead>
              <Table.Tbody>
                {slos.map((s) => (
                  <Table.Tr key={s.id}>
                    <Table.Td><Code>{s.name}</Code></Table.Td>
                    <Table.Td>{s.serviceName}</Table.Td>
                    <Table.Td>{s.sliKind}</Table.Td>
                    <Table.Td ta="right" className="tabular-nums">{s.targetPpm}</Table.Td>
                    <Table.Td>{s.freezeMode}</Table.Td>
                    <Table.Td><Badge size="xs" variant="dot" color={STATUS_COLOR[s.status]}>{s.status}</Badge></Table.Td>
                    <Table.Td ta="right">
                      <Group gap={8} justify="flex-end" wrap="nowrap">
                        {s.status === "DRAFT" && (
                          <AppButton compact intent="secondary" loading={busy} onClick={() => void handleTransition(s, "ACTIVE")}>Activate</AppButton>
                        )}
                        {s.status === "ACTIVE" && (
                          <AppButton compact intent="secondary" loading={busy} onClick={() => void handleEvaluate(s)}>Evaluate</AppButton>
                        )}
                        <AppButton compact intent="ghost" leftSection={<IconHistory size={12} aria-hidden="true" />} loading={busy} onClick={() => void handleLoadHistory(s)}>History</AppButton>
                        <AppButton compact intent="ghost" onClick={() => void handleExportCRD(s)}>CRD</AppButton>
                        {s.status !== "RETIRED" && (
                          <AppButton compact intent="secondary" leftSection={<IconEdit size={12} aria-hidden="true" />} onClick={() => openEditSLO(s)}>Edit</AppButton>
                        )}
                        {s.status !== "RETIRED" && (
                          <AppButton
                            compact
                            intent="danger"
                            loading={busy}
                            confirmTitle="Retire Service Level Objective"
                            confirmMessage={`Retire ${s.name}? It will stop enforcing deployment gates for ${s.serviceName}.`}
                            confirmLabel="Retire objective"
                            onClick={() => void handleTransition(s, "RETIRED")}
                          >
                            Retire
                          </AppButton>
                        )}
                      </Group>
                    </Table.Td>
                  </Table.Tr>
                ))}
              </Table.Tbody>
            </Table>
          </Table.ScrollContainer>
          {!slos.length && <Alert variant="light" color={THEME_STATUS_COLOR.neutral}>No SLO definitions registered yet.</Alert>}
          {nextCursor && <AppButton compact intent="secondary" w="fit-content" onClick={() => void load(nextCursor)}>Load more</AppButton>}
        </Stack>
      </Paper>

      {lastEvaluation && (
        <Paper
          role="status"
          withBorder
          p={16}
          radius="lg"
          bg="var(--bg-surface)"
          style={{
            borderLeft: `3px solid var(--mantine-color-${lastEvaluation.burnClassification === "OK" ? THEME_STATUS_COLOR.ok : THEME_STATUS_COLOR.warn}-6)`
          }}
        >
          <Stack gap={12}>
            <Group justify="space-between" wrap="wrap" gap={8}>
              <Text size="sm" fw={600} c="var(--text-primary)" style={{ letterSpacing: "-0.015em" }}>
                Evaluation: {lastEvaluation.serviceName} ({lastEvaluation.burnClassification})
              </Text>
              <Badge size="xs" radius="sm" variant="dot" color={lastEvaluation.burnClassification === "OK" ? THEME_STATUS_COLOR.ok : THEME_STATUS_COLOR.warn}>
                {lastEvaluation.budgetState}
              </Badge>
            </Group>
            <SimpleGrid cols={{ base: 1, sm: 3 }} spacing={8} verticalSpacing={8}>
              <Paper withBorder radius="md" p={12} bg="var(--bg-canvas)">
                <Stack gap={4}>
                  <Text fz={11} c="var(--text-muted)" fw={500} tt="uppercase" style={{ letterSpacing: "0.05em" }}>SLI</Text>
                  <Text fz={20} lh={1.2} fw={600} className="tabular-nums" style={{ letterSpacing: "-0.02em" }}>{lastEvaluation.sliPpm} ppm</Text>
                </Stack>
              </Paper>
              <Paper withBorder radius="md" p={12} bg="var(--bg-canvas)">
                <Stack gap={4}>
                  <Text fz={11} c="var(--text-muted)" fw={500} tt="uppercase" style={{ letterSpacing: "0.05em" }}>Remaining budget</Text>
                  <Text fz={20} lh={1.2} fw={600} className="tabular-nums" style={{ letterSpacing: "-0.02em" }}>{lastEvaluation.remainingBudgetPpm} ppm</Text>
                </Stack>
              </Paper>
              <Paper withBorder radius="md" p={12} bg="var(--bg-canvas)">
                <Stack gap={4}>
                  <Text fz={11} c="var(--text-muted)" fw={500} tt="uppercase" style={{ letterSpacing: "0.05em" }}>Errors consumed</Text>
                  <Text fz={20} lh={1.2} fw={600} className="tabular-nums" style={{ letterSpacing: "-0.02em" }}>{lastEvaluation.consumedErrors}/{lastEvaluation.allowableErrors}</Text>
                </Stack>
              </Paper>
            </SimpleGrid>
          </Stack>
        </Paper>
      )}

      {budgetTarget && (
        <Paper withBorder w="100%" p={16} radius="lg" bg="var(--bg-surface)">
          <Stack gap={12}>
            <SectionHeader
              title={`Error budget & history: ${budgetTarget.name}`}
              badge={<Code className="tabular-nums">{budgetTarget.id}</Code>}
              icon={<IconHistory size={15} aria-hidden="true" />}
              actions={
                <Group gap={8}>
                  <AppButton compact intent="secondary" onClick={() => void handleLoadHistory(budgetTarget)}>Refresh</AppButton>
                  <AppButton compact intent="ghost" onClick={() => { setBudgetTarget(null); setErrorBudget(null); setHistoryItems([]); setHistoryCursor(""); }}>Close</AppButton>
                </Group>
              }
            />
            {errorBudget && (
              <SimpleGrid cols={{ base: 1, sm: 4 }} spacing={8} verticalSpacing={8}>
                <Paper withBorder radius="md" p={12} bg="var(--bg-canvas)">
                  <Stack gap={4}>
                    <Text fz={11} c="var(--text-muted)" fw={500} tt="uppercase">Budget state</Text>
                    <Group gap={6}>
                      <Badge size="xs" variant="dot" color={errorBudget.burnClassification === "OK" || errorBudget.burnClassification === "NONE" ? THEME_STATUS_COLOR.ok : THEME_STATUS_COLOR.warn}>{errorBudget.budgetState}</Badge>
                      {errorBudget.lowVolumeDeferred && <Badge size="xs" variant="light" color={THEME_STATUS_COLOR.neutral}>Low volume</Badge>}
                    </Group>
                  </Stack>
                </Paper>
                <Paper withBorder radius="md" p={12} bg="var(--bg-canvas)">
                  <Stack gap={4}>
                    <Text fz={11} c="var(--text-muted)" fw={500} tt="uppercase">SLI</Text>
                    <Text fz={18} fw={600} className="tabular-nums">{errorBudget.sliPpm} ppm</Text>
                  </Stack>
                </Paper>
                <Paper withBorder radius="md" p={12} bg="var(--bg-canvas)">
                  <Stack gap={4}>
                    <Text fz={11} c="var(--text-muted)" fw={500} tt="uppercase">Remaining budget</Text>
                    <Text fz={18} fw={600} className="tabular-nums">{errorBudget.remainingBudgetPpm} ppm</Text>
                  </Stack>
                </Paper>
                <Paper withBorder radius="md" p={12} bg="var(--bg-canvas)">
                  <Stack gap={4}>
                    <Text fz={11} c="var(--text-muted)" fw={500} tt="uppercase">Errors (consumed / allowed)</Text>
                    <Text fz={18} fw={600} className="tabular-nums">{errorBudget.consumedErrors} / {errorBudget.allowableErrors}</Text>
                  </Stack>
                </Paper>
              </SimpleGrid>
            )}
            <Table.ScrollContainer minWidth={680}>
              <Table>
                <Table.Thead>
                  <Table.Tr>
                    <Table.Th>Evaluated</Table.Th>
                    <Table.Th>Evaluation ID</Table.Th>
                    <Table.Th ta="right">Requests</Table.Th>
                    <Table.Th ta="right">Errors / Allowed</Table.Th>
                    <Table.Th ta="right">SLI (ppm)</Table.Th>
                    <Table.Th ta="right">Remaining (ppm)</Table.Th>
                    <Table.Th>Budget / Burn</Table.Th>
                  </Table.Tr>
                </Table.Thead>
                <Table.Tbody>
                  {historyItems.map((h) => (
                    <Table.Tr key={h.evaluationId}>
                      <Table.Td className="tabular-nums" style={{ whiteSpace: "nowrap" }}>{new Date(h.evaluatedAt).toLocaleString()}</Table.Td>
                      <Table.Td><Code>{h.evaluationId}</Code></Table.Td>
                      <Table.Td ta="right" className="tabular-nums">{h.totalRequests}</Table.Td>
                      <Table.Td ta="right" className="tabular-nums">{h.consumedErrors} / {h.allowableErrors}</Table.Td>
                      <Table.Td ta="right" className="tabular-nums">{h.sliPpm}</Table.Td>
                      <Table.Td ta="right" className="tabular-nums">{h.remainingBudgetPpm}</Table.Td>
                      <Table.Td>{h.budgetState} / {h.burnClassification}{h.lowVolumeDeferred ? " (low volume)" : ""}</Table.Td>
                    </Table.Tr>
                  ))}
                </Table.Tbody>
              </Table>
            </Table.ScrollContainer>
            {!historyItems.length && <Alert variant="light" color={THEME_STATUS_COLOR.neutral}>No evaluation history recorded yet.</Alert>}
            {historyCursor && <AppButton compact intent="secondary" w="fit-content" onClick={() => void handleLoadHistory(budgetTarget, historyCursor)}>Load more history</AppButton>}
          </Stack>
        </Paper>
      )}

      {exportedCrd && (
        <Paper withBorder w="100%" p={16} radius="lg" bg="var(--bg-surface)">
          <Stack gap={12}>
            <SectionHeader
              title={`${exportedCrd.crdFamily} CRD Manifest`}
              badge={<Code className="tabular-nums">{exportedCrd.sloId}</Code>}
              icon={<IconActivityHeartbeat size={15} aria-hidden="true" />}
            />
            <Box
              style={{
                border: "1px solid var(--border-subtle)",
                borderRadius: "var(--mantine-radius-md)",
                overflow: "hidden",
                background: "var(--bg-terminal)"
              }}
            >
              <Group justify="space-between" px={12} py={6} style={{ borderBottom: "1px solid rgba(255, 255, 255, 0.08)" }}>
                <Text fz={11} fw={500} ff="var(--mantine-font-family-monospace)" c="var(--fg-terminal)">
                  {exportedCrd.crdFamily.toLowerCase()}-slo.yaml
                </Text>
                <Text fz={11} ff="var(--mantine-font-family-monospace)" c="var(--fg-terminal-muted)">YAML</Text>
              </Group>
              <ScrollArea.Autosize mah={320}>
                <Code block bg="var(--bg-terminal)" c="var(--fg-terminal)" p={16} style={{ borderRadius: 0 }}>
                  {exportedCrd.manifest}
                </Code>
              </ScrollArea.Autosize>
            </Box>
          </Stack>
        </Paper>
      )}

      <SimpleGrid w="100%" cols={{ base: 1, md: 2 }} spacing={16} verticalSpacing={16}>
        <Paper withBorder w="100%" p={16} h="100%" style={{ display: "flex", flexDirection: "column" }}>
          <Stack gap={16} style={{ flex: 1 }}>
            <SectionHeader title="Error budget gate" icon={<IconShieldCheck size={15} aria-hidden="true" />} />
            <Stack gap={16} style={{ flex: 1 }}>
              <SimpleGrid cols={{ base: 1, sm: 2 }} spacing={16} verticalSpacing={16}>
                <RefInput label="Service name" description="Target service evaluated against remaining error budget" required value={gateService} onChange={(e) => setGateService(e.currentTarget.value)} />
                <AppSelect searchable label="Deployment type" description="Change classification determining whether budget gates block" data={["FEATURE", "RELIABILITY", "HOTFIX", "BUGFIX", "ROLLBACK"]} value={gateType} onChange={(v) => setGateType((v as DeploymentType) ?? "FEATURE")} />
                <RefInput clearable label="Deployment ID" description="Recorded in gate audits; required to enforce" value={gateDeploymentId} onChange={(e) => setGateDeploymentId(e.currentTarget.value)} />
                <AppTextInput clearable label="Override token (optional)" description="One-time emergency token bypassing an exhausted error budget" value={gateOverrideToken} onChange={(e) => setGateOverrideToken(e.currentTarget.value)} />
              </SimpleGrid>
              <Group justify="flex-end" wrap="wrap" gap={8} mt="auto" pt={8} style={{ borderTop: "1px solid var(--border-subtle)" }}>
                <AppButton intent="secondary" loading={busy} onClick={() => void handleBudgetGate(false)}>Check gate</AppButton>
                <AppButton loading={busy} disabled={!gateDeploymentId.trim()} onClick={() => void handleBudgetGate(true)}>Enforce gate</AppButton>
              </Group>
            </Stack>
            {gateDecision && (
              <Alert role="status" color={gateDecision.allowed ? THEME_STATUS_COLOR.ok : THEME_STATUS_COLOR.danger} title={gateDecision.allowed ? "Deployment Allowed" : "Deployment Blocked"}>
                <Stack gap={8}>
                  <Text size="sm" className="tabular-nums">{gateDecision.reason} · Remaining: {gateDecision.remainingBudgetPpm} ppm</Text>
                  {gateDecision.reasonCode && (
                    <Group gap={8}>
                      <ProblemCodeBadge code={gateDecision.reasonCode} severity={gateDecision.allowed ? "success" : "error"} />
                    </Group>
                  )}
                </Stack>
              </Alert>
            )}
          </Stack>
        </Paper>

        <Paper withBorder w="100%" p={16} h="100%" style={{ display: "flex", flexDirection: "column" }}>
          <Stack gap={16} style={{ flex: 1 }}>
            <SectionHeader title="Issue budget override" icon={<IconKey size={15} aria-hidden="true" />} />
            <form onSubmit={(e) => void handleCreateOverride(e)} style={{ display: "flex", flexDirection: "column", flex: 1 }}>
              <Stack gap={16} style={{ flex: 1 }}>
                <AppSelect searchable label="Service Level Objective" description="Frozen objective requiring an override" required data={slos.map((s) => ({ value: s.id, label: `${s.name} (${s.serviceName})` }))} value={overrideSloId || null} onChange={(v) => setOverrideSloId(v ?? "")} />
                <AppTextInput clearable label="Justification" description="Operational reason authorizing a temporary budget bypass" required value={overrideJustification} onChange={(e) => setOverrideJustification(e.currentTarget.value)} />
                <AppNumberInput showStepper label="Time to Live (seconds)" description="Duration before the one-time override token expires" min={60} max={86400} value={overrideTtl} onChange={(v) => setOverrideTtl(typeof v === "number" ? v : 1800)} />
                <Group justify="flex-end" gap={8} mt="auto" pt={8} style={{ borderTop: "1px solid var(--border-subtle)" }}><AppButton type="submit" loading={busy}>Issue override</AppButton></Group>
                {issuedToken && (
                  <Alert role="status" color={THEME_STATUS_COLOR.pending} title="One-time override token">
                    <Group gap={8} wrap="nowrap" align="center">
                      <Text size="xs" ff="monospace" className="tabular-nums" style={{ overflowWrap: "anywhere", flex: 1 }}>{issuedToken}</Text>
                      <CopyButton value={issuedToken}>
                        {({ copied, copy }) => (
                          <AppActionIcon compact size="xs" variant="subtle" color="gray" aria-label={copied ? "Copied token" : "Copy token"} onClick={copy}>
                            {copied ? <IconCheck size={12} aria-hidden="true" /> : <IconCopy size={12} aria-hidden="true" />}
                          </AppActionIcon>
                        )}
                      </CopyButton>
                    </Group>
                  </Alert>
                )}
              </Stack>
            </form>
          </Stack>
        </Paper>
      </SimpleGrid>

      <Paper withBorder w="100%" p={16}>
        <Stack gap={16}>
          <SectionHeader
            title="Monthly reliability scorecards"
            count={scorecards.length}
            icon={<IconChartBar size={15} aria-hidden="true" />}
          />
          <form onSubmit={(e) => void handleGenerateScorecard(e)}>
            <Grid gutter={8} align="flex-end">
              <Grid.Col span={{ base: 12, sm: 9 }}>
                <AppTextInput clearable label="Period month" description="Calendar month in year-month format for the reliability scorecard" required {...FIELD_RULES.month} value={periodMonth} onChange={(e) => setPeriodMonth(e.currentTarget.value)} />
              </Grid.Col>
              <Grid.Col span={{ base: 12, sm: 3 }}>
                <AppButton type="submit" intent="secondary" fullWidth loading={busy}>Generate scorecard</AppButton>
              </Grid.Col>
            </Grid>
          </form>
          <Table.ScrollContainer minWidth={600}>
            <Table>
              <Table.Thead><Table.Tr><Table.Th>Month</Table.Th><Table.Th ta="right">Services</Table.Th><Table.Th ta="right">Met</Table.Th><Table.Th ta="right">Breached</Table.Th><Table.Th>Generated</Table.Th></Table.Tr></Table.Thead>
              <Table.Tbody>
                {scorecards.map((sc) => (
                  <Table.Tr key={sc.id}>
                    <Table.Td className="tabular-nums">{sc.periodMonth}</Table.Td>
                    <Table.Td ta="right" className="tabular-nums">{sc.serviceCount}</Table.Td>
                    <Table.Td ta="right"><Badge size="xs" color={THEME_STATUS_COLOR.ok} className="tabular-nums">{sc.metCount}</Badge></Table.Td>
                    <Table.Td ta="right"><Badge size="xs" color={sc.breachedCount > 0 ? THEME_STATUS_COLOR.danger : THEME_STATUS_COLOR.neutral} className="tabular-nums">{sc.breachedCount}</Badge></Table.Td>
                    <Table.Td className="tabular-nums" style={{ whiteSpace: "nowrap" }}>{new Date(sc.generatedAt).toLocaleString()}</Table.Td>
                  </Table.Tr>
                ))}
              </Table.Tbody>
            </Table>
          </Table.ScrollContainer>
          {!scorecards.length && <Alert variant="light" color={THEME_STATUS_COLOR.neutral}>No monthly scorecards generated yet.</Alert>}
        </Stack>
      </Paper>

      <Modal opened={editingSlo !== null} onClose={() => setEditingSlo(null)} title={editingSlo ? `Edit SLO: ${editingSlo.name}` : "Edit SLO"}>
        <form onSubmit={(e) => void handlePatchSLO(e)}>
          <Stack gap={12}>
            <AppNumberInput showStepper label="Target (parts per million)" min={1} max={999999} value={editTargetPpm} onChange={(v) => setEditTargetPpm(typeof v === "number" ? v : 999000)} />
            <AppNumberInput showStepper label="Window (days)" min={1} max={90} value={editWindowDays} onChange={(v) => setEditWindowDays(typeof v === "number" ? v : 28)} />
            <AppTextInput clearable label="Description" value={editDescription} onChange={(e) => setEditDescription(e.currentTarget.value)} />
            <Group justify="flex-end" gap={8}>
              <AppButton intent="secondary" onClick={() => setEditingSlo(null)}>Cancel</AppButton>
              <AppButton type="submit" loading={busy}>Save changes</AppButton>
            </Group>
          </Stack>
        </form>
      </Modal>
    </Stack>
  );
}
