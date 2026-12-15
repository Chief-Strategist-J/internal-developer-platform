"use client";

import React, { useCallback, useEffect, useMemo, useState } from "react";
import { Alert, Badge, Code, Group, Modal, Paper, SimpleGrid, Stack, Table, Text } from "@mantine/core";
import { AppButton } from "../../../shared/ui/action-button";
import { InfoHint, LabelWithHint } from "../../../shared/ui/info-hint";
import { AppSelect, AppTextInput } from "../../../shared/ui/inputs";
import { RefInput } from "../../../shared/ui/ref-input";
import { CREATE_OPTION_VALUE, withCreateOption } from "../../../shared/utils.create";
import { STRATEGY_CREATE_LABELS, STRATEGY_HINTS } from "../models/deployment-strategies.descriptions";
import { EMPTY_PLAN_FORM, buildPlanInput, planFormError, type PlanFormValues } from "../models/deployment-strategies.plan-form";
import { findRunOption, rolloutTargetFromRun, type DeployRunOption } from "../models/deployment-strategies.run-option";
import { PlanFormFields } from "./plan-form-fields";
import { SectionHeader } from "../../../shared/ui/section-header";
import { SignInRequired } from "../../../shared/ui/sign-in-required";
import {
  DeploymentStrategiesHttpAdapter,
  RolloutExecutionModel,
  RolloutPlanModel,
  RolloutStatus
} from "../adapter/deployment-strategies.adapter";

const STATUS_COLORS: Record<RolloutStatus, string> = {
  INITIALIZING: "olive",
  ROUTING_STEP: "olive",
  ANALYZING: "yellow",
  PAUSED: "yellow",
  PROMOTING: "green",
  COMPLETED: "green",
  ABORTING: "orange",
  ABORTED: "red"
};

