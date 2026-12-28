"use client";

/**
 * Routing resource view: list, create and row actions of one mesh kind.
 */
import { useState } from "react";
import { Alert, Button, Group, Table } from "@mantine/core";
import type { Result } from "../../../shared/client-kernel/index";
import type { RoutingController } from "../controller/routing.controller";
import type { Kind, RoutingRow } from "../models/routing.model";
import { rowActions, type Tools } from "./routing.actions";
import { RoutingDetail, useRoutingRead } from "./routing.data.view";
import { RoutingFormDialog, type FormRequest } from "./routing.form.view";

type Props = Readonly<{ controller: RoutingController; clusterId: string; token: string; kind: Kind }>;

function ResourceRows({ tools, rows }: Readonly<{ tools: Tools; rows: RoutingRow[] }>) {
  return (
    <Table aria-label={tools.kind.label}>
      <Table.Thead><Table.Tr>{["Name", "ID", "Namespace", "Environment", "State", "Actions"].map((h) => <Table.Th key={h}>{h}</Table.Th>)}</Table.Tr></Table.Thead>
      <Table.Tbody>
        {rows.map((row) => (
          <Table.Tr key={row.id}>
            <Table.Td>{row.name}</Table.Td><Table.Td>{row.id}</Table.Td><Table.Td>{row.namespace}</Table.Td><Table.Td>{String(row.environment)}</Table.Td><Table.Td>{row.state}</Table.Td>
            <Table.Td><Group gap="xs">{rowActions(tools, row).map((a) => <Button key={a.label} size="xs" variant="light" onClick={a.run}>{a.label}</Button>)}</Group></Table.Td>
          </Table.Tr>
        ))}
      </Table.Tbody>
    </Table>
  );
}

export function RoutingResources(props: Props) {
  const { controller, clusterId, token, kind } = props;
  const { result, reload } = useRoutingRead(() => controller.read(kind.collection, { clusterId }, token), `${kind.label}:${clusterId}`);
  const [form, setForm] = useState<FormRequest | null>(null);
  const [detail, setDetail] = useState<{ title: string; data: unknown } | null>(null);
  const [notice, setNotice] = useState<{ color: string; text: string } | null>(null);
  const done = (outcome: Result<unknown, Error>) => {
    setNotice(outcome.success ? { color: "green", text: "Change planned. Approve and apply it under Network changes." } : { color: "red", text: outcome.error.message });
    reload();
    return outcome.success ? "" : outcome.error.message;
  };
  const show = (title: string, outcome: Result<unknown, Error>) => (outcome.success ? setDetail({ title, data: outcome.data }) : setNotice({ color: "red", text: outcome.error.message }));
  const create = () => setForm({ title: `New: ${kind.label}`, fields: kind.fields, initial: {}, submit: async (body) => done(await controller.create(kind.collection, { clusterId }, token, body)) });
  return (
    <>
      <Button my="sm" onClick={create}>Create</Button>
      {notice && <Alert role="alert" color={notice.color}>{notice.text}</Alert>}
      {result && !result.success && <Alert role="alert" color="red">{result.error.message}</Alert>}
      <ResourceRows tools={{ ...props, show, open: setForm, done }} rows={result?.success ? (result.data as RoutingRow[]) : []} />
      {form && <RoutingFormDialog request={form} onClose={() => setForm(null)} />}
      {detail && <RoutingDetail title={detail.title} data={detail.data} onClose={() => setDetail(null)} />}
    </>
  );
}
