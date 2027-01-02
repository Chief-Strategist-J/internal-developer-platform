"use client";

/**
 * Routing resource view: list, create and row actions of one mesh kind.
 */
import { useState } from "react";
import { Group, Stack, Table, Text } from "@mantine/core";
import type { Result } from "../../../shared/client-kernel/index";
import { UI_SPACE } from "../../../shared/theme/theme";
import { AppButton } from "../../../shared/ui/action-button";
import { NoticeAlert } from "../../../shared/ui/problem-alert";
import type { RoutingController } from "../controller/routing.controller";
import type { Kind, RoutingRow } from "../models/routing.model";
import { rowActions, type Tools } from "./routing.actions";
import { RoutingDetail, useRoutingRead } from "./routing.data.view";
import { RoutingFormDialog, type FormRequest } from "./routing.form.view";

type Props = Readonly<{ controller: RoutingController; clusterId: string; token: string; kind: Kind }>;

function ResourceRows({ tools, rows, loaded }: Readonly<{ tools: Tools; rows: RoutingRow[]; loaded: boolean }>) {
  if (rows.length === 0) {
    return loaded ? <Text size="sm" c="dimmed">No {tools.kind.label.toLowerCase()} found in this cluster.</Text> : null;
  }
  return (
    <Table.ScrollContainer minWidth={680}>
      <Table aria-label={tools.kind.label}>
        <Table.Thead>
          <Table.Tr>
            <Table.Th>Name</Table.Th>
            <Table.Th>ID</Table.Th>
            <Table.Th>Namespace</Table.Th>
            <Table.Th>Environment</Table.Th>
            <Table.Th>State</Table.Th>
            <Table.Th ta="right">Actions</Table.Th>
          </Table.Tr>
        </Table.Thead>
        <Table.Tbody>
          {rows.map((row) => (
            <Table.Tr key={row.id}>
              <Table.Td>{row.name}</Table.Td>
              <Table.Td>{row.id}</Table.Td>
              <Table.Td>{row.namespace}</Table.Td>
              <Table.Td>{String(row.environment)}</Table.Td>
              <Table.Td>{row.state}</Table.Td>
              <Table.Td ta="right">
                <Group gap={UI_SPACE.sm} justify="flex-end" wrap="wrap">
                  {rowActions(tools, row).map((a) => (
                    <AppButton key={a.label} compact intent={a.confirm ? "danger" : "subtle"} confirmMessage={a.confirm} onClick={a.run}>{a.label}</AppButton>
                  ))}
                </Group>
              </Table.Td>
            </Table.Tr>
          ))}
        </Table.Tbody>
      </Table>
    </Table.ScrollContainer>
  );
}

export function RoutingResources(props: Props) {
  const { controller, clusterId, token, kind } = props;
  const { result, reload } = useRoutingRead(() => controller.read(kind.collection, { clusterId }, token), `${kind.label}:${clusterId}`);
  const [form, setForm] = useState<FormRequest | null>(null);
  const [detail, setDetail] = useState<{ title: string; data: unknown } | null>(null);
  const [notice, setNotice] = useState<{ ok: boolean; text: string } | null>(null);
  const done = (outcome: Result<unknown, Error>) => {
    setNotice(outcome.success ? { ok: true, text: "Change planned. Approve and apply it under Network changes." } : { ok: false, text: outcome.error.message });
    reload();
    return outcome.success ? "" : outcome.error.message;
  };
  const show = (title: string, outcome: Result<unknown, Error>) => (outcome.success ? setDetail({ title, data: outcome.data }) : setNotice({ ok: false, text: outcome.error.message }));
  const create = () => setForm({ title: `New: ${kind.label}`, fields: kind.fields, initial: {}, submit: async (body) => done(await controller.create(kind.collection, { clusterId }, token, body)) });
  return (
    <Stack gap={UI_SPACE.lg}>
      <Group justify="flex-start" wrap="wrap" gap={UI_SPACE.sm}>
        <AppButton onClick={create}>Create</AppButton>
      </Group>
      {notice && <NoticeAlert notice={notice} onClose={() => setNotice(null)} />}
      {result && !result.success && <NoticeAlert notice={{ ok: false, text: result.error.message }} />}
      <ResourceRows tools={{ ...props, show, open: setForm, done }} rows={result?.success ? (result.data as RoutingRow[]) : []} loaded={Boolean(result?.success)} />
      {form && <RoutingFormDialog request={form} onClose={() => { setForm(null); setNotice((old) => (old?.ok ? old : null)); }} />}
      {detail && <RoutingDetail title={detail.title} data={detail.data} onClose={() => setDetail(null)} />}
    </Stack>
  );
}
