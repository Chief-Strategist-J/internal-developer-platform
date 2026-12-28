"use client";

/**
 * Routing changes view: diff, status, approve, apply and rollback of network changes.
 */
import { useState } from "react";
import { Alert, Button, Group, Select, Table } from "@mantine/core";
import type { Result } from "../../../shared/client-kernel/index";
import { ROUTING_ENDPOINTS as E } from "../../../shared/constants/routing.constants";
import type { RoutingController } from "../controller/routing.controller";
import { RoutingDetail, useRoutingRead } from "./routing.data.view";

type Change = Readonly<{ id: string; state: string; operation: string; resourceKind: string; environment: string; planHash: string; version: number; failureCode?: string }>;
type Props = Readonly<{ controller: RoutingController; clusterId: string; token: string }>;

const STATES = ["AWAITING_APPROVAL", "APPROVED", "COMMITTING", "AWAITING_SYNC", "VERIFYING", "SUCCEEDED", "FAILED", "PENDING_CONFIRMATION", "EXPIRED", "ROLLED_BACK"];

export function RoutingChanges({ controller, clusterId, token }: Props) {
  const [state, setState] = useState("");
  const { result, reload } = useRoutingRead(() => controller.read(E.networkChanges, {}, token, { cluster: clusterId, state }), `changes:${clusterId}:${state}`);
  const [detail, setDetail] = useState<{ title: string; data: unknown } | null>(null);
  const [error, setError] = useState("");
  const done = (outcome: Result<unknown, Error>) => { setError(outcome.success ? "" : outcome.error.message); reload(); };
  const show = (title: string, path: string, id: string) => void controller.read(path, { id }, token).then((r) => (r.success ? setDetail({ title, data: r.data }) : done(r)));
  const decisions = (c: Change): [string, () => void][] => {
    if (c.state === "AWAITING_APPROVAL") return [["Approve", () => void controller.approve(c.id, c.planHash, c.version, token).then(done)]];
    if (c.state === "APPROVED") return [["Apply", () => void controller.apply(c.id, c.planHash, token).then(done)]];
    if (c.state !== "SUCCEEDED" && c.state !== "FAILED") return [];
    return [["Roll back", () => { if (window.confirm(`Plan a rollback of ${c.id}?`)) void controller.rollback(c.id, token).then(done); }]];
  };
  const actions = (c: Change): [string, () => void][] => [
    ["Details", () => show(c.id, E.networkChangeByID, c.id)],
    ["Diff", () => show("Diff", E.networkChangeDiff, c.id)],
    ["Status", () => show("Status", E.networkChangeStatus, c.id)],
    ...decisions(c)
  ];
  const rows = result?.success ? (result.data as Change[]) : [];
  return (
    <>
      <Group my="sm" align="flex-end">
        <Select label="State" clearable data={STATES} value={state || null} onChange={(next) => setState(next ?? "")} />
        <Button variant="light" onClick={reload}>Refresh</Button>
      </Group>
      {error && <Alert role="alert" color="red">{error}</Alert>}
      {result && !result.success && <Alert role="alert" color="red">{result.error.message}</Alert>}
      <Table aria-label="Network changes">
        <Table.Thead><Table.Tr>{["Resource", "Operation", "Environment", "State", "Actions"].map((h) => <Table.Th key={h}>{h}</Table.Th>)}</Table.Tr></Table.Thead>
        <Table.Tbody>
          {rows.map((c) => (
            <Table.Tr key={c.id}>
              <Table.Td>{c.resourceKind}</Table.Td><Table.Td>{c.operation}</Table.Td><Table.Td>{c.environment}</Table.Td><Table.Td>{c.state} {c.failureCode}</Table.Td>
              <Table.Td><Group gap="xs">{actions(c).map(([label, run]) => <Button key={label} size="xs" variant="light" onClick={run}>{label}</Button>)}</Group></Table.Td>
            </Table.Tr>
          ))}
        </Table.Tbody>
      </Table>
      {detail && <RoutingDetail title={detail.title} data={detail.data} onClose={() => setDetail(null)} />}
    </>
  );
}
