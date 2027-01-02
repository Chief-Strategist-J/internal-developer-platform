/**
 * Blueprint: pick an operation from the monitoring catalog, fill its params, run it and show the answer.
 * Invariants: everything listed comes from the catalog; anything that is not a GET asks for confirmation.
 */
"use client";

import { useCallback, useEffect, useState } from "react";
import { Badge, Card, Code, Group, Pagination, ScrollArea, Stack, Table, Text, Title } from "@mantine/core";
import { AppButton } from "../../../shared/ui/action-button";
import { AppSelect, AppTextInput } from "../../../shared/ui/inputs";
import { ProblemAlert } from "../../../shared/ui/problem-alert";
import { UI_SPACE } from "../../../shared/theme/theme";
import { cell } from "../../../shared/utils.live";
import { label } from "../../../shared/utils.plain";
import type { ProblemDetails } from "../../../shared/errors/problem";
import { getCatalog, MonitoringError, problemOf, runOperation } from "../adapter/monitoring.adapter";
import { PAGE_SIZE } from "../models/log-explorer.model";
import { fieldsOf, filterOperations, groupsOf, tableOf, type Operation } from "../models/monitoring.model";
import { TableSkeleton } from "../../../shared/ui/shimmer";

type Props = Readonly<{ token: string; baseUrl: string; onConnect?: () => void }>;

function Result({ body }: Readonly<{ body: unknown }>) {
  const [page, setPage] = useState(1);
  const table = tableOf(body);
  if (!table) {
    return (
      <ScrollArea.Autosize mah={480}>
        <Code block>{typeof body === "string" ? body : JSON.stringify(body, null, 2)}</Code>
      </ScrollArea.Autosize>
    );
  }
  return (
    <Stack gap={UI_SPACE.sm}>
      <Table.ScrollContainer minWidth={table.columns.length * 120}>
        <Table>
          <Table.Thead><Table.Tr>{table.columns.map((c) => <Table.Th key={c}>{label(c)}</Table.Th>)}</Table.Tr></Table.Thead>
          <Table.Tbody>
            {table.rows.slice((page - 1) * PAGE_SIZE, page * PAGE_SIZE).map((row, i) => (
              <Table.Tr key={i}>{table.columns.map((c) => <Table.Td key={c} style={{ overflowWrap: "anywhere" }}>{cell(row[c], c)}</Table.Td>)}</Table.Tr>
            ))}
          </Table.Tbody>
        </Table>
      </Table.ScrollContainer>
      <Group justify="space-between">
        <Text size="xs" c="dimmed">{table.rows.length} rows</Text>
        <Pagination total={Math.ceil(table.rows.length / PAGE_SIZE)} value={page} onChange={setPage} />
      </Group>
    </Stack>
  );
}

function NotConfigured({ source, onConnect }: Readonly<{ source: string; onConnect?: () => void }>) {
  return (
    <Group gap={UI_SPACE.sm}>
      <Text size="sm">
        {onConnect
          ? `Not configured: add the connection for ${source} in Connectors.`
          : `Not configured: add the connection for ${source} on the Connectors page.`}
      </Text>
      {onConnect && <AppButton compact intent="secondary" onClick={onConnect}>Open Connectors</AppButton>}
    </Group>
  );
}

