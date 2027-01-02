"use client";

import React, { Fragment, useState } from "react";
import { ActionIcon, Badge, Box, Group, Paper, Progress, SegmentedControl, Stack, Table, Text } from "@mantine/core";
import { IconChevronDown, IconChevronRight, IconList } from "@tabler/icons-react";
import { TABLE_PREVIEW_ROWS, UI_SPACE } from "../theme/theme";
import { AppButton } from "./action-button";

export interface RichColumn<T> { header: string; cell: (row: T) => React.ReactNode; align?: "right"; sort?: (row: T) => string | number }
export interface RowGroup { label: string; color: string }

export interface RichTableProps<T> {
  title: string;
  description?: React.ReactNode;
  rows: readonly T[];
  rowKey: (row: T) => string;
  columns: readonly RichColumn<T>[];
  /** Rows the server has, when it holds more than it sent. */
  total?: number;
  /** Status of a row; adds the summary strip. */
  group?: (row: T) => RowGroup;
  open?: string | undefined;
  onToggle?: (row: T, open: boolean) => void;
  detail?: (row: T) => React.ReactNode;
  empty?: React.ReactNode;
}

export function TwoLine({ title, sub }: Readonly<{ title: React.ReactNode; sub?: React.ReactNode }>) {
  return (
    <Box miw={0}>
      <Text size="sm" fw={600} style={{ overflowWrap: "anywhere" }}>{title}</Text>
      {sub && <Text size="xs" c="dimmed" style={{ overflowWrap: "anywhere" }}>{sub}</Text>}
    </Box>
  );
}

export function StatusPill({ color, label }: Readonly<RowGroup>) {
  return <Badge variant="light" color={color} tt="none">{label}</Badge>;
}

/** One bar per value, scaled to the row's own maximum. */
export function HourBars({ values, label }: Readonly<{ values: readonly number[]; label: string }>) {
  const max = Math.max(...values, 1);
  return (
    <Group gap={2} wrap="nowrap" align="flex-end" h={22} miw={96} role="img" aria-label={`${label}: ${values.join(", ")}`}>
      {values.map((v, i) => (
        <Box key={i} title={String(v)} style={{ flex: 1, height: `${Math.max((v / max) * 100, 8)}%`, background: "var(--mantine-primary-color-filled)", opacity: v ? 0.85 : 0.3 }} />
      ))}
    </Group>
  );
}

export function DetailCard({ title, aside, children }: Readonly<{ title: string; aside?: React.ReactNode; children: React.ReactNode }>) {
  return (
    <Paper withBorder p={UI_SPACE.sm}>
      <Stack gap={UI_SPACE.sm}>
        <Group justify="space-between" wrap="nowrap">
          <Text size="sm" fw={600}>{title}</Text>
          {aside && <Text size="xs" c="dimmed">{aside}</Text>}
        </Group>
        {children}
      </Stack>
    </Paper>
  );
}

function Summary<T>({ rows, group }: Readonly<{ rows: readonly T[]; group: (row: T) => RowGroup }>) {
  const found = new Map<string, { color: string; count: number }>();
  for (const row of rows) {
    const { label, color } = group(row);
    found.set(label, { color, count: (found.get(label)?.count ?? 0) + 1 });
  }
  const entries = [...found];
  return (
    <Paper withBorder p={UI_SPACE.sm} miw={240}>
      <Progress.Root size="sm">
        {entries.map(([label, g]) => <Progress.Section key={label} value={(g.count / rows.length) * 100} color={g.color} />)}
      </Progress.Root>
      <Group gap={UI_SPACE.sm} mt={UI_SPACE.sm} wrap="wrap">
        {entries.map(([label, g]) => (
          <Group key={label} gap={4} wrap="nowrap">
            <StatusPill label={label} color={g.color} />
            <Text size="xs" c="dimmed">{g.count} · {Math.round((g.count / rows.length) * 100)}%</Text>
          </Group>
        ))}
      </Group>
    </Paper>
  );
}

