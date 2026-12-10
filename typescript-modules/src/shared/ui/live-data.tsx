"use client";

import React, { useCallback, useEffect, useState } from "react";
import { Alert, Button, Group, Loader, Stack, Table, Text, TextInput } from "@mantine/core";
import { authHeaders, rowsOf, cell } from "../utils.live";
import { label } from "../utils.plain";
import { AddRecord, createFields } from "./add-record";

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
      const headers: Record<string, string> = token ? authHeaders(token) : {};
      // The image inventory API reads the tenant from the query only.
      const url = source.path.endsWith("/image-security/inventory") ? `${source.path}?tenantId=${encodeURIComponent(headers["X-Tenant-ID"] ?? "")}` : source.path;
      const res = await fetch(url, { headers });
      const body = await res.json().catch(() => null) as { data?: unknown; detail?: string } | null;
      if (!res.ok) setState({ loading: false, error: `HTTP ${res.status}${body?.detail ? `: ${body.detail}` : ""}` });
      else setState({ loading: false, data: body?.data ?? body });
    } catch (e) {
      setState({ loading: false, error: e instanceof Error ? e.message : String(e) });
    }
  }, [source.path, token]);

  useEffect(() => { void load(); }, [load]);
  const [find, setFind] = useState("");
  const all = rowsOf(state.data);
  const rows = all.filter((row) => JSON.stringify(row).toLowerCase().includes(find.toLowerCase()));
  const columns = source.columns ?? Object.keys(all[0] ?? {}).filter((c) => !/^tenant_?(id|ref)$/i.test(c)).slice(0, 6);

  return (
    <Stack gap="xs">
      <Group justify="space-between">
        <Text fw={700} size="sm">{source.label}</Text>
        <Button variant="default" size="compact-xs" onClick={() => void load()}>Refresh</Button>
      </Group>
      <div><AddRecord path={source.path} token={token} onAdded={() => void load()} /></div>
      {state.loading && <Loader size="xs" />}
      {state.error && <Alert color="red" py={6}>{state.error}</Alert>}
      {all.length > 0 && <TextInput size="xs" maw={360} aria-label={`Search ${source.label}`} placeholder={`Search ${all.length} records`} value={find} onChange={(e) => setFind(e.currentTarget.value)} />}
      {!state.loading && !state.error && all.length === 0 && <Text size="xs" c="dimmed">{createFields(source.path) ? "No records yet. Press Add to create the first one." : "No records yet."}</Text>}
      {all.length > 0 && rows.length === 0 && <Text size="xs" c="dimmed">Nothing matches your search.</Text>}
      {rows.length > 0 && (
        <Table.ScrollContainer minWidth={Math.min(columns.length * 120, 700)}>
          <Table highlightOnHover withTableBorder fz="xs">
            <Table.Thead><Table.Tr>{columns.map((c) => <Table.Th key={c}>{label(c)}</Table.Th>)}</Table.Tr></Table.Thead>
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
  if (sources.length === 0) return <Text size="sm" c="dimmed">There is no history for this feature yet.</Text>;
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
