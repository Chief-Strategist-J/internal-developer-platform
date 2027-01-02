"use client";

import React, { useCallback, useEffect, useMemo, useRef, useState } from "react";
import { Alert, Grid, Group, Paper, SimpleGrid, Stack, Tabs, Text } from "@mantine/core";
import { IconFileText, IconRefresh } from "@tabler/icons-react";
import { THEME_STATUS_COLOR, UI_SPACE } from "../../../shared/theme/theme";
import { AppButton } from "../../../shared/ui/action-button";
import { Disclosure } from "../../../shared/ui/disclosure";
import { AppSelect, AppTextInput } from "../../../shared/ui/inputs";
import { NoticeAlert } from "../../../shared/ui/problem-alert";
import { SectionHeader } from "../../../shared/ui/section-header";
import { SettingsPanel } from "../../../shared/ui/settings-panel";
import { SignInRequired } from "../../../shared/ui/sign-in-required";
import { SettingSpec } from "../../../shared/types/flow.types";
import { AuditEventView, AuditExportFormat, AuditListFilter, AuditSummary, PlatformAuditTrailHttpAdapter } from "../adapter/platform-audit-trail.adapter";
import { personName, usePeople } from "../../../shared/ui/people";
import { AuditTimeline } from "./audit-timeline";

const RETENTION_SETTINGS: readonly SettingSpec[] = [
  { key: "retention_days", label: "Keep audit events for (days)", help: "Your tenant's retention period. Not set until you choose one.", group: "Retention", kind: "number", fallback: "" }
];

export interface PlatformAuditTrailExtraTab {
  readonly value: string;
  readonly label: string;
  readonly content: React.ReactNode;
}

