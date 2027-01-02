"use client";

import { useCallback, useEffect, useState } from "react";
import { Group, Table, Text } from "@mantine/core";
import { UI_SPACE } from "../../../shared/theme/theme";
import { AppButton } from "../../../shared/ui/action-button";
import { AppTextInput } from "../../../shared/ui/inputs";
import { PersonName, usePeople } from "../../../shared/ui/people";
import { NoticeAlert } from "../../../shared/ui/problem-alert";
import { DeploymentOrchestratorController } from "../controller/deployment-orchestrator.controller";
import { AppDeploymentRow, AppDeploymentWire } from "../models/deployment-orchestrator.app-deployment.model";
import { ORCHESTRATOR_TH_STYLE, OrchestratorSectionCard } from "./orchestrator-panel";

const COLUMNS = ["Application", "Environment", "Image", "Requested by", "Reason for rejection", "Decision"];

export function AppDeploymentApprovals({ controller, token, rows, onDecided }: Readonly<{ controller: DeploymentOrchestratorController; token: string; rows: AppDeploymentRow[]; onDecided: () => void }>) {
  const [pending, setPending] = useState<AppDeploymentWire[]>([]);
  const [reasons, setReasons] = useState<Record<string, string>>({});
  const [error, setError] = useState("");
  const [deciding, setDeciding] = useState("");
  const people = usePeople(token);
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
    setDeciding(dep.id);
    const res = await controller.decideApproval(dep, reason, token);
    setError(res.success ? "" : res.error.message);
    await reload();
    setDeciding("");
    onDecided();
  };
  return (
    <OrchestratorSectionCard title="Pending approvals" count={pending.length} actions={<AppButton compact intent="secondary" onClick={() => void reload()}>Refresh</AppButton>}>
      {error && <NoticeAlert notice={{ ok: false, text: error }} onClose={() => setError("")} />}
      {pending.length === 0 ? (
        <Text size="sm" c="dimmed">No deployments are waiting for approval.</Text>
      ) : (
        <Table.ScrollContainer minWidth={640}>
          <Table>
            <Table.Thead>
              <Table.Tr>
                {COLUMNS.map((name) => (
                  <Table.Th key={name} ta={name === "Decision" ? "right" : undefined} style={ORCHESTRATOR_TH_STYLE}>
                    {name}
                  </Table.Th>
                ))}
              </Table.Tr>
            </Table.Thead>
            <Table.Tbody>
              {pending.map((dep) => (
                <Table.Tr key={dep.id}>
                  <Table.Td>{rows.find((row) => row.id === dep.id)?.appName ?? dep.appId}</Table.Td>
                  <Table.Td>{dep.environment}</Table.Td>
                  <Table.Td>{dep.image.repository}</Table.Td>
                  <Table.Td>{dep.requestedBy?.id && <PersonName people={people} subject={dep.requestedBy.id} token={token} />}</Table.Td>
                  <Table.Td>
                    <AppTextInput aria-label={`Reason for rejecting ${dep.id}`} value={reasons[dep.id] ?? ""} onChange={(event) => setReasons({ ...reasons, [dep.id]: event.currentTarget.value })} />
                  </Table.Td>
                  <Table.Td ta="right">
                    <Group gap={UI_SPACE.sm} justify="flex-end" wrap="wrap">
                      <AppButton compact intent="primary" loading={deciding === dep.id} disabled={Boolean(deciding)} onClick={() => void decide(dep, null)}>Approve</AppButton>
                      <AppButton compact intent="secondary" disabled={Boolean(deciding) || !reasons[dep.id]?.trim()} onClick={() => void decide(dep, reasons[dep.id] ?? "")}>Reject</AppButton>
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
