"use client";

import { FormPage } from "../../../shared/ui/form-page";
import React, { useCallback, useEffect, useMemo, useState } from "react";
import { Alert, Badge, Code, Group, Paper, SimpleGrid, Stack, Table, Tabs, Text } from "@mantine/core";
import { IconAdjustments, IconListDetails, IconRefresh, IconRocket, IconX } from "@tabler/icons-react";
import { THEME_STATUS_COLOR, UI_SPACE } from "../../../shared/theme/theme";
import { AppActionIcon, AppButton } from "../../../shared/ui/action-button";
import { InfoHint, LabelWithHint } from "../../../shared/ui/info-hint";
import { AppSelect, AppTextInput } from "../../../shared/ui/inputs";
import { NoticeAlert } from "../../../shared/ui/problem-alert";
import { RefInput } from "../../../shared/ui/ref-input";
import { SectionCard } from "../../../shared/ui/section-card";
import { SignInRequired } from "../../../shared/ui/sign-in-required";
import { CREATE_OPTION_VALUE, withCreateOption } from "../../../shared/utils.create";
import { word } from "../../../shared/utils.plain";
import {
  DeploymentStrategiesHttpAdapter,
  RolloutExecutionModel,
  RolloutPlanModel,
  RolloutStatus
} from "../adapter/deployment-strategies.adapter";
import { STRATEGY_CREATE_LABELS, STRATEGY_HINTS } from "../models/deployment-strategies.descriptions";
import { EMPTY_PLAN_FORM, buildPlanInput, planFormError, type PlanFormValues } from "../models/deployment-strategies.plan-form";
import { findRunOption, rolloutTargetFromRun, type DeployRunOption } from "../models/deployment-strategies.run-option";
import { PlanFormFields } from "./plan-form-fields";
import { AppRolloutsPanel } from "./app-rollouts-panel";

const STATUS_COLORS: Record<RolloutStatus, string> = {
  INITIALIZING: THEME_STATUS_COLOR.active,
  ROUTING_STEP: THEME_STATUS_COLOR.active,
  ANALYZING: THEME_STATUS_COLOR.pending,
  PAUSED: THEME_STATUS_COLOR.pending,
  PROMOTING: THEME_STATUS_COLOR.ok,
  COMPLETED: THEME_STATUS_COLOR.ok,
  ABORTING: THEME_STATUS_COLOR.warn,
  ABORTED: THEME_STATUS_COLOR.danger
};

export type DeploymentStrategiesTab = "strategies" | "rollouts";

export type DeploymentStrategiesViewProps = Readonly<{
  token: string;
  baseUrl: string;
  onSignIn: () => void;
  deployRuns?: readonly DeployRunOption[];
  rollouts?: React.ReactNode;
  defaultTab?: DeploymentStrategiesTab;
}>;

