"use client";

import React, { useMemo, useState } from "react";
import { Alert, Badge, Code, Group, SimpleGrid, Stack, Table, Text } from "@mantine/core";
import { IconAlertTriangle, IconRoute } from "@tabler/icons-react";
import { THEME_STATUS_COLOR, UI_SPACE } from "../../../shared/theme/theme";
import { AppButton } from "../../../shared/ui/action-button";
import { AppNumberInput, AppSelect, AppTextInput } from "../../../shared/ui/inputs";
import { NoticeAlert } from "../../../shared/ui/problem-alert";
import { SectionCard, TABLE_HEAD_CELL_STYLE } from "../../../shared/ui/section-card";
import { word } from "../../../shared/utils.plain";
import type { RolloutPlanModel } from "../adapter/deployment-strategies.adapter";
import { AppRolloutsHttpAdapter, type AppRollout, type AppRolloutDetail, type CreateAppRolloutInput } from "../adapter/deployment-strategies.app-rollouts.adapter";
import { AppRolloutsController } from "../controller/deployment-strategies.app-rollouts.controller";
import { ACTION_STATES, MAX_REASON_LENGTH, TOTAL_WEIGHT, canSetTraffic, splitFor, type RolloutAction } from "../models/deployment-strategies.app-rollout";
import type { DeployRunOption } from "../models/deployment-strategies.run-option";
import { DeploymentStrategiesState } from "../state/deployment-strategies.state";
import { RefInput } from "../../../shared/ui/ref-input";

const EMPTY = { planId: "", environment: "", clusterId: "", namespace: "", workloadId: "", targetImage: "", deployRunId: "" };
const FIELDS = [
  ["environment", "Environment"],
  ["clusterId", "Cluster ID"],
  ["namespace", "Namespace"],
  ["workloadId", "Workload name"],
  ["targetImage", "Target image"]
] as const;

type Props = { token: string; baseUrl: string; plans: readonly RolloutPlanModel[]; deployRuns: readonly DeployRunOption[] };

function Rows({ head, rows, rightAlign }: { head: readonly string[]; rows: readonly (readonly React.ReactNode[])[]; rightAlign?: ReadonlySet<number> }) {
  return (
    <Table.ScrollContainer minWidth={640}>
      <Table>
        <Table.Thead>
          <Table.Tr>
            {head.map((h, idx) => (
              <Table.Th key={h} ta={rightAlign?.has(idx) ? "right" : undefined} style={TABLE_HEAD_CELL_STYLE}>
                {h}
              </Table.Th>
            ))}
          </Table.Tr>
        </Table.Thead>
        <Table.Tbody>
          {rows.map((cells, i) => (
            <Table.Tr key={i}>
              {cells.map((c, j) => (
                <Table.Td key={j} ta={rightAlign?.has(j) ? "right" : undefined} className={rightAlign?.has(j) ? "tabular-nums" : undefined}>
                  {c}
                </Table.Td>
              ))}
            </Table.Tr>
          ))}
        </Table.Tbody>
      </Table>
    </Table.ScrollContainer>
  );
}

function useAppRollouts(baseUrl: string) {
  const [, setVersion] = useState(0);
  return useMemo(() => {
    const state = new DeploymentStrategiesState();
    const controller = new AppRolloutsController(state, new AppRolloutsHttpAdapter(baseUrl), () => setVersion((v) => v + 1));
    return { state, controller };
  }, [baseUrl]);
}

type Model = ReturnType<typeof useAppRollouts>;

function StartForm({ token, plans, deployRuns, model }: Props & { model: Model }) {
  const [form, setForm] = useState(EMPTY);
  const set = (patch: Partial<typeof EMPTY>) => setForm((f) => ({ ...f, ...patch }));
  const submit = (e: React.FormEvent) => {
    e.preventDefault();
    const { workloadId, targetImage, deployRunId, ...base } = form;
    const input: CreateAppRolloutInput = { ...base, ...(deployRunId ? { deployRunId } : { workloadId, targetImage }) };
    void model.controller.create(token, input);
  };
  const fields = FIELDS.filter(([key]) => !form.deployRunId || (key !== "workloadId" && key !== "targetImage"));
  return (
    <form onSubmit={submit}>
      <Stack gap={UI_SPACE.lg}>
        <SimpleGrid cols={{ base: 1, sm: 2, lg: 3 }} spacing={UI_SPACE.lg}>
          <AppSelect label="Plan" required data={plans.map((p) => ({ value: p.id, label: p.name }))} value={form.planId || null} onChange={(v) => set({ planId: v ?? "" })} />
          <AppSelect label="Deployment run" clearable data={deployRuns.map((o) => ({ value: o.id, label: o.label }))} value={form.deployRunId || null} onChange={(v) => set({ deployRunId: v ?? "" })} />
          {fields.map(([key, label]) => (
            <RefInput key={key} label={label} required value={form[key]} onChange={(e) => set({ [key]: e.currentTarget.value })} />
          ))}
        </SimpleGrid>
        <Group justify="flex-end">
          <AppButton type="submit" loading={model.state.isLoading} disabled={!model.state.appId.trim() || !form.planId}>Start app rollout</AppButton>
        </Group>
      </Stack>
    </form>
  );
}