export function DeploymentStrategiesViewComponent({ token, baseUrl, onSignIn, deployRuns = [] }: { token: string; baseUrl: string; onSignIn: () => void; deployRuns?: readonly DeployRunOption[] }) {
  const api = useMemo(() => new DeploymentStrategiesHttpAdapter(baseUrl), [baseUrl]);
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
    const planRes = await api.listPlans(token);
    if (planRes.success) setPlans(planRes.data);
    const res = await api.listRollouts(token);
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

  return (
    <Stack gap={16} w="100%">
      {notice && (
        <Alert p={8} color={notice.ok ? "green" : "red"} withCloseButton onClose={() => setNotice(null)}>
          {notice.text}
        </Alert>
      )}
      <SimpleGrid cols={{ base: 1, lg: 2 }} spacing={16} verticalSpacing={16}>
        <Paper withBorder p={16} w="100%">
          <Stack gap={8}>
            <SectionHeader title="Create rollout plan" badge={<InfoHint subject="Create rollout plan" text={STRATEGY_HINTS.createPlan} />} />
            <form onSubmit={(e) => void handleCreatePlan(e)}>
              <Stack gap={8}>
                <PlanFormFields values={planForm} onChange={(patch) => setPlanForm((f) => ({ ...f, ...patch }))} />
                <Group justify="flex-end" gap={8}>
                  <AppButton type="submit" loading={busy}>Create plan</AppButton>
                </Group>
              </Stack>
            </form>
          </Stack>
        </Paper>
        <Paper withBorder p={16} w="100%">
          <Stack gap={8}>
            <SectionHeader title="Start progressive rollout" badge={<InfoHint subject="Start progressive rollout" text={STRATEGY_HINTS.startRollout} />} />
            <form onSubmit={(e) => void handleStartRollout(e)}>
              <Stack gap={8}>
                <SimpleGrid cols={{ base: 1, sm: 2 }} spacing={8} verticalSpacing={8}>
                  <AppSelect label={<LabelWithHint label="Rollout plan" hint={STRATEGY_HINTS.plan} />} description="Saved rollout strategy governing traffic steps and thresholds" placeholder="Choose a saved plan" required searchable clearable emptyMessage="No plans yet." data={withCreateOption(plans.map((p) => ({ value: p.id, label: `${p.name} (${p.strategyType})` })), STRATEGY_CREATE_LABELS.plan)} value={planId || null} onChange={(v) => (v === CREATE_OPTION_VALUE ? setCreatingPlan(true) : setPlanId(v ?? ""))} />
                  <AppSelect label={<LabelWithHint label="Deployment run" hint={STRATEGY_HINTS.deployRun} />} description="The deployment whose image is released" placeholder="Choose a recent deployment" searchable clearable emptyMessage="No deployments yet." data={deployRuns.map((o) => ({ value: o.id, label: o.label }))} value={runId || null} onChange={(v) => setRunId(v ?? "")} />
                  {runId && findRunOption(deployRuns, runId) && (
                    <Stack gap={2} component="section" aria-label={STRATEGY_HINTS.derivedTitle}>
                      <Group gap={4} wrap="nowrap"><Text fw={600} size="sm">{STRATEGY_HINTS.derivedTitle}</Text><InfoHint subject={STRATEGY_HINTS.derivedTitle} text={STRATEGY_HINTS.derived} /></Group>
                      <Text size="sm">Workload: <Code>{findRunOption(deployRuns, runId)!.workloadId}</Code></Text>
                      <Text size="sm">Image: <Code style={{ overflowWrap: "anywhere" }}>{findRunOption(deployRuns, runId)!.targetImage}</Code></Text>
                    </Stack>
                  )}
                  <Group gap={4} wrap="nowrap" align="center">
                    <AppButton compact intent="secondary" aria-expanded={manual} onClick={() => setManual((m) => !m)}>{manual ? "Hide manual entry" : "Enter workload and image manually"}</AppButton>
                    <InfoHint subject="manual entry" text={STRATEGY_HINTS.manual} />
                  </Group>
                  {manual && !runId && <RefInput label="Workload name" description="Target service workload receiving the new revision" required value={workloadId} onChange={(e) => setWorkloadId(e.currentTarget.value)} />}
                  {manual && !runId && <RefInput label="Target image" description="Container image reference and digest to roll out" required value={targetImage} onChange={(e) => setTargetImage(e.currentTarget.value)} />}
                  <AppTextInput clearable label="Migration metadata (optional)" description="Schema compatibility or migration tag attached to the rollout" value={migrationMetadata} onChange={(e) => setMigrationMetadata(e.currentTarget.value)} />
                </SimpleGrid>
                <Group justify="flex-end" gap={8}>
                  <AppButton type="submit" loading={busy}>Start rollout</AppButton>
                </Group>
              </Stack>
            </form>
          </Stack>
        </Paper>
      </SimpleGrid>
      <Modal opened={creatingPlan} onClose={() => setCreatingPlan(false)} title={STRATEGY_CREATE_LABELS.planTitle} size="lg" trapFocus closeOnEscape>
        <form onSubmit={(e) => void handleCreatePlan(e)} noValidate>
          <Stack gap={8}>
            <PlanFormFields values={planForm} onChange={(patch) => setPlanForm((f) => ({ ...f, ...patch }))} />
            {notice && !notice.ok && <Alert p={8} color="red" role="alert">{notice.text}</Alert>}
            <Group justify="flex-end" gap={8}>
              <AppButton compact intent="secondary" onClick={() => setCreatingPlan(false)}>Cancel</AppButton>
              <AppButton compact type="submit" loading={busy}>Create plan</AppButton>
            </Group>
          </Stack>
        </form>
      </Modal>
      <Paper withBorder p={16} w="100%">
        <Stack gap={8}>
          <SectionHeader
            title="Progressive rollouts"
            badge={<InfoHint subject="Progressive rollouts" text={STRATEGY_HINTS.rollouts} />}
            count={rollouts.length}
            actions={<AppButton intent="secondary" compact loading={busy} onClick={() => void load()}>Refresh</AppButton>}
          />
          <Table.ScrollContainer minWidth={720}>
            <Table striped highlightOnHover fz="sm" verticalSpacing={8}>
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
                    <Table.Td>{r.workloadId}</Table.Td>
                    <Table.Td><Code>{r.planId}</Code></Table.Td>
                    <Table.Td>
                      <Badge size="xs" variant="dot" color={STATUS_COLORS[r.status]}>{r.status}</Badge>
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
          {!rollouts.length && <Alert p={8} variant="light" color="gray">No rollouts recorded yet.</Alert>}
        </Stack>
      </Paper>
      {selected && (
        <Alert p={8} color="olive" title={`Rollout ${selected.publicId || selected.id}`} withCloseButton onClose={() => setSelected(null)}>
          <Text size="sm" className="tabular-nums">Workload: {selected.workloadId} · Image: {selected.targetImage} · Status: {selected.status} · Version: {selected.version}</Text>
          {selected.errorMessage && <Text size="sm" c="red">Error: {selected.errorMessage}</Text>}
        </Alert>
      )}
    </Stack>
  );
}