export function DeploymentStrategiesViewComponent({
  token,
  baseUrl,
  onSignIn,
  deployRuns = [],
  rollouts: rolloutsSlot,
  defaultTab = "strategies"
}: DeploymentStrategiesViewProps) {
  const api = useMemo(() => new DeploymentStrategiesHttpAdapter(baseUrl), [baseUrl]);
  const [activeTab, setActiveTab] = useState<DeploymentStrategiesTab>(defaultTab);
  const [rollouts, setRollouts] = useState<readonly RolloutExecutionModel[]>([]);
  const [selected, setSelected] = useState<RolloutExecutionModel | null>(null);
  const [notice, setNotice] = useState<{ ok: boolean; text: string } | null>(null);
  const [busy, setBusy] = useState(false);
  const [planForm, setPlanForm] = useState<PlanFormValues>(EMPTY_PLAN_FORM);
  const [planId, setPlanId] = useState("");
  const [plans, setPlans] = useState<readonly RolloutPlanModel[]>([]);
  const [creatingPlan, setCreatingPlan] = useState(false);
  const [runId, setRunId] = useState("");
  const [manual, setManual] = useState(false);
  const [workloadId, setWorkloadId] = useState("");
  const [targetImage, setTargetImage] = useState("");
  const [migrationMetadata, setMigrationMetadata] = useState("");

  const load = useCallback(async () => {
    if (!token) {
      setRollouts([]);
      setSelected(null);
      return;
    }
    const [planRes, res] = await Promise.all([api.listPlans(token), api.listRollouts(token)]);
    if (planRes.success) setPlans(planRes.data);
    else setNotice({ ok: false, text: planRes.error.message });
    if (!res.success) {
      setNotice({ ok: false, text: res.error.message });
      return;
    }
    setRollouts(res.data);
  }, [api, token]);

  useEffect(() => {
    void load();
  }, [load]);

  const handleCreatePlan = async (e: React.FormEvent) => {
    e.preventDefault();
    const problem = planFormError(planForm);
    if (problem) {
      setNotice({ ok: false, text: problem });
      return;
    }
    setBusy(true);
    const res = await api.createPlan(token, buildPlanInput(planForm));
    setBusy(false);
    if (!res.success) {
      setNotice({ ok: false, text: res.error.message });
      return;
    }
    setPlanId(res.data.id);
    setPlanForm(EMPTY_PLAN_FORM);
    setCreatingPlan(false);
    setNotice({ ok: true, text: `Rollout plan ${res.data.name} created and selected.` });
    await load();
  };

  const handleStartRollout = async (e: React.FormEvent) => {
    e.preventDefault();
    const target = rolloutTargetFromRun(findRunOption(deployRuns, runId), workloadId, targetImage);
    if (!target.workloadId || !target.targetImage) {
      setNotice({ ok: false, text: STRATEGY_HINTS.pickRun });
      return;
    }
    setBusy(true);
    const res = await api.startRollout(token, {
      planId: planId.trim(),
      ...(runId ? { deployRunId: runId } : {}),
      ...(runId ? {} : target),
      ...(migrationMetadata.trim() ? { migrationMetadata: migrationMetadata.trim() } : {})
    });
    setBusy(false);
    if (!res.success) {
      setNotice({ ok: false, text: res.error.message });
      return;
    }
    setSelected(res.data);
    setRunId("");
    setWorkloadId("");
    setTargetImage("");
    setMigrationMetadata("");
    setNotice({ ok: true, text: `Rollout ${res.data.publicId || res.data.id} started.` });
    await load();
  };

  const inspectRollout = async (executionId: string) => {
    setBusy(true);
    const res = await api.getRollout(token, executionId);
    setBusy(false);
    if (!res.success) {
      setNotice({ ok: false, text: res.error.message });
      return;
    }
    setSelected(res.data);
  };

  if (!token) {
    return <SignInRequired title="Sign in to manage deployment strategies" onSignIn={onSignIn} />;
  }

  const matchedRun = runId ? findRunOption(deployRuns, runId) : undefined;

  return (
    <Stack gap={UI_SPACE.lg} w="100%">
      {notice && <NoticeAlert notice={notice} onClose={() => setNotice(null)} />}

      <Tabs value={activeTab} onChange={(v) => v && setActiveTab(v as DeploymentStrategiesTab)} keepMounted={false}>
        <Tabs.List className="portal-tabs-list" mb="md">
          <Tabs.Tab value="strategies">Rollout strategies</Tabs.Tab>
          <Tabs.Tab value="rollouts">App rollouts</Tabs.Tab>
        </Tabs.List>

        <Tabs.Panel value="strategies">
          <Stack gap={UI_SPACE.lg} w="100%">
            <SimpleGrid cols={{ base: 1, lg: 2 }} spacing={UI_SPACE.lg} verticalSpacing={UI_SPACE.lg}>
        <SectionCard
          title="Create rollout plan"
          subtitle="Define reusable canary or blue-green promotion steps and rollback gates."
          icon={<IconAdjustments size={14} aria-hidden="true" />}
          badge={<InfoHint subject="Create rollout plan" text={STRATEGY_HINTS.createPlan} />}
          height="100%"
        >
          <form onSubmit={(e) => void handleCreatePlan(e)} style={{ display: "flex", flexDirection: "column", flex: 1 }}>
            <Stack gap={UI_SPACE.lg} style={{ flex: 1 }}>
              <PlanFormFields values={planForm} onChange={(patch) => setPlanForm((f) => ({ ...f, ...patch }))} />
              <Group justify="flex-end" gap={UI_SPACE.sm} mt="auto" pt={UI_SPACE.sm} style={{ borderTop: "1px solid var(--border-subtle)" }}>
                <AppButton type="submit" loading={busy}>Create plan</AppButton>
              </Group>
            </Stack>
          </form>
        </SectionCard>

        <SectionCard
          title="Start progressive rollout"
          subtitle="Bind a saved strategy plan to a deployment run or manual workload target."
          icon={<IconRocket size={14} aria-hidden="true" />}
          badge={<InfoHint subject="Start progressive rollout" text={STRATEGY_HINTS.startRollout} />}
          height="100%"
          actions={
            !runId ? (
              <Group gap={4} wrap="nowrap">
                <AppButton compact intent="secondary" aria-expanded={manual} onClick={() => setManual((m) => !m)}>
                  {manual ? "Hide manual entry" : "Enter workload and image manually"}
                </AppButton>
                <InfoHint subject="manual entry" text={STRATEGY_HINTS.manual} />
              </Group>
            ) : undefined
          }
        >
          <form onSubmit={(e) => void handleStartRollout(e)} style={{ display: "flex", flexDirection: "column", flex: 1 }}>
            <Stack gap={UI_SPACE.lg} style={{ flex: 1 }}>
              <SimpleGrid cols={{ base: 1, sm: 2 }} spacing={UI_SPACE.lg} verticalSpacing={UI_SPACE.lg}>
                <AppSelect
                  label={<LabelWithHint label="Rollout plan" hint={STRATEGY_HINTS.plan} />}
                  description="Saved rollout strategy governing traffic steps and thresholds"
                  placeholder="Choose a saved plan"
                  required
                  searchable
                  clearable
                  emptyMessage="No plans yet."
                  data={withCreateOption(plans.map((p) => ({ value: p.id, label: `${p.name} (${p.strategyType})` })), STRATEGY_CREATE_LABELS.plan)}
                  value={planId || null}
                  onChange={(v) => (v === CREATE_OPTION_VALUE ? setCreatingPlan(true) : setPlanId(v ?? ""))}
                />
                <AppSelect
                  label={<LabelWithHint label="Deployment run" hint={STRATEGY_HINTS.deployRun} />}
                  description="The deployment whose image is released"
                  placeholder="Choose a recent deployment"
                  searchable
                  clearable
                  emptyMessage="No deployments yet."
                  data={deployRuns.map((o) => ({ value: o.id, label: o.label }))}
                  value={runId || null}
                  onChange={(v) => setRunId(v ?? "")}
                />
                {manual && !runId && (
                  <RefInput
                    label="Workload name"
                    description="Target service workload receiving the new revision"
                    required
                    value={workloadId}
                    onChange={(e) => setWorkloadId(e.currentTarget.value)}
                  />
                )}
                {manual && !runId && (
                  <RefInput
                    label="Target image"
                    description="Container image reference and digest to roll out"
                    required
                    value={targetImage}
                    onChange={(e) => setTargetImage(e.currentTarget.value)}
                  />
                )}
                <AppTextInput
                  clearable
                  label="Migration metadata (optional)"
                  description="Schema compatibility or migration tag attached to the rollout"
                  value={migrationMetadata}
                  onChange={(e) => setMigrationMetadata(e.currentTarget.value)}
                />
              </SimpleGrid>

              {matchedRun && (
                <Paper withBorder radius="md" p={UI_SPACE.lg} bg="var(--bg-surface-elevated)" component="section" aria-label={STRATEGY_HINTS.derivedTitle}>
                  <Stack gap={4}>
                    <Group gap={4} wrap="nowrap">
                      <Text fz="11px" fw={500} tt="uppercase" c="var(--text-muted)" style={{ letterSpacing: "0.04em" }}>{STRATEGY_HINTS.derivedTitle}</Text>
                      <InfoHint subject={STRATEGY_HINTS.derivedTitle} text={STRATEGY_HINTS.derived} />
                    </Group>
                    <Text size="sm">Workload: <Code>{matchedRun.workloadId}</Code></Text>
                    <Text size="sm">Image: <Code style={{ overflowWrap: "anywhere" }}>{matchedRun.targetImage}</Code></Text>
                  </Stack>
                </Paper>
              )}

              <Group justify="flex-end" gap={UI_SPACE.sm} mt="auto" pt={UI_SPACE.sm} style={{ borderTop: "1px solid var(--border-subtle)" }}>
                <AppButton type="submit" leftSection={<IconRocket size={14} aria-hidden="true" />} loading={busy}>Start rollout</AppButton>
              </Group>
            </Stack>
          </form>
        </SectionCard>
      </SimpleGrid>

      <FormPage opened={creatingPlan} onClose={() => setCreatingPlan(false)} title={STRATEGY_CREATE_LABELS.planTitle} centered size="lg" trapFocus closeOnEscape>
        <form onSubmit={(e) => void handleCreatePlan(e)}>
          <Stack gap={UI_SPACE.lg}>
            <PlanFormFields values={planForm} onChange={(patch) => setPlanForm((f) => ({ ...f, ...patch }))} />
            {notice && !notice.ok && <NoticeAlert notice={notice} />}
            <Group justify="flex-end" wrap="wrap" gap={UI_SPACE.sm} pt={UI_SPACE.sm} style={{ borderTop: "1px solid var(--border-subtle)" }}>
              <AppButton intent="secondary" onClick={() => setCreatingPlan(false)}>Cancel</AppButton>
              <AppButton type="submit" loading={busy}>Create plan</AppButton>
            </Group>
          </Stack>
        </form>
      </FormPage>

      <SectionCard
        title="Progressive rollouts"
        subtitle="Active and completed traffic-shifting executions across workloads."
        icon={<IconListDetails size={14} aria-hidden="true" />}
        badge={<InfoHint subject="Progressive rollouts" text={STRATEGY_HINTS.rollouts} />}
        count={rollouts.length}
        paddedBody={rollouts.length === 0}
        actions={
          <AppButton intent="secondary" compact leftSection={<IconRefresh size={13} aria-hidden="true" />} loading={busy} onClick={() => void load()}>
            Refresh
          </AppButton>
        }
      >
        {rollouts.length === 0 ? (
          <Alert variant="light" color={THEME_STATUS_COLOR.neutral}>No rollouts recorded yet.</Alert>
        ) : (
          <Table.ScrollContainer minWidth={720}>
            <Table>
              <Table.Thead>
                <Table.Tr>
                  <Table.Th>Execution ID</Table.Th>
                  <Table.Th>Workload</Table.Th>
                  <Table.Th>Plan</Table.Th>
                  <Table.Th>Status</Table.Th>
                  <Table.Th ta="right">Weight</Table.Th>
                  <Table.Th>Updated</Table.Th>
                  <Table.Th ta="right">Actions</Table.Th>
                </Table.Tr>
              </Table.Thead>
              <Table.Tbody>
                {rollouts.map((r) => (
                  <Table.Tr key={r.publicId || r.id}>
                    <Table.Td><Code className="tabular-nums">{r.publicId || r.id}</Code></Table.Td>
                    <Table.Td fw={600}>{r.workloadId}</Table.Td>
                    <Table.Td><Code>{r.planId}</Code></Table.Td>
                    <Table.Td>
                      <Badge size="xs" variant="dot" color={STATUS_COLORS[r.status]}>{word(r.status)}</Badge>
                    </Table.Td>
                    <Table.Td ta="right" className="tabular-nums" style={{ whiteSpace: "nowrap" }}>{r.currentWeightPct}% (step {r.currentStepIndex})</Table.Td>
                    <Table.Td className="tabular-nums" style={{ whiteSpace: "nowrap" }}>{new Date(r.updatedAt).toLocaleString()}</Table.Td>
                    <Table.Td ta="right">
                      <AppButton compact intent="secondary" onClick={() => void inspectRollout(r.publicId || r.id)}>Inspect</AppButton>
                    </Table.Td>
                  </Table.Tr>
                ))}
              </Table.Tbody>
            </Table>
          </Table.ScrollContainer>
        )}
      </SectionCard>

      {selected && (
        <SectionCard
          title={`Rollout ${selected.publicId || selected.id}`}
          icon={<IconRocket size={14} aria-hidden="true" />}
          badge={<Badge size="xs" variant="dot" color={STATUS_COLORS[selected.status]}>{word(selected.status)}</Badge>}
          paddedBody={false}
          actions={
            <AppActionIcon compact variant="subtle" color={THEME_STATUS_COLOR.neutral} aria-label="Close rollout inspection" onClick={() => setSelected(null)}>
              <IconX size={14} aria-hidden="true" />
            </AppActionIcon>
          }
        >
          <Table.ScrollContainer minWidth={480}>
            <Table>
              <Table.Thead>
                <Table.Tr>
                  <Table.Th w="28%">Property</Table.Th>
                  <Table.Th>Value</Table.Th>
                </Table.Tr>
              </Table.Thead>
              <Table.Tbody>
                <Table.Tr>
                  <Table.Td c="dimmed" fw={500}>Workload</Table.Td>
                  <Table.Td fw={500}>{selected.workloadId}</Table.Td>
                </Table.Tr>
                <Table.Tr>
                  <Table.Td c="dimmed" fw={500}>Target image</Table.Td>
                  <Table.Td ff="monospace" fw={500} style={{ overflowWrap: "anywhere" }}>{selected.targetImage}</Table.Td>
                </Table.Tr>
                <Table.Tr>
                  <Table.Td c="dimmed" fw={500}>Status</Table.Td>
                  <Table.Td><Badge size="xs" variant="dot" color={STATUS_COLORS[selected.status]}>{word(selected.status)}</Badge></Table.Td>
                </Table.Tr>
                <Table.Tr>
                  <Table.Td c="dimmed" fw={500}>Version</Table.Td>
                  <Table.Td className="tabular-nums">{selected.version}</Table.Td>
                </Table.Tr>
                {selected.errorMessage && (
                  <Table.Tr>
                    <Table.Td c="dimmed" fw={500}>Error</Table.Td>
                    <Table.Td c={THEME_STATUS_COLOR.danger}>{selected.errorMessage}</Table.Td>
                  </Table.Tr>
                )}
              </Table.Tbody>
            </Table>
          </Table.ScrollContainer>
        </SectionCard>
      )}
          </Stack>
        </Tabs.Panel>

        <Tabs.Panel value="rollouts">
          {rolloutsSlot ?? <AppRolloutsPanel token={token} baseUrl={baseUrl} plans={plans} deployRuns={deployRuns} />}
        </Tabs.Panel>
      </Tabs>
    </Stack>
  );
}
