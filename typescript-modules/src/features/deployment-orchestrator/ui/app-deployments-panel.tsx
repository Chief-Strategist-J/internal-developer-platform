"use client";

import { useCallback, useEffect, useState } from "react";
import { Stack, Table, Text } from "@mantine/core";
import { UI_SPACE } from "../../../shared/theme/theme";
import { AppButton } from "../../../shared/ui/action-button";
import { NoticeAlert } from "../../../shared/ui/problem-alert";
import { word } from "../../../shared/utils.plain";
import { DeploymentOrchestratorController } from "../controller/deployment-orchestrator.controller";
import { AppDeploymentRow, deploymentNote } from "../models/deployment-orchestrator.app-deployment.model";
import { ORCHESTRATOR_TH_STYLE, OrchestratorSectionCard } from "./orchestrator-panel";
import { AppDeploymentForms } from "./app-deployment-forms";
import { DEPLOYMENT_TABS } from "../models/deployment-orchestrator.descriptions";
import { AppDeploymentApprovals } from "./app-deployment-approvals";
import { DecisionRecordsPanel } from "./decision-records-panel";

const COLUMNS = ["Application", "Environment", "Target", "Image", "Status", "Failure reason"];

export function AppDeploymentsPanel({ controller, token, environmentNames }: Readonly<{ controller: DeploymentOrchestratorController; token: string; environmentNames: readonly { value: string; label: string }[] }>) {
  const [rows, setRows] = useState<AppDeploymentRow[]>([]);
  const [error, setError] = useState("");
  const [loaded, setLoaded] = useState(false);
  const reload = useCallback(async () => {
    if (!token) return;
    const res = await controller.listAppDeployments(token);
    setError(res.success ? "" : res.error.message);
    if (res.success) setRows(res.data);
    setLoaded(true);
  }, [controller, token]);
  useEffect(() => {
    void reload();
  }, [reload]);
  return (
    <Stack gap={UI_SPACE.lg} w="100%">
      {loaded && <AppDeploymentApprovals controller={controller} token={token} rows={rows} onDecided={() => void reload()} />}
      {controller.decisions && <DecisionRecordsPanel api={controller.decisions} token={token} />}
      <OrchestratorSectionCard title="Application deployments" count={rows.length} actions={<AppButton compact intent="secondary" onClick={() => void reload()}>Refresh</AppButton>}>
        {error && <NoticeAlert notice={{ ok: false, text: error }} onClose={() => setError("")} />}
        <Text size="sm" c="dimmed">Register an application, choose where it runs (Kubernetes or Docker), then deploy an image that is already built. To build from your code, use {DEPLOYMENT_TABS.fromCode}.</Text>
        <AppDeploymentForms controller={controller} token={token} environmentNames={environmentNames} onCreated={() => void reload()} />
        {rows.length === 0 ? (
          <Text size="sm" c="dimmed">No application deployments yet.</Text>
        ) : (
          <Table.ScrollContainer minWidth={640}>
            <Table>
              <Table.Thead>
                <Table.Tr>{COLUMNS.map((name) => <Table.Th key={name} style={ORCHESTRATOR_TH_STYLE}>{name}</Table.Th>)}</Table.Tr>
              </Table.Thead>
              <Table.Tbody>
                {rows.map((row) => (
                  <Table.Tr key={row.id}>
                    <Table.Td>{row.appName}</Table.Td>
                    <Table.Td>{row.environment}</Table.Td>
                    <Table.Td>{word(row.target.type)}</Table.Td>
                    <Table.Td>{row.image.repository}</Table.Td>
                    <Table.Td>{word(row.status)}</Table.Td>
                    <Table.Td>{deploymentNote(row)}</Table.Td>
                  </Table.Tr>
                ))}
              </Table.Tbody>
            </Table>
          </Table.ScrollContainer>
        )}
      </OrchestratorSectionCard>
    </Stack>
  );
}
