"use client";

import React, { useCallback, useEffect, useMemo, useState } from "react";
import { Alert, Group, Modal, Stack } from "@mantine/core";
import { IconAlertTriangle } from "@tabler/icons-react";
import { DEPLOYMENT_CREATE_LABELS, DEPLOYMENT_HINTS } from "../features/deployment-orchestrator/models/deployment-orchestrator.descriptions";
import type { StrategySelection } from "../features/deployment-orchestrator/models/deployment-orchestrator.model";
import {
  DeploymentStrategiesHttpAdapter, EMPTY_PLAN_FORM, PlanFormFields, STRATEGY_CREATE_LABELS, STRATEGY_TYPE_LABELS, buildPlanInput, planFormError,
  type PlanFormValues, type RolloutPlanModel
} from "../features/deployment-strategies/index";
import { THEME_STATUS_COLOR, UI_SPACE } from "../shared/theme/theme";
import { AppButton } from "../shared/ui/action-button";
import { LabelWithHint } from "../shared/ui/info-hint";
import { AppSelect } from "../shared/ui/inputs";
import { CREATE_OPTION_VALUE, withCreateOption } from "../shared/utils.create";

export function StrategyPicker({ token, baseUrl, value, onChange }: { token: string; baseUrl: string; value: StrategySelection; onChange: (next: StrategySelection) => void }) {
  const api = useMemo(() => new DeploymentStrategiesHttpAdapter(baseUrl), [baseUrl]);
  const [plans, setPlans] = useState<readonly RolloutPlanModel[]>([]);
  const [creating, setCreating] = useState(false);
  const [form, setForm] = useState<PlanFormValues>(EMPTY_PLAN_FORM);
  const [error, setError] = useState("");
  const [busy, setBusy] = useState(false);

  const load = useCallback(async () => {
    if (!token) return;
    const res = await api.listPlans(token);
    if (res.success) setPlans(res.data);
  }, [api, token]);

  useEffect(() => {
    void load();
  }, [load]);

  const close = () => {
    setCreating(false);
    setForm(EMPTY_PLAN_FORM);
    setError("");
  };

  const create = async (e: React.FormEvent) => {
    e.preventDefault();
    const problem = planFormError(form);
    if (problem) {
      setError(problem);
      return;
    }
    setBusy(true);
    const res = await api.createPlan(token, buildPlanInput(form));
    setBusy(false);
    if (!res.success) {
      setError(res.error.message);
      return;
    }
    await load();
    onChange({ id: res.data.id, ...(res.data.replicas !== undefined ? { replicas: res.data.replicas } : {}) });
    close();
  };

  return (
    <>
      <AppSelect
        searchable
        clearable
        label={<LabelWithHint label="Strategy plan" hint={DEPLOYMENT_HINTS.strategy} />}
        description="How this release is rolled out. Without a plan the platform default is used."
        emptyMessage="No plans yet"
        data={withCreateOption(plans.map((p) => ({ value: p.id, label: `${p.name} (${STRATEGY_TYPE_LABELS[p.strategyType]})` })), DEPLOYMENT_CREATE_LABELS.strategy)}
        value={value.id || null}
        onChange={(v) => {
          if (v === CREATE_OPTION_VALUE) {
            setCreating(true);
            return;
          }
          const plan = plans.find((p) => p.id === v);
          onChange({ id: v ?? "", ...(plan?.replicas !== undefined ? { replicas: plan.replicas } : {}) });
        }}
      />
      <Modal opened={creating} onClose={close} title={STRATEGY_CREATE_LABELS.planTitle} centered size="lg" trapFocus closeOnEscape>
        <form onSubmit={(e) => void create(e)} noValidate>
          <Stack gap={UI_SPACE.lg}>
            <PlanFormFields values={form} onChange={(patch) => setForm((f) => ({ ...f, ...patch }))} />
            {error && <Alert color={THEME_STATUS_COLOR.danger} icon={<IconAlertTriangle size={16} aria-hidden="true" />} role="alert">{error}</Alert>}
            <Group justify="flex-end" gap={UI_SPACE.sm} pt={UI_SPACE.sm} style={{ borderTop: "1px solid var(--border-subtle)" }}>
              <AppButton intent="secondary" onClick={close}>Cancel</AppButton>
              <AppButton type="submit" loading={busy}>Create plan</AppButton>
            </Group>
          </Stack>
        </form>
      </Modal>
    </>
  );
}