function sorted<T>(rows: readonly T[], by: ((row: T) => string | number) | undefined): readonly T[] {
  if (!by) return rows;
  return [...rows].sort((a, b) => {
    const x = by(a);
    const y = by(b);
    return typeof x === "number" && typeof y === "number" ? y - x : String(x).localeCompare(String(y));
  });
}

function Row<T>({ row, table }: Readonly<{ row: T; table: RichTableProps<T> }>) {
  const key = table.rowKey(row);
  const open = table.open === key;
  const Icon = open ? IconChevronDown : IconChevronRight;
  return (
    <Fragment>
      <Table.Tr>
        {table.detail && (
          <Table.Td w={36}>
            <ActionIcon variant="subtle" color="gray" aria-expanded={open} aria-label={open ? "Hide details" : "Show details"} onClick={() => table.onToggle?.(row, !open)}>
              <Icon size={14} aria-hidden="true" />
            </ActionIcon>
          </Table.Td>
        )}
        {table.columns.map((c) => <Table.Td key={c.header} ta={c.align}>{c.cell(row)}</Table.Td>)}
      </Table.Tr>
      {table.detail && open && (
        <Table.Tr>
          <Table.Td colSpan={table.columns.length + 1}>{table.detail(row)}</Table.Td>
        </Table.Tr>
      )}
    </Fragment>
  );
}

/** The portal's list view: titled rows, optional status summary, sorting, expandable detail and a preview with "View all". */
export function RichTable<T>(table: Readonly<RichTableProps<T>>) {
  const [sortBy, setSortBy] = useState("");
  const [all, setAll] = useState(false);
  const sortable = table.columns.filter((c) => c.sort);
  const ordered = sorted(table.rows, sortable.find((c) => c.header === sortBy)?.sort);
  const shown = all ? ordered : ordered.filter((r, i) => i < TABLE_PREVIEW_ROWS || table.rowKey(r) === table.open);
  return (
    <Paper withBorder p={UI_SPACE.lg}>
      <Stack gap={UI_SPACE.sm}>
        <Group justify="space-between" align="flex-start" wrap="wrap">
          <TwoLine title={table.title} sub={table.description} />
          {table.group && table.rows.length > 0 && <Summary rows={table.rows} group={table.group} />}
        </Group>
        {table.rows.length === 0 ? (
          <Text size="sm" c="dimmed">{table.empty ?? `Nothing in “${table.title}” yet. Entries appear here once there is something to report.`}</Text>
        ) : (
          <>
            <Group justify="space-between" wrap="wrap">
              {sortable.length > 0 ? (
                <Group gap={UI_SPACE.sm}>
                  <Text size="xs" c="dimmed">Sort by</Text>
                  <SegmentedControl size="xs" value={sortBy} onChange={setSortBy} data={sortable.map((c) => c.header)} />
                </Group>
              ) : <span />}
              <Group gap={UI_SPACE.sm}>
                <Text size="xs" c="dimmed">{shown.length} of {table.total ?? table.rows.length}</Text>
                {table.rows.length > TABLE_PREVIEW_ROWS && (
                  <AppButton compact intent="subtle" leftSection={<IconList size={14} aria-hidden="true" />} onClick={() => setAll(!all)}>{all ? "View less" : "View all"}</AppButton>
                )}
              </Group>
            </Group>
            <Table.ScrollContainer minWidth={560}>
              <Table verticalSpacing="xs" highlightOnHover>
                <Table.Thead>
                  <Table.Tr>
                    {table.detail && <Table.Th aria-label="Details" />}
                    {table.columns.map((c) => <Table.Th key={c.header} ta={c.align}><Text size="xs" c="dimmed">{c.header}</Text></Table.Th>)}
                  </Table.Tr>
                </Table.Thead>
                <Table.Tbody>
                  {shown.map((row) => <Row key={table.rowKey(row)} row={row} table={table} />)}
                </Table.Tbody>
              </Table>
            </Table.ScrollContainer>
          </>
        )}
      </Stack>
    </Paper>
  );
}
