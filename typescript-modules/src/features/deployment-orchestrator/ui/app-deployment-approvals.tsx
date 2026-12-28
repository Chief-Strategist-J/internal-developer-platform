"use client";

import { useCallback, useEffect, useState } from "react";
import { Alert, Group, Table, Text, TextInput } from "@mantine/core";
import { AppButton } from "../../../shared/ui/action-button";
import { DeploymentOrchestratorController } from "../controller/deployment-orchestrator.controller";
import { AppDeploymentRow, AppDeploymentWire } from "../models/deployment-orchestrator.app-deployment.model";
import { ORCHESTRATOR_TH_STYLE, OrchestratorSectionCard } from "./orchestrator-panel";

const COLUMNS = ["Application", "Environment", "Image", "Requested by", "Reason for rejection", "Decision"];

export function AppDeploymentApprovals({ controller, token, rows, onDecided }: Readonly<{ controller: DeploymentOrchestratorController; token: string; rows: AppDeploymentRow[]; onDecided: () => void }>) {
  const [pending, setPending] = useState<AppDeploymentWire[]>([]);
  const [reasons, setReasons] = useState<Record<string, string>>({});
  const [error, setError] = useState("");
  const reload = useCallback(async () => {
    if (!token) return;
    const res = await controller.listApprovals(token);
    if (res.success) setPending(res.data);
    else setError(res.error.message);
  }, [controller, token]);
  useEffect(() => {
    void reload();
  }, [reload, rows]);
  const decide = async (dep: AppDeploymentWire, reason: string | null) => {
    const res = await controller.decideApproval(dep, reason, token);
    setError(res.success ? "" : res.error.message);
    await reload();
    onDecided();
  };
  return (
    <OrchestratorSectionCard title="Pending approvals" count={pending.length} actions={<AppButton intent="secondary" onClick={() => void reload()}>Refresh</AppButton>}>
      {error && <Alert role="alert">{error}</Alert>}
      {pending.length === 0 ? (
        <Text size="sm">No deployments are waiting for approval.</Text>
      ) : (
        <Table.ScrollContainer minWidth={640}>
          <Table>
            <Table.Thead>
              <Table.Tr>{COLUMNS.map((name) => <Table.Th key={name} style={ORCHESTRATOR_TH_STYLE}>{name}</Table.Th>)}</Table.Tr>
            </Table.Thead>
            <Table.Tbody>
              {pending.map((dep) => (
                <Table.Tr key={dep.id}>
                  <Table.Td>{rows.find((row) => row.id === dep.id)?.appName ?? dep.appId}</Table.Td>
                  <Table.Td>{dep.environment}</Table.Td>
                  <Table.Td>{dep.image.repository}</Table.Td>
                  <Table.Td>{dep.requestedBy?.id}</Table.Td>
                  <Table.Td>
                    <TextInput aria-label={`Reason for rejecting ${dep.id}`} value={reasons[dep.id] ?? ""} onChange={(event) => setReasons({ ...reasons, [dep.id]: event.currentTarget.value })} />
                  </Table.Td>
                  <Table.Td>
                    <Group gap="xs" wrap="nowrap">
                      <AppButton intent="primary" onClick={() => void decide(dep, null)}>Approve</AppButton>
                      <AppButton intent="secondary" disabled={!reasons[dep.id]?.trim()} onClick={() => void decide(dep, reasons[dep.id] ?? "")}>Reject</AppButton>
                    </Group>
                  </Table.Td>
                </Table.Tr>
              ))}
            </Table.Tbody>
          </Table>
        </Table.ScrollContainer>
      )}
    </OrchestratorSectionCard>
  );
}