export function PlatformAuditTrailViewComponent({
  token,
  baseUrl,
  onSignIn,
  extraTabs
}: {
  token: string;
  baseUrl: string;
  onSignIn: () => void;
  extraTabs?: readonly PlatformAuditTrailExtraTab[];
}) {
  const api = useMemo(() => new PlatformAuditTrailHttpAdapter(baseUrl), [baseUrl]);
  const [events, setEvents] = useState<readonly AuditEventView[]>([]);
  const [nextCursor, setNextCursor] = useState("");
  const [filter, setFilter] = useState("");
  const [tierFilter, setTierFilter] = useState("ALL");
  const [notice, setNotice] = useState<{ ok: boolean; text: string } | null>(null);
  const [busy, setBusy] = useState(false);
  const [query, setQuery] = useState<AuditListFilter>({});
  const [summary, setSummary] = useState<AuditSummary | null>(null);
  const latest = useRef(0);

  const load = useCallback(async (cursor = "") => {
    const request = ++latest.current;
    if (!cursor) {
      setEvents([]);
      setNextCursor("");
    }
    if (!token) {
      setSummary(null);
      return;
    }
    setBusy(true);
    const [res, counts] = await Promise.all([api.listEvents(token, cursor, query), api.summary(token)]);
    if (request !== latest.current) return;
    setBusy(false);
    setSummary(counts.success ? counts.data : null);
    const failed = !res.success ? res.error : !counts.success ? counts.error : null;
    setNotice(failed ? { ok: false, text: failed.message } : null);
    if (!res.success) return;
    setEvents((current) => (cursor ? [...current, ...res.data.items] : res.data.items));
    setNextCursor(res.data.nextCursor);
  }, [api, token, query]);

  useEffect(() => {
    void load();
  }, [load]);

  const saveRetention = async (changes: Record<string, unknown>) => {
    const days = changes.retention_days;
    if (typeof days !== "number" || !summary) return false;
    const res = await api.setRetention(token, days, summary.retentionVersion);
    await load();
    if (!res.success) setNotice({ ok: false, text: res.error.message });
    return res.success;
  };

  const people = usePeople(token);

  const [exportNext, setExportNext] = useState<{ format: AuditExportFormat; cursor: string } | null>(null);
  useEffect(() => setExportNext(null), [query]);

  const download = async (format: AuditExportFormat, cursor = "") => {
    const res = await api.exportEvents(token, format, query, cursor);
    if (!res.success) {
      setNotice({ ok: false, text: res.error.message });
      return;
    }
    const url = URL.createObjectURL(res.data.content);
    const link = document.createElement("a");
    link.href = url;
    link.download = `audit-events.${format}`;
    link.click();
    URL.revokeObjectURL(url);
    setExportNext(res.data.nextCursor ? { format, cursor: res.data.nextCursor } : null);
  };

  if (!token) return <SignInRequired title="Sign in to inspect the audit trail" onSignIn={onSignIn} />;

  const normalized = filter.trim().toLowerCase();
  const visible = events.filter((ev) => {
    if (tierFilter !== "ALL" && String(ev.tier) !== tierFilter) return false;
    if (!normalized) return true;
    const text = `${ev.type} ${ev.source} ${ev.data.actor.subject_id} ${personName(people, ev.data.actor.subject_id)} ${ev.data.action.verb} ${ev.data.target.type} ${ev.data.target.resource_id} ${ev.data.outcome.status}`;
    return text.toLowerCase().includes(normalized);
  });

  const tierZeroCount = events.filter((ev) => ev.tier === 0).length;
  const alertedCount = events.filter((ev) => ev.data.outcome.status === "failure" || ev.data.outcome.status === "denied").length;
  const redactedCount = events.filter((ev) => ev.redacted).length;
  const matching = !summary ? null : query.sensitive ? summary.sensitive : query.category ? (summary.categories ?? []).find((c) => c.category === query.category)?.count ?? 0 : summary.total;
  const zone = Intl.DateTimeFormat().resolvedOptions().timeZone;
  const pill = (label: string, count: number, next: AuditListFilter) => {
    const selected = query.category === next.category && Boolean(query.sensitive) === Boolean(next.sensitive);
    return (
      <AppButton key={label} compact intent={selected ? "secondary" : "subtle"} aria-pressed={selected} onClick={() => setQuery(next)}>
        {label} <Text span size="xs" c="dimmed" ml={6} className="tabular-nums">{count}</Text>
      </AppButton>
    );
  };

  const platformEventsContent = (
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
            title="Audit log"
            subtitle={`Who changed what. Times in ${zone}.`}
            count={matching ?? visible.length}
            icon={<IconFileText size={15} aria-hidden="true" />}
            actions={
              <Group gap={UI_SPACE.sm}>
                <AppButton intent="secondary" compact onClick={() => void download("csv")}>Export CSV</AppButton>
                <AppButton intent="secondary" compact onClick={() => void download("json")}>Export JSON</AppButton>
                {exportNext && <AppButton intent="secondary" compact onClick={() => void download(exportNext.format, exportNext.cursor)}>Export next file</AppButton>}
                <AppButton intent="secondary" compact leftSection={<IconRefresh size={12} aria-hidden="true" />} loading={busy} onClick={() => void load()}>Refresh</AppButton>
              </Group>
            }
          />
          {summary && (
            <Group gap={UI_SPACE.sm} wrap="wrap" role="group" aria-label="Filter by category">
              {pill("All", summary.total, {})}
              {(summary.categories ?? []).map((c) => pill(c.category.charAt(0).toUpperCase() + c.category.slice(1), c.count, { category: c.category }))}
              {summary.sensitive > 0 && pill("Sensitive", summary.sensitive, { sensitive: true })}
            </Group>
          )}
          <Grid gap={UI_SPACE.sm} align="flex-end" pt={8} style={{ borderTop: "1px solid var(--border-subtle)" }}>
            <Grid.Col span={{ base: 12, sm: 9 }}>
              <AppTextInput isSearch clearable label="Filter events" description="Filter loaded audit records by actor, verb, target, or outcome" placeholder="actor, verb, resource, event type, or outcome" value={filter} onChange={(e) => setFilter(e.currentTarget.value)} />
            </Grid.Col>
            <Grid.Col span={{ base: 12, sm: 3 }}>
              <AppSelect searchable label="Tier" description="Filter records by audit retention tier" data={[{ value: "ALL", label: "All tiers" }, { value: "0", label: "Tier 0" }, { value: "1", label: "Tier 1" }]} value={tierFilter} onChange={(v) => setTierFilter(v ?? "ALL")} />
            </Grid.Col>
          </Grid>

          <AuditTimeline events={visible} people={people} token={token} />
          {!visible.length && !busy && !(notice && !events.length) && <Alert variant="light" color={THEME_STATUS_COLOR.neutral}>{events.length || query.category || query.sensitive ? "No audit events match this filter." : "No audit events recorded for your tenant yet."}</Alert>}
          <Group justify="space-between" wrap="wrap">
            {summary && <Text size="xs" c="dimmed">Showing {visible.length} of {matching} · {summary.retentionDays === null ? "Retention not set" : `Kept for ${summary.retentionDays} days`}</Text>}
            {nextCursor && <AppButton compact intent="secondary" loading={busy} onClick={() => void load(nextCursor)}>Load older</AppButton>}
          </Group>
          {summary && (
            <Disclosure label="Retention setting">
              <SettingsPanel
                specs={RETENTION_SETTINGS}
                live={{ version: summary.retentionVersion, settings: summary.retentionDays === null ? {} : { retention_days: { value: summary.retentionDays, source: "tenant" } } }}
                onSave={saveRetention}
              />
            </Disclosure>
          )}
        </Stack>
      </Paper>
    </Stack>
  );

  if (!extraTabs?.length) return platformEventsContent;

  return (
    <Tabs w="100%" defaultValue="platform-events">
      <Tabs.List mb={16} className="portal-tabs-list">
        <Tabs.Tab value="platform-events">Platform events</Tabs.Tab>
        {extraTabs.map((tab) => (
          <Tabs.Tab key={tab.value} value={tab.value}>{tab.label}</Tabs.Tab>
        ))}
      </Tabs.List>
      <Tabs.Panel value="platform-events">{platformEventsContent}</Tabs.Panel>
      {extraTabs.map((tab) => (
        <Tabs.Panel key={tab.value} value={tab.value}>{tab.content}</Tabs.Panel>
      ))}
    </Tabs>
  );
}
