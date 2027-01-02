"use client";

/**
 * Mesh data view: loads one read and shows every field and list of the answer.
 */
import { useEffect, useState } from "react";
import { Alert, Paper, SimpleGrid, Stack, Table, Text } from "@mantine/core";
import { IconAlertTriangle } from "@tabler/icons-react";
import type { Result } from "../../../shared/client-kernel/index";
import { THEME_STATUS_COLOR, UI_SPACE } from "../../../shared/theme/theme";
import { NoticeAlert } from "../../../shared/ui/problem-alert";
import { TableSkeleton } from "../../../shared/ui/shimmer";
import { cell, sections, telemetryGap, type MeshRow } from "../models/mesh.model";

export type MeshLoader = () => Promise<Result<unknown, Error>>;

export function useMeshRead(load: MeshLoader, key: string) {
  const [stored, setStored] = useState<{ key: string; result: Result<unknown, Error> } | null>(null);
  const [turn, setTurn] = useState(0);
  useEffect(() => {
    let live = true;
    void load().then((next) => { if (live) setStored({ key, result: next }); });
    return () => { live = false; };
    // eslint-disable-next-line react-hooks/exhaustive-deps -- the key names every input of load
  }, [key, turn]);
  // A reload keeps the answer on screen; another key's answer is offered only as `previous`.
  return { result: stored?.key === key ? stored.result : null, previous: stored?.result ?? null, reload: () => setTurn((n) => n + 1) };
}

function Rows({ name, rows }: Readonly<{ name: string; rows: MeshRow[] }>) {
  if (rows.length === 0) return <Text size="sm" c="dimmed">No {name} reported for this cluster and time window.</Text>;
  const columns = [...new Set(rows.flatMap((row) => Object.keys(row)))];
  return (
    <Stack gap={UI_SPACE.sm}>
      <Text fz="11px" fw={500} tt="uppercase" c="var(--text-muted)" style={{ letterSpacing: "0.05em" }}>{name}</Text>
      <Table.ScrollContainer minWidth={640}>
        <Table aria-label={name}>
          <Table.Thead>
            <Table.Tr>{columns.map((column) => <Table.Th key={column}>{column}</Table.Th>)}</Table.Tr>
          </Table.Thead>
          <Table.Tbody>
            {rows.map((row, index) => (
              <Table.Tr key={index}>{columns.map((column) => <Table.Td key={column}>{column in row ? cell(row[column]) : ""}</Table.Td>)}</Table.Tr>
            ))}
          </Table.Tbody>
        </Table>
      </Table.ScrollContainer>
    </Stack>
  );
}

export function MeshData({ load, id }: Readonly<{ load: MeshLoader; id: string }>) {
  const { result: current, previous } = useMeshRead(load, id);
  const result = current ?? previous;
  if (!result) return <TableSkeleton rows={3} columns={3} />;
  if (!result.success) return <NoticeAlert notice={{ ok: false, text: result.error.message }} />;
  const { fields, tables } = sections(result.data);
  const gap = telemetryGap(result.data);
  return (
    <Stack gap={UI_SPACE.lg} aria-busy={!current} opacity={current ? 1 : 0.5}>
      {gap && (
        <Alert color={THEME_STATUS_COLOR.pending} role="status" icon={<IconAlertTriangle size={16} aria-hidden="true" />} title="No telemetry to show">
          {gap}
        </Alert>
      )}
      {fields.length > 0 && (
        <SimpleGrid cols={{ base: 1, sm: 2, lg: 4 }} spacing={UI_SPACE.sm} verticalSpacing={UI_SPACE.sm}>
          {fields.map(([name, value]) => (
            <Paper key={name} withBorder p={UI_SPACE.lg} radius="md" bg="var(--bg-surface)" h="100%">
              <Stack gap={4}>
                <Text fz="11px" fw={500} tt="uppercase" c="var(--text-muted)" style={{ letterSpacing: "0.04em" }}>{name}</Text>
                <Text size="sm" fw={600} className="tabular-nums" style={{ overflowWrap: "anywhere" }}>{value}</Text>
              </Stack>
            </Paper>
          ))}
        </SimpleGrid>
      )}
      {tables.map(([name, rows]) => <Rows key={name} name={name} rows={rows} />)}
    </Stack>
  );
}
