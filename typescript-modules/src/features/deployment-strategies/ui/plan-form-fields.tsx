"use client";

import React from "react";
import { SimpleGrid } from "@mantine/core";
import { LabelWithHint } from "../../../shared/ui/info-hint";
import { AppNumberInput, AppSelect, AppTagsInput, AppTextInput } from "../../../shared/ui/inputs";
import { STRATEGY_HINTS } from "../models/deployment-strategies.descriptions";
import { STRATEGY_TYPE_LABELS, type PlanFormValues } from "../models/deployment-strategies.plan-form";
import type { StrategyType } from "../adapter/deployment-strategies.adapter";

/** Fields of the rollout plan form, shared by the page form and the create dialog. */
export function PlanFormFields({ values, onChange }: { values: PlanFormValues; onChange: (patch: Partial<PlanFormValues>) => void }) {
  const num = (v: string | number): number | "" => (v === "" ? "" : Number(v));
  return (
    <SimpleGrid cols={{ base: 1, sm: 2 }} spacing={8} verticalSpacing={8}>
      <AppTextInput clearable required label={<LabelWithHint label="Plan name" hint={STRATEGY_HINTS.planName} />} description="Unique name identifying this reusable rollout strategy" value={values.name} onChange={(e) => onChange({ name: e.currentTarget.value })} />
      <AppSelect
        searchable
        label={<LabelWithHint label="Strategy type" hint={STRATEGY_HINTS.strategyType} />}
        description="Traffic shifting pattern used during release promotion"
        value={values.strategyType}
        onChange={(v) => onChange({ strategyType: (v as StrategyType) || "CANARY" })}
        allowDeselect={false}
        data={(Object.keys(STRATEGY_TYPE_LABELS) as StrategyType[]).map((value) => ({ value, label: STRATEGY_TYPE_LABELS[value] }))}
      />
      <AppNumberInput required showStepper label={<LabelWithHint label="Initial traffic weight (%)" hint={STRATEGY_HINTS.weight} />} description="Percentage of requests routed to the new revision first" min={1} max={100} value={values.weightPct} onChange={(v) => onChange({ weightPct: num(v) })} />
      <AppNumberInput required showStepper label={<LabelWithHint label="Pause between steps (seconds)" hint={STRATEGY_HINTS.pause} />} description="How long the release watches the metrics before the next step" min={1} value={values.pauseSeconds} onChange={(v) => onChange({ pauseSeconds: num(v) })} />
      <AppTagsInput required label={<LabelWithHint label="Metrics" hint={STRATEGY_HINTS.metrics} />} description="Measurements compared between the old and the new version" value={[...values.metrics]} onChange={(metrics) => onChange({ metrics })} />
      <AppNumberInput required showStepper label={<LabelWithHint label="Failure threshold" hint={STRATEGY_HINTS.failureThreshold} />} description="Maximum error ratio before automatic rollback triggers" min={0} max={1} step={0.01} decimalScale={2} value={values.failureThreshold} onChange={(v) => onChange({ failureThreshold: num(v) })} />
      <AppNumberInput required showStepper label={<LabelWithHint label="Minimum samples" hint={STRATEGY_HINTS.minSamples} />} description="Minimum telemetry requests required before evaluating a step" min={1} value={values.minSamples} onChange={(v) => onChange({ minSamples: num(v) })} />
      <AppNumberInput required showStepper label={<LabelWithHint label="Replicas" hint={STRATEGY_HINTS.replicas} />} description="Copies of the service that run while using this plan" min={1} allowDecimal={false} value={values.replicas} onChange={(v) => onChange({ replicas: num(v) })} />
    </SimpleGrid>
  );
}
