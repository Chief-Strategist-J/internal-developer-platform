"use client";

import React, { useCallback, useEffect, useState } from "react";
import { Alert, Button, Code, Group, Loader, Stack, Table, Text } from "@mantine/core";
import { authHeaders, rowsOf, cell } from "../utils.live";

export interface DataSource {
  label: string;
  path: string;
  columns?: readonly string[];
}

function Source({ source, token }: { source: DataSource; token: string }) {
  const [state, setState] = useState<{ loading: boolean; error?: string; data?: unknown }>({ loading: true });

  const load = useCallback(async () => {
    setState({ loading: true });
    try {
      const res = await fetch(source.path, { headers: token ? authHeaders(token) : {} });
      const body = await res.json().catch(() => null) as { data?: unknown; detail?: string } | null;
      if (!res.ok) setState({ loading: false, error: `HTTP ${res.status}${body?.detail ? `: ${body.detail}` : ""}` });
      else setState({ loading: false, data: body?.data ?? body });
    } catch (e) {
      setState({ loading: false, error: e instanceof Error ? e.message : String(e) });
    }
  }, [source.path, token]);

  useEffect(() => { void load(); }, [load]);
  const rows = rowsOf(state.data);
  const columns = source.columns ?? Object.keys(rows[0] ?? {}).slice(0, 6);

  return (
    <Stack gap="xs">
      <Group justify="space-between">
        <div>
          <Text fw={700} size="sm">{source.label}</Text>
          <Code fz="xs">GET {source.path}</Code>
        </div>
        <Button variant="default" size="compact-xs" onClick={() => void load()}>Refresh</Button>
      </Group>
      {state.loading && <Loader size="xs" />}
      {state.error && <Alert color="red" py={6}>{state.error}</Alert>}
      {!state.loading && !state.error && rows.length === 0 && <Text size="xs" c="dimmed">The API returned no records yet.</Text>}
      {rows.length > 0 && (
        <Table.ScrollContainer minWidth={Math.min(columns.length * 120, 700)}>
          <Table highlightOnHover withTableBorder fz="xs">
            <Table.Thead><Table.Tr>{columns.map((c) => <Table.Th key={c}>{c}</Table.Th>)}</Table.Tr></Table.Thead>
            <Table.Tbody>
              {rows.slice(0, 50).map((row, i) => <Table.Tr key={i}>{columns.map((c) => <Table.Td key={c}>{cell(row[c])}</Table.Td>)}</Table.Tr>)}
            </Table.Tbody>
          </Table>
        </Table.ScrollContainer>
      )}
    </Stack>
  );
}

export function LiveData({ sources, token, onSignIn }: { sources: readonly DataSource[]; token: string; onSignIn?: () => void }) {
  if (sources.length === 0) return <Text size="sm" c="dimmed">The backend has no read API for this yet, so there is no real data to show.</Text>;
  if (!token) {
    return (
      <Alert title="Sign in to see real data">
        <Stack gap="xs" align="flex-start">
          <Text size="sm">Your data is only returned to a signed-in user.</Text>
          {onSignIn && <Button onClick={onSignIn}>Sign in</Button>}
        </Stack>
      </Alert>
    );
  }
  return <Stack gap="lg">{sources.map((s) => <Source key={s.path + s.label} source={s} token={token} />)}</Stack>;
}