function Controls({ token, model, rollout }: { token: string; model: Model; rollout: AppRollout }) {
  const [reason, setReason] = useState("");
  const [canary, setCanary] = useState<number | "">("");
  const act = (action: RolloutAction) => void model.controller.act(token, rollout, action, reason.trim());
  return (
    <Stack gap={UI_SPACE.sm}>
      <AppTextInput label="Reason (required to abort or roll back)" maxLength={MAX_REASON_LENGTH} value={reason} onChange={(e) => setReason(e.currentTarget.value)} />
      <Group gap={UI_SPACE.sm} wrap="wrap">
        {(Object.keys(ACTION_STATES) as RolloutAction[]).map((action) => (
          <AppButton key={action} compact intent="secondary" loading={model.state.isLoading}
            disabled={!ACTION_STATES[action].includes(rollout.status) || ((action === "abort" || action === "rollback") && !reason.trim())}
            onClick={() => act(action)}>
            {word(action)}
          </AppButton>
        ))}
      </Group>
      <Group gap={UI_SPACE.sm} align="flex-end" wrap="wrap">
        <AppNumberInput showStepper label="Canary traffic (%)" min={0} max={TOTAL_WEIGHT} allowDecimal={false} value={canary} onChange={(v) => setCanary(typeof v === "number" ? v : "")} />
        <AppButton compact loading={model.state.isLoading} disabled={canary === "" || !canSetTraffic(rollout.status)}
          onClick={() => void model.controller.setTraffic(token, rollout, splitFor(Number(canary)))}>
          Set traffic
        </AppButton>
      </Group>
    </Stack>
  );
}

function Detail({ token, model, detail }: { token: string; model: Model; detail: AppRolloutDetail }) {
  const r = detail.rollout;
  return (
    <Stack gap={UI_SPACE.lg}>
      <Group gap={UI_SPACE.sm} wrap="wrap">
        <Code>{r.id}</Code>
        <Badge size="xs" variant="dot">{word(r.status)}</Badge>
        <Text size="sm">{r.workloadId} in {r.namespace}, canary {r.currentWeightPct}%</Text>
      </Group>
      {r.errorMessage && <NoticeAlert notice={{ ok: false, text: r.errorMessage }} />}
      {detail.destinationsError && (
        <Alert color={THEME_STATUS_COLOR.warn} role="status" icon={<IconAlertTriangle size={16} aria-hidden="true" />}>
          Live traffic split unavailable: {detail.destinationsError}
        </Alert>
      )}
      {detail.destinations.length > 0 && <Text size="sm">Live split: {detail.destinations.map((d) => `${d.subset} ${d.weight}%`).join(", ")}</Text>}
      <Controls key={r.id} token={token} model={model} rollout={r} />
      <Rows head={["Metric", "Measured", "Threshold", "Verdict", "At"]} rightAlign={new Set([1, 2])}
        rows={detail.metrics.map((m) => [m.metricName, m.measuredValue, m.thresholdValue, word(m.verdict), new Date(m.createdAt).toLocaleString()])} />
      <Rows head={["Event", "From", "To", "Weight", "Detail", "Actor", "At"]} rightAlign={new Set([3])}
        rows={detail.events.map((e) => [word(e.type), e.fromStatus ? word(e.fromStatus) : "", word(e.toStatus), `${e.weightPct}%`, e.detail ?? "", e.actorId, new Date(e.occurredAt).toLocaleString()])} />
    </Stack>
  );
}

export function AppRolloutsPanel(props: Props) {
  const model = useAppRollouts(props.baseUrl);
  return (
    <SectionCard title="Application rollouts" subtitle="Canary releases of one application on a mesh cluster." icon={<IconRoute size={14} aria-hidden="true" />}>
      <Stack gap={UI_SPACE.lg}>
        {model.state.notice && <NoticeAlert notice={model.state.notice} onClose={() => model.controller.dismiss()} />}
        <form onSubmit={(e) => { e.preventDefault(); void model.controller.load(props.token); }}>
        <Group gap={UI_SPACE.sm} align="flex-end" wrap="wrap">
          <RefInput required label="Application ID" placeholder="app_..." value={model.state.appId} onChange={(e) => model.controller.chooseApp(e.currentTarget.value)} />
          <AppButton type="submit" compact intent="secondary">Load rollouts</AppButton>
        </Group>
        </form>
        <StartForm {...props} model={model} />
        {model.state.items?.length === 0 && <Alert variant="light" color={THEME_STATUS_COLOR.neutral}>No rollouts for this application.</Alert>}
        {!!model.state.items?.length && (
          <Rows head={["Rollout", "Workload", "Environment", "Status", "Canary", "Actions"]} rightAlign={new Set([4, 5])}
            rows={model.state.items.map((r) => [
              <Code key="id">{r.id}</Code>, r.workloadId, r.environment, word(r.status), `${r.currentWeightPct}%`,
              <AppButton key="open" compact intent="secondary" onClick={() => void model.controller.open(props.token, r.id)}>Inspect</AppButton>
            ])} />
        )}
        {model.state.detail && <Detail token={props.token} model={model} detail={model.state.detail} />}
      </Stack>
    </SectionCard>
  );
}