function Runner({ op, token, baseUrl, onConnect }: Props & Readonly<{ op: Operation }>) {
  const [values, setValues] = useState<Record<string, string>>({});
  const [answer, setAnswer] = useState<{ body: unknown; run: number }>();
  const [error, setError] = useState<ProblemDetails>();
  const [unconfigured, setUnconfigured] = useState(!op.configured);
  const [busy, setBusy] = useState(false);
  const fields = fieldsOf(op);
  const ready = fields.every((f) => !f.required || values[f.name]);
  const reads = op.method.toUpperCase() === "GET";

  const run = async () => {
    setBusy(true);
    setError(undefined);
    try {
      const body = await runOperation(baseUrl, token, op, values);
      setAnswer((last) => ({ body, run: (last?.run ?? 0) + 1 }));
      setUnconfigured(false);
    } catch (e) {
      setAnswer(undefined);
      if (e instanceof MonitoringError && e.notConfigured) setUnconfigured(true);
      else setError(problemOf(e));
    }
    setBusy(false);
  };

  return (
    <Stack gap={UI_SPACE.lg}>
      <Stack gap={0}>
        <Title order={4}>{op.title}</Title>
        <Text size="xs" c="dimmed" ff="monospace" style={{ overflowWrap: "anywhere" }}>{op.method} {op.path}</Text>
      </Stack>
      {unconfigured ? (
        <NotConfigured source={op.source} onConnect={onConnect} />
      ) : (
        <form onSubmit={(e) => { e.preventDefault(); if (reads && ready) void run(); }}>
          <Stack gap={UI_SPACE.sm}>
            {fields.map((f) => (
              <AppTextInput key={f.name} label={f.name} required={f.required} value={values[f.name] ?? ""}
                onChange={(e) => { const next = e.currentTarget.value; setValues((v) => ({ ...v, [f.name]: next })); }} />
            ))}
            <Group>
              {reads
                ? <AppButton compact type="submit" loading={busy} disabled={!ready}>Run</AppButton>
                : <AppButton compact loading={busy} disabled={!ready} confirmMessage={`${op.title} changes data in ${op.source}.`} confirmLabel="Run" onClick={() => void run()}>Run</AppButton>}
            </Group>
          </Stack>
        </form>
      )}
      {error && <ProblemAlert problem={error} />}
      {answer && <Result key={answer.run} body={answer.body} />}
    </Stack>
  );
}

export function ExploreView({ token, baseUrl, onConnect }: Props) {
  const [ops, setOps] = useState<Operation[]>();
  const [error, setError] = useState<ProblemDetails>();
  const [search, setSearch] = useState("");
  const [source, setSource] = useState("");
  const [picked, setPicked] = useState("");

  const load = useCallback(async () => {
    try {
      setOps(await getCatalog(baseUrl, token));
      setError(undefined);
    } catch (e) {
      setError(problemOf(e));
    }
  }, [baseUrl, token]);
  useEffect(() => { void load(); }, [load]);

  if (error) return <ProblemAlert problem={error} actions={<AppButton compact intent="secondary" onClick={() => void load()}>Retry</AppButton>} />;
  if (!ops) return <TableSkeleton rows={3} columns={3} />;
  const shown = filterOperations(ops, search, source);
  const op = ops.find((o) => o.id === picked);
  return (
    <Group align="flex-start" gap={UI_SPACE.lg} wrap="wrap">
      <Card withBorder w={{ base: "100%", md: 320 }}>
        <Stack gap={UI_SPACE.sm}>
          <AppTextInput isSearch clearable aria-label="Search operations" placeholder={`Search ${ops.length} operations`} value={search} onChange={(e) => setSearch(e.currentTarget.value)} />
          <AppSelect aria-label="Source" placeholder="All sources" clearable data={[...new Set(ops.map((o) => o.source))].sort()} value={source || null} onChange={(v) => setSource(v ?? "")} />
          <ScrollArea.Autosize mah={480}>
            <Stack gap={UI_SPACE.sm}>
              {shown.length === 0 && <Text size="sm" c="dimmed">No operations match.</Text>}
              {groupsOf(shown).map(({ group, ops: inGroup }) => (
                <Stack key={group} gap={UI_SPACE.sm}>
                  <Text size="xs" fw={600} c="dimmed" tt="uppercase">{group}</Text>
                  {inGroup.map((o) => (
                    <Group key={o.id} gap={UI_SPACE.sm} wrap="nowrap">
                      <AppButton compact fullWidth justify="flex-start" intent={o.id === picked ? "primary" : "secondary"} aria-pressed={o.id === picked} onClick={() => setPicked(o.id)}>{o.title}</AppButton>
                      {!o.configured && <Badge size="xs" variant="light" color="gray">off</Badge>}
                    </Group>
                  ))}
                </Stack>
              ))}
            </Stack>
          </ScrollArea.Autosize>
        </Stack>
      </Card>
      <Card withBorder style={{ flex: 1, minWidth: 320 }}>
        {op ? <Runner key={op.id} op={op} token={token} baseUrl={baseUrl} onConnect={onConnect} /> : <Text size="sm" c="dimmed">Pick an operation.</Text>}
      </Card>
    </Group>
  );
}
