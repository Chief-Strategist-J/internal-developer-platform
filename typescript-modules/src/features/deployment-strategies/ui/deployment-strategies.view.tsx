"use client";

import { RefInput } from "../../../shared/ui/ref-input";
import { SignInRequired } from "../../../shared/ui/sign-in-required";
import React, { useCallback, useEffect, useMemo, useState } from "react";
import { Alert, Badge, Button, Code, Fieldset, Group, NumberInput, Paper, Select, SimpleGrid, Stack, Table, Text, TextInput, Title } from "@mantine/core";
import {
  DeploymentStrategiesHttpAdapter,
  RolloutExecutionModel,
  RolloutPlanModel,
  RolloutStatus,
  StrategyType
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

export function DeploymentStrategiesViewComponent({ token, baseUrl, onSignIn }: { token: string; baseUrl: string; onSignIn: () => void }) {
  const api = useMemo(() => new DeploymentStrategiesHttpAdapter(baseUrl), [baseUrl]);
  const [rollouts, setRollouts] = useState<readonly RolloutExecutionModel[]>([]);
  const [selected, setSelected] = useState<RolloutExecutionModel | null>(null);
  const [notice, setNotice] = useState<{ ok: boolean; text: string } | null>(null);
  const [busy, setBusy] = useState(false);
  const [planName, setPlanName] = useState("");
  const [strategyType, setStrategyType] = useState<StrategyType>("CANARY");
  const [stepWeightPct, setStepWeightPct] = useState<number>(25);
  const [failureThreshold, setFailureThreshold] = useState<number>(0.05);
  const [minSamples, setMinSamples] = useState<number>(10);
  const [planId, setPlanId] = useState("");
  const [plans, setPlans] = useState<readonly RolloutPlanModel[]>([]);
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
    setBusy(true);
    const res = await api.createPlan(token, {
      name: planName.trim(),
      strategyType,
      steps: [{ stepIndex: 0, weightPct: stepWeightPct, pauseDuration: 30_000_000_000, metrics: ["error-rate", "p99-latency"] }],
      failureThreshold,
      minSamples
    });
    setBusy(false);
    if (!res.success) {
      setNotice({ ok: false, text: res.error.message });
      return;
    }
    setPlanId(res.data.id);
    setPlanName("");
    setNotice({ ok: true, text: `Rollout plan ${res.data.name} created and selected.` });
    await load();
  };

  const handleStartRollout = async (e: React.FormEvent) => {
    e.preventDefault();
    setBusy(true);
    const res = await api.startRollout(token, {
      planId: planId.trim(),
      workloadId: workloadId.trim(),
      targetImage: targetImage.trim(),
      ...(migrationMetadata.trim() ? { migrationMetadata: migrationMetadata.trim() } : {})
    });
    setBusy(false);
    if (!res.success) {
      setNotice({ ok: false, text: res.error.message });
      return;
    }
    setSelected(res.data);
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
    <Stack>
      {notice && (
        <Alert color={notice.ok ? "green" : "red"} withCloseButton onClose={() => setNotice(null)}>
          {notice.text}
        </Alert>
      )}
      <SimpleGrid cols={{ base: 1, md: 2 }}>
        <Fieldset legend="Create rollout plan">
          <form onSubmit={(e) => void handleCreatePlan(e)}>
            <Stack gap="xs">
              <TextInput label="Plan name" placeholder="payments-canary" required value={planName} onChange={(e) => setPlanName(e.currentTarget.value)} />
              <Select
                label="Strategy type"
                value={strategyType}
                onChange={(v) => setStrategyType((v as StrategyType) || "CANARY")}
                data={[
                  { value: "CANARY", label: "Canary" },
                  { value: "BLUE_GREEN", label: "Blue-Green" },
                  { value: "PROGRESSIVE_MESH", label: "Progressive Mesh" }
                ]}
              />
              <SimpleGrid cols={{ base: 1, sm: 3 }}>
                <NumberInput label="Initial weight (%)" min={1} max={100} value={stepWeightPct} onChange={(v) => setStepWeightPct(Number(v) || 25)} />
                <NumberInput label="Failure threshold" min={0} max={1} step={0.01} decimalScale={2} value={failureThreshold} onChange={(v) => setFailureThreshold(Number(v) || 0.05)} />
                <NumberInput label="Min samples" min={1} value={minSamples} onChange={(v) => setMinSamples(Number(v) || 10)} />
              </SimpleGrid>
              <Button type="submit" loading={busy} w="fit-content">Create plan</Button>
            </Stack>
          </form>
        </Fieldset>
        <Fieldset legend="Start progressive rollout">
          <form onSubmit={(e) => void handleStartRollout(e)}>
            <Stack gap="xs">
              <Select label="Rollout plan" placeholder="Choose a saved plan" required searchable nothingFoundMessage="No plans yet. Create one first." data={plans.map((p) => ({ value: p.id, label: `${p.name} (${p.strategyType})` }))} value={planId || null} onChange={(v) => setPlanId(v ?? "")} />
              <RefInput label="Workload name" placeholder="payments-api" required value={workloadId} onChange={(e) => setWorkloadId(e.currentTarget.value)} />
              <RefInput label="Target image" placeholder="ghcr.io/org/payments@sha256:..." required value={targetImage} onChange={(e) => setTargetImage(e.currentTarget.value)} />
              <TextInput label="Migration metadata (optional)" placeholder="expand-contract-v2" value={migrationMetadata} onChange={(e) => setMigrationMetadata(e.currentTarget.value)} />
              <Button type="submit" loading={busy} w="fit-content">Start rollout</Button>
            </Stack>
          </form>
        </Fieldset>
      </SimpleGrid>
      <Paper withBorder p="md">
        <Stack gap="sm">
          <Group justify="space-between" wrap="wrap" gap="sm">
            <Title order={4}>Progressive rollouts</Title>
            <Button variant="default" size="xs" loading={busy} onClick={() => void load()}>Refresh</Button>
          </Group>
          <Table.ScrollContainer minWidth={720}>
            <Table striped highlightOnHover>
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
                    <Table.Td><Code style={{ fontVariantNumeric: "tabular-nums" }}>{r.publicId || r.id}</Code></Table.Td>
                    <Table.Td>{r.workloadId}</Table.Td>
                    <Table.Td><Code>{r.planId}</Code></Table.Td>
                    <Table.Td>
                      <Badge size="xs" variant="dot" color={STATUS_COLORS[r.status]}>{r.status}</Badge>
                    </Table.Td>
                    <Table.Td ta="right" style={{ fontVariantNumeric: "tabular-nums", whiteSpace: "nowrap" }}>{r.currentWeightPct}% (step {r.currentStepIndex})</Table.Td>
                    <Table.Td style={{ fontVariantNumeric: "tabular-nums", whiteSpace: "nowrap" }}>{new Date(r.updatedAt).toLocaleString()}</Table.Td>
                    <Table.Td ta="right">
                      <Button size="compact-xs" variant="default" onClick={() => void inspectRollout(r.publicId || r.id)}>Inspect</Button>
                    </Table.Td>
                  </Table.Tr>
                ))}
              </Table.Tbody>
            </Table>
          </Table.ScrollContainer>
          {!rollouts.length && <Alert variant="light" color="gray">No rollouts recorded yet.</Alert>}
        </Stack>
      </Paper>
      {selected && (
        <Alert color="olive" title={`Rollout ${selected.publicId || selected.id}`} withCloseButton onClose={() => setSelected(null)}>
          <Text size="sm">Workload: {selected.workloadId} · Image: {selected.targetImage} · Status: {selected.status} · Version: {selected.version}</Text>
          {selected.errorMessage && <Text size="sm" c="red">Error: {selected.errorMessage}</Text>}
        </Alert>
      )}
    </Stack>
  );
}
