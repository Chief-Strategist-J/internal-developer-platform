/**
 * Blueprint: the reliability overview: its own menu, header with time range and share link, then the cards.
 * Invariants: cards of other features arrive as slots; the link carries names and ids only.
 */
"use client";

import { useCallback, useEffect, useState, type ReactNode } from "react";
import { Box, Grid, Group, Modal, Select, Stack, Switch, Text, TextInput, Title } from "@mantine/core";
import { IconCalendar, IconLink } from "@tabler/icons-react";
import { FieldProblem } from "../../../shared/errors/problem";
import { AppButton } from "../../../shared/ui/action-button";
import { CARD_TEXT } from "../../../shared/constants/overview.constants";
import { ErrorState, ProblemAlert } from "../../../shared/ui/problem-alert";
import { useCardLoad, utcStamp } from "../../../shared/ui/watch-card";
import { createView, deleteView, getServiceStatus, listViews } from "../adapter/overview.adapter";
import { problemOf } from "../adapter/monitoring.adapter";
import { DEFAULT_RANGE, filterFromSearch, filterParams, TIME_RANGE_CHOICES, type OverviewFilter, type TimeRange, type ViewInput } from "../models/overview.model";
import { HotHostsCard } from "./hot-hosts.card";
import { LatencyCard } from "./latency.card";
import { OverviewSettingsDialog } from "./overview-settings";
import { RegionsCard } from "./regions.card";
import { StatusPagesDialog } from "./status-pages";
import { ServiceStatusCard } from "./service-status.card";
import { UptimeCard } from "./uptime.card";
import { WatchMenu } from "./watch-menu";

export interface OverviewSlots {
  readonly errorBudget?: (range: TimeRange) => ReactNode;
  readonly onCall?: ReactNode;
  readonly incidents?: ReactNode;
}

const EMPTY: OverviewFilter = { environment: "", cluster: "", serviceIds: [], timeRange: DEFAULT_RANGE };

function SaveView({ filter, onClose, onSave }: Readonly<{ filter: OverviewFilter; onClose: () => void; onSave: (view: ViewInput) => Promise<void> }>) {
  const [name, setName] = useState("");
  const [shared, setShared] = useState(false);
  const [busy, setBusy] = useState(false);
  const [refused, setRefused] = useState<FieldProblem>();
  const save = async () => {
    setBusy(true);
    setRefused(undefined);
    try {
      await onSave({ ...filter, name: name.trim(), scope: shared ? "tenant" : "private", pinnedCards: [] });
      onClose();
    } catch (e) {
      setRefused(e instanceof FieldProblem ? e : new FieldProblem(e instanceof Error ? e.message : String(e), {}));
      setBusy(false);
    }
  };
  return (
    <Modal opened onClose={onClose} title="Save view">
      <form onSubmit={(e) => { e.preventDefault(); void save(); }}>
        <Stack gap={8}>
          <TextInput label="View name" required value={name} error={refused?.fields["name"]} onChange={(e) => setName(e.currentTarget.value)} />
          <Switch label="Share with everyone in this tenant" error={refused?.fields["scope"]} checked={shared} onChange={(e) => setShared(e.currentTarget.checked)} />
          {refused && !refused.fields["name"] && !refused.fields["scope"] && <ProblemAlert problem={{ detail: refused.message }} />}
          <Group justify="flex-end"><AppButton compact type="submit" loading={busy} disabled={!name.trim()}>Save</AppButton></Group>
        </Stack>
      </form>
    </Modal>
  );
}

