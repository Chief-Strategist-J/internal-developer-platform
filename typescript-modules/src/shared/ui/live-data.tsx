"use client";

import { useCallback, useEffect, useState, type ComponentType } from "react";
import { Badge, Box, Paper, SimpleGrid, Stack, Table, Text } from "@mantine/core";
import { parseProblemPayload, problemFrom, type ProblemDetails } from "../errors/problem";
import { authHeaders, cell, readUrl, rowsOf } from "../utils.live";
import { label, problem, tone } from "../utils.plain";
import { AppButton } from "./action-button";
import { FormPage } from "./form-page";
import { AddRecord, createFields } from "./add-record";
import { AppTextInput } from "./inputs";
import { ProblemAlert } from "./problem-alert";
import { SectionHeader } from "./section-header";
import { SummaryCardsSkeleton, TableSkeleton } from "./shimmer";
import { SignInRequired } from "./sign-in-required";
import { fetchAllPages, fetchFirstPage } from "../utils.pages";

export interface DataSource {
  label: string;
  path: string;
  columns?: readonly string[];
  /** Search text the list starts with; the reader can clear it. */
  find?: string;
  /** Reads the newest page only, for streams that have no practical last page. */
  firstPageOnly?: boolean;
  /** Adds a Details button to each row. */
  RowDetail?: ComponentType<{ row: Record<string, unknown>; token: string }>;
}

const HIDDEN = /^tenant_?(id|ref)$/i;

function Source({ source, token, onSignIn }: { source: DataSource; token: string; onSignIn?: () => void }) {
  const [state, setState] = useState<{ loading: boolean; error?: ProblemDetails; data?: unknown }>({ loading: true });

  const load = useCallback(async () => {
    // The last rows stay on screen while the list is read again.
    const kept = (last: { data?: unknown }) => (last.data === undefined ? {} : { data: last.data });
    setState((last) => ({ ...kept(last), loading: true }));
    try {
      const headers: Record<string, string> = token ? authHeaders(token) : {};
      const { response: res, body } = await (source.firstPageOnly ? fetchFirstPage : fetchAllPages)(readUrl(source.path, headers), { headers });
      if (!res.ok) setState((last) => ({ ...kept(last), loading: false, error: parseProblemPayload(res.status, body, problem(res.status)) }));
      else setState({ loading: false, data: body?.data ?? body });
    } catch (e) {
      setState((last) => ({ ...kept(last), loading: false, error: problemFrom(e) }));
    }
  }, [source.path, source.firstPageOnly, token]);

  useEffect(() => { void load(); }, [load]);
  const [find, setFind] = useState(source.find ?? "");
  const [opened, setOpened] = useState<Record<string, unknown> | null>(null);
  const { RowDetail } = source;
  const all = rowsOf(state.data);
  const rows = all.filter((row) => JSON.stringify(row).toLowerCase().includes(find.toLowerCase()));
  const columns = source.columns ?? Object.keys(all[0] ?? {}).filter((c) => !HIDDEN.test(c)).slice(0, 6);
  const data = state.data;
  const summary = data && typeof data === "object" && !Array.isArray(data) && !("settings" in data) && !Object.values(data).some(Array.isArray) ? Object.entries(data).filter(([k]) => !HIDDEN.test(k)) : null;

  return (
    <Paper p={16}>
      <Stack gap={8}>
        <SectionHeader
          title={source.label}
          count={!summary && all.length > 0 ? rows.length : undefined}
          actions={
            <AppButton intent="secondary" compact loading={state.loading} onClick={() => void load()}>
              Refresh
            </AppButton>
          }
        />
        <Box w="100%">
          <AddRecord path={source.path} token={token} onSignIn={onSignIn} onAdded={() => void load()} />
        </Box>
        {state.loading && state.data === undefined && (
          <Stack gap={16}>
            <SummaryCardsSkeleton count={4} />
            <TableSkeleton rows={4} columns={Math.max(columns.length, 4)} />
          </Stack>
        )}
        {state.error && <ProblemAlert problem={state.error} onRetry={() => void load()} />}
        {summary && (
          <SimpleGrid cols={{ base: 1, sm: 2, md: 4 }} spacing={8} verticalSpacing={8}>
            {summary.map(([k, v]) => (
              <Paper key={k} p={16} bg="var(--bg-surface-elevated)">
                <Text size="xs" tt="uppercase" fw={500} lts="0.04em" c="dimmed">{label(k)}</Text>
                <Text size="lg" fw={600} className="tabular-nums" style={{ overflowWrap: "anywhere" }}>{cell(v, k)}</Text>
              </Paper>
            ))}
          </SimpleGrid>
        )}
        {!summary && all.length > 0 && (
          <AppTextInput
            isSearch
            clearable
            w={{ base: "100%", sm: 320 }}
            aria-label={`Search ${source.label}`}
            placeholder={`Search ${all.length} records`}
            value={find}
            onChange={(e) => setFind(e.currentTarget.value)}
          />
        )}
        {state.data !== undefined && !summary && all.length === 0 && <Text size="sm" c="dimmed">{createFields(source.path) ? "No records yet. Press Add to create the first one." : "No records yet. They appear here once the platform has something to report."}</Text>}
        {all.length > 0 && rows.length === 0 && <Text size="sm" c="dimmed">Nothing matches your search.</Text>}
        {!summary && rows.length > 0 && (
          <Table.ScrollContainer minWidth={(columns.length + (RowDetail ? 1 : 0)) * 120}>
            <Table>
              <Table.Thead><Table.Tr>{columns.map((c) => <Table.Th key={c}>{label(c)}</Table.Th>)}{RowDetail && <Table.Th className="table-actions" ta="right" w={100}>Actions</Table.Th>}</Table.Tr></Table.Thead>
              <Table.Tbody>
                {rows.map((row, i) => <Table.Tr key={i}>{columns.map((c) => <Table.Td key={c}>{/status$|state$/i.test(c) && typeof row[c] === "string" ? <Badge size="xs" variant="light" color={tone(row[c])}>{cell(row[c], c)}</Badge> : cell(row[c], c)}</Table.Td>)}{RowDetail && <Table.Td className="table-actions" ta="right"><AppButton intent="secondary" compact onClick={() => setOpened(row)}>Details</AppButton></Table.Td>}</Table.Tr>)}
              </Table.Tbody>
            </Table>
          </Table.ScrollContainer>
        )}
      </Stack>
      {RowDetail && (
        <FormPage wide opened={Boolean(opened)} onClose={() => setOpened(null)} title={`${source.label} details`}>
          {opened && <RowDetail row={opened} token={token} />}
        </FormPage>
      )}
    </Paper>
  );
}

export function LiveData({ sources, token, onSignIn }: { sources: readonly DataSource[]; token: string; onSignIn?: () => void }) {
  if (sources.length === 0) return <Text size="sm" c="dimmed">There is no history for this feature yet.</Text>;
  if (!token) {
    return <SignInRequired title="Sign in to see real data" onSignIn={onSignIn ?? (() => undefined)} />;
  }
  return <Stack gap={16}>{sources.map((s) => <Source key={s.path + s.label} source={s} token={token} onSignIn={onSignIn} />)}</Stack>;
}
