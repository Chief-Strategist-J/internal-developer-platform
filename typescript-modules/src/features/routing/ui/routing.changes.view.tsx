"use client";

/**
 * Routing changes view: diff, status, approve, apply and rollback of network changes.
 */
import { useState } from "react";
import { Group, Stack, Table, Text } from "@mantine/core";
import type { Result } from "../../../shared/client-kernel/index";
import { ROUTING_ENDPOINTS as E } from "../../../shared/constants/routing.constants";
import { UI_SPACE } from "../../../shared/theme/theme";
import { AppButton } from "../../../shared/ui/action-button";
import { AppSelect } from "../../../shared/ui/inputs";
import { NoticeAlert } from "../../../shared/ui/problem-alert";
import type { RoutingController } from "../controller/routing.controller";
import { RoutingDetail, useRoutingRead } from "./routing.data.view";

type Change = Readonly<{ id: string; state: string; operation: string; resourceKind: string; environment: string; planHash: string; version: number; failureCode?: string }>;
type ChangeAction = Readonly<{
  label: string;
  run: () => void;
  danger?: boolean;
  confirmTitle?: string;
  confirmMessage?: string;
  confirmLabel?: string;
}>;
type Props = Readonly<{ controller: RoutingController; clusterId: string; token: string }>;

const STATES = ["AWAITING_APPROVAL", "APPROVED", "COMMITTING", "AWAITING_SYNC", "VERIFYING", "SUCCEEDED", "FAILED", "PENDING_CONFIRMATION", "EXPIRED", "ROLLED_BACK"];

export function RoutingChanges({ controller, clusterId, token }: Props) {
  const [state, setState] = useState("");
  const { result, reload } = useRoutingRead(() => controller.read(E.networkChanges, {}, token, { cluster: clusterId, state }), `changes:${clusterId}:${state}`);
  const [detail, setDetail] = useState<{ title: string; data: unknown } | null>(null);
  const [error, setError] = useState("");
  const done = (outcome: Result<unknown, Error>) => { setError(outcome.success ? "" : outcome.error.message); reload(); };
  const show = (title: string, path: string, id: string) => void controller.read(path, { id }, token).then((r) => (r.success ? setDetail({ title, data: r.data }) : done(r)));
  const decisions = (c: Change): ChangeAction[] => {
    if (c.state === "AWAITING_APPROVAL") return [{ label: "Approve", run: () => void controller.approve(c.id, c.planHash, c.version, token).then(done) }];
    if (c.state === "APPROVED") return [{ label: "Apply", run: () => void controller.apply(c.id, c.planHash, token).then(done) }];
    if (c.state !== "SUCCEEDED" && c.state !== "FAILED") return [];
    return [{
      label: "Roll back",
      danger: true,
      confirmTitle: "Roll back network change",
      confirmMessage: `Plan a rollback of ${c.id}?`,
      confirmLabel: "Roll back",
      run: () => void controller.rollback(c.id, token).then(done)
    }];
  };
  const actions = (c: Change): ChangeAction[] => [
    { label: "Details", run: () => show(c.id, E.networkChangeByID, c.id) },
    { label: "Diff", run: () => show("Diff", E.networkChangeDiff, c.id) },
    { label: "Status", run: () => show("Status", E.networkChangeStatus, c.id) },
    ...decisions(c)
  ];
  const rows = result?.success ? (result.data as Change[]) : [];
  return (
    <Stack gap={UI_SPACE.lg}>
      <Group gap={UI_SPACE.sm} align="flex-end" wrap="wrap">
        <AppSelect label="State" clearable data={STATES} value={state || null} onChange={(next) => setState(next ?? "")} />
        <AppButton intent="secondary" onClick={reload}>Refresh</AppButton>
      </Group>
      {error && <NoticeAlert notice={{ ok: false, text: error }} />}
      {result && !result.success && <NoticeAlert notice={{ ok: false, text: result.error.message }} />}
      {rows.length > 0 ? (
        <Table.ScrollContainer minWidth={680}>
          <Table aria-label="Network changes">
            <Table.Thead>
              <Table.Tr>
                <Table.Th>Resource</Table.Th>
                <Table.Th>Operation</Table.Th>
                <Table.Th>Environment</Table.Th>
                <Table.Th>State</Table.Th>
                <Table.Th ta="right">Actions</Table.Th>
              </Table.Tr>
            </Table.Thead>
            <Table.Tbody>
              {rows.map((c) => (
                <Table.Tr key={c.id}>
                  <Table.Td>{c.resourceKind}</Table.Td>
                  <Table.Td>{c.operation}</Table.Td>
                  <Table.Td>{c.environment}</Table.Td>
                  <Table.Td>{c.state} {c.failureCode}</Table.Td>
                  <Table.Td ta="right">
                    <Group gap={UI_SPACE.sm} justify="flex-end" wrap="wrap">
                      {actions(c).map((a) => (
                        <AppButton
                          key={a.label}
                          compact
                          intent={a.danger ? "danger" : "subtle"}
                          confirmTitle={a.confirmTitle}
                          confirmMessage={a.confirmMessage}
                          confirmLabel={a.confirmLabel}
                          onClick={a.run}
                        >
                          {a.label}
                        </AppButton>
                      ))}
                    </Group>
                  </Table.Td>
                </Table.Tr>
              ))}
            </Table.Tbody>
          </Table>
        </Table.ScrollContainer>
      ) : (
        result?.success && <Text size="sm" c="dimmed">No network changes found for this cluster.</Text>
      )}
      {detail && <RoutingDetail title={detail.title} data={detail.data} onClose={() => setDetail(null)} />}
    </Stack>
  );
}