export function OverviewView({ token, baseUrl, slots = {}, onOpenTab }: Readonly<{ token: string; baseUrl: string; slots?: OverviewSlots; onOpenTab?: (tab: string) => void }>) {
  const [filter, setFilter] = useState<OverviewFilter>(EMPTY);
  const [viewId, setViewId] = useState("");
  const [saving, setSaving] = useState(false);
  const [setting, setSetting] = useState(false);
  const [publishing, setPublishing] = useState(false);
  const [turn, setTurn] = useState(0);
  const [copied, setCopied] = useState(false);
  const [failed, setFailed] = useState<unknown>();
  useEffect(() => {
    setFilter(filterFromSearch(window.location.search));
  }, []);
  const views = useCardLoad(["overview.view:1", baseUrl, token].join("|"), useCallback(() => listViews(baseUrl, token), [baseUrl, token]));
  const view = views.data?.find((v) => v.id === viewId);
  const status = useCardLoad(["overview.view:2", baseUrl, token].join("|"), useCallback(() => getServiceStatus(baseUrl, token), [baseUrl, token]), (d) => d.checkIntervalSeconds);
  const every = status.data?.checkIntervalSeconds;
  const pick = (id: string) => {
    setViewId(id);
    const next = views.data?.find((v) => v.id === id);
    setFilter(next ? { environment: next.environment, cluster: next.cluster, serviceIds: next.serviceIds, timeRange: next.timeRange } : EMPTY);
  };
  const share = async () => {
    await navigator.clipboard.writeText(`${window.location.origin}${window.location.pathname}?${filterParams(filter)}#centralized-observability`);
    setCopied(true);
  };
  const remove = async () => {
    if (!view) return;
    setViewId("");
    setFailed(undefined);
    try {
      await views.mutate((list) => list.filter((v) => v.id !== view.id), () => deleteView(baseUrl, token, view));
    } catch (e) {
      setViewId(view.id);
      setFailed(e);
      views.reload();
    }
  };
  const saveView = (input: ViewInput) => views.mutate((list) => {
    const row = { ...input, id: `pending:${input.name}`, ownerId: "", version: 0, name: `${input.name} (${CARD_TEXT.saving})`, pending: CARD_TEXT.saving };
    return [...list, row];
  }, () => createView(baseUrl, token, input));

  return (
    <Box className="watch-shell" data-mantine-color-scheme="dark">
      <WatchMenu token={token} views={views.data ?? []} viewId={viewId} onPick={pick} onSave={() => setSaving(true)} onDelete={() => void remove()}
        onOpenTab={onOpenTab} onStatusPages={() => setPublishing(true)} onSettings={() => setSetting(true)} />
      <Stack gap={14} miw={0}>
      <Group justify="space-between" align="flex-start" wrap="wrap">
        <Stack gap={2}>
          <Title order={2} className="watch-heading">Overview</Title>
          <Text className="watch-sub">{[filter.environment || "All environments", status.data && utcStamp(status.data.asOf), every ? `checks every ${every} s` : "check interval unknown"].filter(Boolean).join(" · ")}</Text>
        </Stack>
        <Group gap={8} wrap="wrap">
          <Select aria-label="Overview time range" radius="xl" size="xs" w={130} allowDeselect={false} leftSection={<IconCalendar size={14} aria-hidden="true" />}
            data={[...TIME_RANGE_CHOICES]} value={filter.timeRange} onChange={(v) => { setCopied(false); if (v) setFilter((f) => ({ ...f, timeRange: v as TimeRange })); }} />
          <AppButton compact intent="secondary" className="watch-button watch-inline" leftSection={<IconLink size={14} aria-hidden="true" />} onClick={() => void share()}>{copied ? "Link copied" : "Share"}</AppButton>
        </Group>
      </Group>
      {views.error && <ErrorState problem={views.error} onRetry={views.reload} />}
      {failed !== undefined && <ProblemAlert problem={problemOf(failed)} onClose={() => setFailed(undefined)} />}
      <Grid key={turn} gap={14}>
        <Grid.Col span={{ base: 12, lg: 6 }}><ServiceStatusCard load={status} onOpen={() => setPublishing(true)} /></Grid.Col>
        {slots.errorBudget && <Grid.Col span={{ base: 12, sm: 6, lg: 3 }}>{slots.errorBudget(filter.timeRange)}</Grid.Col>}
        {slots.onCall && <Grid.Col span={{ base: 12, sm: 6, lg: 3 }}>{slots.onCall}</Grid.Col>}
        {slots.incidents && <Grid.Col span={{ base: 12, md: 6 }}>{slots.incidents}</Grid.Col>}
        <Grid.Col span={{ base: 12, md: 6 }}><LatencyCard token={token} baseUrl={baseUrl} range={filter.timeRange} serviceName={(filter.serviceIds ?? []).length === 1 ? filter.serviceIds[0]! : ""} /></Grid.Col>
        <Grid.Col span={12}><UptimeCard token={token} baseUrl={baseUrl} /></Grid.Col>
        <Grid.Col span={{ base: 12, md: 6 }}><RegionsCard token={token} baseUrl={baseUrl} onOpen={onOpenTab && (() => onOpenTab("health-diagnostics"))} /></Grid.Col>
        <Grid.Col span={{ base: 12, md: 6 }}><HotHostsCard token={token} baseUrl={baseUrl} onOpen={onOpenTab && (() => onOpenTab("servers-agents"))} /></Grid.Col>
      </Grid>
      {saving && <SaveView filter={filter} onClose={() => setSaving(false)} onSave={saveView} />}
      {publishing && <StatusPagesDialog token={token} baseUrl={baseUrl} onClose={() => setPublishing(false)} />}
      {setting && <OverviewSettingsDialog token={token} baseUrl={baseUrl} onClose={() => setSetting(false)} onSaved={() => { status.reload(); setTurn((n) => n + 1); }} />}
      </Stack>
    </Box>
  );
}
