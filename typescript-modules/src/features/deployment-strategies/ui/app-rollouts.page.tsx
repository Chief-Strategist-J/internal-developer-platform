"use client";

/**
 * Application rollouts as its own page: loads the plans the rollout form chooses from.
 */
import { useEffect, useState } from "react";
import { Stack } from "@mantine/core";
import { UI_SPACE } from "../../../shared/theme/theme";
import { NoticeAlert } from "../../../shared/ui/problem-alert";
import { DeploymentStrategiesHttpAdapter, type RolloutPlanModel } from "../adapter/deployment-strategies.adapter";
import type { DeployRunOption } from "../models/deployment-strategies.run-option";
import { AppRolloutsPanel } from "./app-rollouts-panel";

type Props = Readonly<{ token: string; baseUrl: string; deployRuns: readonly DeployRunOption[] }>;

export function AppRolloutsPage({ token, baseUrl, deployRuns }: Props) {
  const [plans, setPlans] = useState<readonly RolloutPlanModel[]>([]);
  const [problem, setProblem] = useState("");
  useEffect(() => {
    if (!token) return;
    void new DeploymentStrategiesHttpAdapter(baseUrl).listPlans(token).then((res) => {
      if (res.success) setPlans(res.data);
      setProblem(res.success ? "" : res.error.message);
    });
  }, [token, baseUrl]);
  return (
    <Stack gap={UI_SPACE.lg} w="100%">
      {problem && <NoticeAlert notice={{ ok: false, text: problem }} onClose={() => setProblem("")} />}
      <AppRolloutsPanel token={token} baseUrl={baseUrl} plans={plans} deployRuns={deployRuns} />
    </Stack>
  );
}
