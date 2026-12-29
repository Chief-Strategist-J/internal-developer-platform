"use client";

import { useCallback, useEffect, useMemo, useState } from "react";
import { Alert, Badge, Code, Grid, Group, Paper, SimpleGrid, Stack, Table, Text } from "@mantine/core";
import { IconFileText, IconRefresh } from "@tabler/icons-react";
import { THEME_STATUS_COLOR, UI_SPACE } from "../../../shared/theme/theme";
import { AppButton } from "../../../shared/ui/action-button";
import { AppSelect, AppTextInput } from "../../../shared/ui/inputs";
import { NoticeAlert } from "../../../shared/ui/problem-alert";
import { SectionHeader } from "../../../shared/ui/section-header";
import { SignInRequired } from "../../../shared/ui/sign-in-required";
import { AuditEventView, PlatformAuditTrailHttpAdapter } from "../adapter/platform-audit-trail.adapter";

const OUTCOME_COLOR: Record<string, string> = {
  success: THEME_STATUS_COLOR.ok,
  failure: THEME_STATUS_COLOR.danger,
  denied: THEME_STATUS_COLOR.warn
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

  const tierZeroCount = events.filter((ev) => ev.tier === 0).length;
  const alertedCount = events.filter((ev) => ev.data.outcome.status === "failure" || ev.data.outcome.status === "denied").length;
  const redactedCount = events.filter((ev) => ev.redacted).length;

  return (
    <Stack gap={16} w="100%">
      {notice && <NoticeAlert notice={notice} onClose={() => setNotice(null)} />}

      <SimpleGrid cols={{ base: 2, lg: 4 }} spacing={8} verticalSpacing={8}>
        <Paper withBorder radius="md" p={12} bg="var(--bg-surface)">
          <Stack gap={4}>
            <Text fz={11} c="var(--text-muted)" fw={500} tt="uppercase" style={{ letterSpacing: "0.05em" }}>Loaded events</Text>
            <Text fz={22} lh={1.15} fw={600} c="var(--text-primary)" className="tabular-nums" style={{ letterSpacing: "-0.02em" }}>{events.length}</Text>
            <Text fz={11} c="var(--text-secondary)">Immutable stream</Text>
          </Stack>
        </Paper>
        <Paper withBorder radius="md" p={12} bg="var(--bg-surface)">
          <Stack gap={4}>
            <Text fz={11} c="var(--text-muted)" fw={500} tt="uppercase" style={{ letterSpacing: "0.05em" }}>Tier 0 critical</Text>
            <Text fz={22} lh={1.15} fw={600} c="var(--text-primary)" className="tabular-nums" style={{ letterSpacing: "-0.02em" }}>{tierZeroCount}</Text>
            <Text fz={11} c="var(--text-secondary)">Security-grade tier</Text>
          </Stack>
        </Paper>
        <Paper withBorder radius="md" p={12} bg="var(--bg-surface)">
          <Stack gap={4}>
            <Text fz={11} c="var(--text-muted)" fw={500} tt="uppercase" style={{ letterSpacing: "0.05em" }}>Denied / Failed</Text>
            <Text fz={22} lh={1.15} fw={600} c={alertedCount > 0 ? THEME_STATUS_COLOR.danger : "var(--text-primary)"} className="tabular-nums" style={{ letterSpacing: "-0.02em" }}>{alertedCount}</Text>
            <Text fz={11} c="var(--text-secondary)">Needs review</Text>
          </Stack>
        </Paper>
        <Paper withBorder radius="md" p={12} bg="var(--bg-surface)">
          <Stack gap={4}>
            <Text fz={11} c="var(--text-muted)" fw={500} tt="uppercase" style={{ letterSpacing: "0.05em" }}>PII redacted</Text>
            <Text fz={22} lh={1.15} fw={600} c={redactedCount > 0 ? THEME_STATUS_COLOR.pending : "var(--text-primary)"} className="tabular-nums" style={{ letterSpacing: "-0.02em" }}>{redactedCount}</Text>
            <Text fz={11} c="var(--text-secondary)">Sanitized records</Text>
          </Stack>
        </Paper>
      </SimpleGrid>

      <Paper withBorder w="100%" p={UI_SPACE.lg} radius="lg" bg="var(--bg-surface)">
        <Stack gap={12}>
          <SectionHeader
            title="Audit events"
            subtitle="Append-only ledger"
            count={visible.length}
            icon={<IconFileText size={15} aria-hidden="true" />}
            badge={
              <Group gap={UI_SPACE.sm} wrap="wrap">
                <Badge size="xs" radius="sm" variant="dot" color={THEME_STATUS_COLOR.ok}>Immutable</Badge>
                <Badge size="xs" radius="sm" variant="dot" color={THEME_STATUS_COLOR.active} className="tabular-nums">Events loaded: {events.length}</Badge>
              </Group>
            }
            actions={<AppButton intent="secondary" compact leftSection={<IconRefresh size={12} aria-hidden="true" />} loading={busy} onClick={() => void load()}>Refresh</AppButton>}
          />
          <Grid gutter={UI_SPACE.sm} align="flex-end" pt={8} style={{ borderTop: "1px solid var(--border-subtle)" }}>
            <Grid.Col span={{ base: 12, sm: 9 }}>
              <AppTextInput isSearch clearable label="Filter events" description="Filter loaded audit records by actor, verb, target, or outcome" placeholder="actor, verb, resource, event type, or outcome" value={filter} onChange={(e) => setFilter(e.currentTarget.value)} />
            </Grid.Col>
            <Grid.Col span={{ base: 12, sm: 3 }}>
              <AppSelect searchable label="Tier" description="Filter records by audit retention tier" data={[{ value: "ALL", label: "All tiers" }, { value: "0", label: "Tier 0" }, { value: "1", label: "Tier 1" }]} value={tierFilter} onChange={(v) => setTierFilter(v ?? "ALL")} />
            </Grid.Col>
          </Grid>

          <Table.ScrollContainer minWidth={780}>
            <Table>
              <Table.Thead>
                <Table.Tr>
                  <Table.Th>Type</Table.Th>
                  <Table.Th>Tier</Table.Th>
                  <Table.Th>Actor</Table.Th>
                  <Table.Th>Action</Table.Th>
                  <Table.Th>Target</Table.Th>
                  <Table.Th>Outcome</Table.Th>
                  <Table.Th>Personally Identifiable Information Redacted</Table.Th>
                  <Table.Th>Time</Table.Th>
                </Table.Tr>
              </Table.Thead>
              <Table.Tbody>
                {visible.map((ev) => (
                  <Table.Tr key={ev.id}>
                    <Table.Td><Code>{ev.type}</Code></Table.Td>
                    <Table.Td><Badge size="xs" variant="outline" color={ev.tier === 0 ? THEME_STATUS_COLOR.active : THEME_STATUS_COLOR.neutral} className="tabular-nums">Tier {ev.tier}</Badge></Table.Td>
                    <Table.Td>{ev.data.actor.subject_id}</Table.Td>
                    <Table.Td>{ev.data.action.verb}{ev.data.action.service ? ` (${ev.data.action.service})` : ""}</Table.Td>
                    <Table.Td><Code>{ev.data.target.type}/{ev.data.target.resource_id}</Code></Table.Td>
                    <Table.Td><Badge size="xs" variant="light" color={OUTCOME_COLOR[ev.data.outcome.status] ?? THEME_STATUS_COLOR.neutral}>{ev.data.outcome.status}</Badge></Table.Td>
                    <Table.Td><Badge size="xs" variant="light" color={ev.redacted ? THEME_STATUS_COLOR.pending : THEME_STATUS_COLOR.neutral}>{ev.redacted ? "Redacted" : "Clean"}</Badge></Table.Td>
                    <Table.Td className="tabular-nums" style={{ whiteSpace: "nowrap" }}>{new Date(ev.time).toLocaleString()}</Table.Td>
                  </Table.Tr>
                ))}
              </Table.Tbody>
            </Table>
          </Table.ScrollContainer>
          {!visible.length && <Alert variant="light" color={THEME_STATUS_COLOR.neutral}>No audit events recorded for your tenant yet.</Alert>}
          {nextCursor && <AppButton compact intent="secondary" w="fit-content" loading={busy} onClick={() => void load(nextCursor)}>Load more</AppButton>}
        </Stack>
      </Paper>
    </Stack>
  );
}
