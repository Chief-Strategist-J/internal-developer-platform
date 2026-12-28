"use client";

import { useCallback, useEffect, useState } from "react";
import { Alert, Table, Text } from "@mantine/core";
import { AppButton } from "../../../shared/ui/action-button";
import { word } from "../../../shared/utils.plain";
import { DeploymentOrchestratorController } from "../controller/deployment-orchestrator.controller";
import { AppDeploymentRow, deploymentNote } from "../models/deployment-orchestrator.app-deployment.model";
import { ORCHESTRATOR_TH_STYLE, OrchestratorSectionCard } from "./orchestrator-panel";
import { AppDeploymentForms } from "./app-deployment-forms";
import { AppDeploymentApprovals } from "./app-deployment-approvals";

const COLUMNS = ["Application", "Environment", "Target", "Image", "Status", "Failure reason"];

export function AppDeploymentsPanel({ controller, token }: Readonly<{ controller: DeploymentOrchestratorController; token: string }>) {
  const [rows, setRows] = useState<AppDeploymentRow[]>([]);
  const [error, setError] = useState("");
  const reload = useCallback(async () => {
    if (!token) return;
    const res = await controller.listAppDeployments(token);
    setError(res.success ? "" : res.error.message);
    if (res.success) setRows(res.data);
  }, [controller, token]);
  useEffect(() => {
    void reload();
  }, [reload]);
  return (
    <>
    <AppDeploymentApprovals controller={controller} token={token} rows={rows} onDecided={() => void reload()} />
    <OrchestratorSectionCard title="Application deployments" count={rows.length} actions={<AppButton intent="secondary" onClick={() => void reload()}>Refresh</AppButton>}>
      {error && <Alert role="alert">{error}</Alert>}
      <AppDeploymentForms controller={controller} token={token} onCreated={() => void reload()} />
      {rows.length === 0 ? (
        <Text size="sm">No application deployments yet.</Text>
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
    </>
  );
}
