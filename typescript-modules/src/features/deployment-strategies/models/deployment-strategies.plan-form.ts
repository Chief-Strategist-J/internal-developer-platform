import type { CreateRolloutPlanInput, StrategyType } from "../adapter/deployment-strategies.adapter";

export const NANOS_PER_SECOND = 1_000_000_000;

export interface PlanFormValues {
  name: string;
  strategyType: StrategyType;
  weightPct: number | "";
  pauseSeconds: number | "";
  metrics: readonly string[];
  failureThreshold: number | "";
  minSamples: number | "";
  replicas: number | "";
}

export const EMPTY_PLAN_FORM: PlanFormValues = {
  name: "", strategyType: "CANARY", weightPct: "", pauseSeconds: "", metrics: [], failureThreshold: "", minSamples: "", replicas: ""
};

export const STRATEGY_TYPE_LABELS: Readonly<Record<StrategyType, string>> = {
  CANARY: "Canary",
  BLUE_GREEN: "Blue-Green",
  PROGRESSIVE_MESH: "Progressive Mesh"
};

export function planFormError(v: PlanFormValues): string {
  if (!v.name.trim()) return "Enter a plan name.";
  if (v.weightPct === "" || v.pauseSeconds === "" || v.failureThreshold === "" || v.minSamples === "" || v.replicas === "") return "Fill in every number.";
  if (v.metrics.length === 0) return "Add at least one metric.";
  return "";
}

export function buildPlanInput(v: PlanFormValues): CreateRolloutPlanInput {
  return {
    name: v.name.trim(),
    strategyType: v.strategyType,
    steps: [{ stepIndex: 0, weightPct: Number(v.weightPct), pauseDuration: Number(v.pauseSeconds) * NANOS_PER_SECOND, metrics: v.metrics }],
    failureThreshold: Number(v.failureThreshold),
    minSamples: Number(v.minSamples),
    replicas: Number(v.replicas)
  };
}
