"use client";

import { SignInRequired } from "../../../shared/ui/sign-in-required";
import React, { useCallback, useEffect, useMemo, useState } from "react";
import { Alert, Badge, Button, Code, Group, Paper, Select, Stack, Table, TextInput, Title } from "@mantine/core";
import { AuditEventView, PlatformAuditTrailHttpAdapter } from "../adapter/platform-audit-trail.adapter";

const OUTCOME_COLOR: Record<string, string> = {
  success: "green",
  failure: "red",
  denied: "orange"
};

export function PlatformAuditTrailViewComponent({ token, baseUrl, onSignIn }: { token: string; baseUrl: string; onSignIn: () => void }) {
  const api = useMemo(() => new PlatformAuditTrailHttpAdapter(baseUrl), [baseUrl]);
  const [events, setEvents] = useState<readonly AuditEventView[]>([]);
  const [nextCursor, setNextCursor] = useState("");
  const [filter, setFilter] = useState("");
  const [tierFilter, setTierFilter] = useState("ALL");
  const [notice, setNotice] = useState<{ ok: boolean; text: string } | null>(null);
  const [busy, setBusy] = useState(false);

  const load = useCallback(async (cursor = "") => {
    if (!token) {
      setEvents([]);
      setNextCursor("");
      return;
    }
    setBusy(true);
    const res = await api.listEvents(token, cursor);
    setBusy(false);
    if (!res.success) {
      setNotice({ ok: false, text: res.error.message });
      return;
    }
    setEvents((current) => (cursor ? [...current, ...res.data.items] : res.data.items));
    setNextCursor(res.data.nextCursor);
  }, [api, token]);

  useEffect(() => {
    void load();
  }, [load]);

  if (!token) return <SignInRequired title="Sign in to inspect the audit trail" onSignIn={onSignIn} />;

  const normalized = filter.trim().toLowerCase();
  const visible = events.filter((ev) => {
    if (tierFilter !== "ALL" && String(ev.tier) !== tierFilter) return false;
    if (!normalized) return true;
    const text = `${ev.type} ${ev.source} ${ev.data.actor.subject_id} ${ev.data.action.verb} ${ev.data.target.type} ${ev.data.target.resource_id} ${ev.data.outcome.status}`;
    return text.toLowerCase().includes(normalized);
  });

  return (
    <Stack>
      {notice && <Alert color={notice.ok ? "green" : "red"} withCloseButton onClose={() => setNotice(null)}>{notice.text}</Alert>}

      <Paper withBorder p="md">
        <Group justify="space-between" wrap="wrap" gap="sm">
          <Group gap="xs" wrap="wrap">
            <Badge size="xs" variant="dot" color="green">Append-only ledger</Badge>
            <Badge size="xs" variant="dot" color="olive" style={{ fontVariantNumeric: "tabular-nums" }}>Events loaded: {events.length}</Badge>
          </Group>
          <Button variant="default" size="xs" loading={busy} onClick={() => void load()}>Refresh</Button>
        </Group>
      </Paper>

      <Paper withBorder p="md">
        <Stack gap="sm">
          <Title order={4}>Audit events ({visible.length})</Title>
          <Group align="flex-end" wrap="wrap" gap="sm">
            <TextInput label="Filter events" placeholder="actor, verb, resource, event type, or outcome" style={{ flex: "1 1 260px" }} value={filter} onChange={(e) => setFilter(e.currentTarget.value)} />
            <Select label="Tier" data={[{ value: "ALL", label: "All tiers" }, { value: "0", label: "Tier 0" }, { value: "1", label: "Tier 1" }]} value={tierFilter} onChange={(v) => setTierFilter(v ?? "ALL")} w={{ base: "100%", sm: 160 }} />
          </Group>

          <Table.ScrollContainer minWidth={780}>
            <Table striped>
              <Table.Thead>
                <Table.Tr>
                  <Table.Th>Type</Table.Th>
                  <Table.Th>Tier</Table.Th>
                  <Table.Th>Actor</Table.Th>
                  <Table.Th>Action</Table.Th>
                  <Table.Th>Target</Table.Th>
                  <Table.Th>Outcome</Table.Th>
                  <Table.Th>PII Redacted</Table.Th>
                  <Table.Th>Time</Table.Th>
                </Table.Tr>
              </Table.Thead>
              <Table.Tbody>
                {visible.map((ev) => (
                  <Table.Tr key={ev.id}>
                    <Table.Td><Code>{ev.type}</Code></Table.Td>
                    <Table.Td><Badge size="xs" variant="outline" color={ev.tier === 0 ? "olive" : "gray"} style={{ fontVariantNumeric: "tabular-nums" }}>Tier {ev.tier}</Badge></Table.Td>
                    <Table.Td>{ev.data.actor.subject_id}</Table.Td>
                    <Table.Td>{ev.data.action.verb}{ev.data.action.service ? ` (${ev.data.action.service})` : ""}</Table.Td>
                    <Table.Td><Code>{ev.data.target.type}/{ev.data.target.resource_id}</Code></Table.Td>
                    <Table.Td><Badge size="xs" variant="light" color={OUTCOME_COLOR[ev.data.outcome.status] ?? "gray"}>{ev.data.outcome.status}</Badge></Table.Td>
                    <Table.Td><Badge size="xs" variant="light" color={ev.redacted ? "yellow" : "gray"}>{ev.redacted ? "Redacted" : "Clean"}</Badge></Table.Td>
                    <Table.Td style={{ fontVariantNumeric: "tabular-nums", whiteSpace: "nowrap" }}>{new Date(ev.time).toLocaleString()}</Table.Td>
                  </Table.Tr>
                ))}
              </Table.Tbody>
            </Table>
          </Table.ScrollContainer>
          {!visible.length && <Alert variant="light" color="gray">No audit events recorded for your tenant yet.</Alert>}
          {nextCursor && <Button variant="default" w="fit-content" loading={busy} onClick={() => void load(nextCursor)}>Load more</Button>}
        </Stack>
      </Paper>
    </Stack>
  );
}
