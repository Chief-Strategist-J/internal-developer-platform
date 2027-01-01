/**
 * Blueprint: the reliability overview: header with time range, saved views and share link, then the cards.
 * Invariants: cards of other features arrive as slots; the link carries names and ids only.
 */
"use client";

import { useCallback, useEffect, useState, type ReactNode } from "react";
import { Grid, Group, Modal, Select, Stack, Switch, Text, TextInput, Title } from "@mantine/core";
import { IconCalendar, IconDeviceFloppy, IconLink, IconSettings, IconTrash } from "@tabler/icons-react";
import { FieldProblem } from "../../../shared/errors/problem";
import { AppButton } from "../../../shared/ui/action-button";
import { ProblemAlert } from "../../../shared/ui/problem-alert";
import { useCardLoad, utcStamp } from "../../../shared/ui/watch-card";
import { createView, deleteView, listViews } from "../adapter/overview.adapter";
import { problemOf } from "../adapter/monitoring.adapter";
import { DEFAULT_RANGE, filterFromSearch, filterParams, TIME_RANGE_CHOICES, type OverviewFilter, type TimeRange } from "../models/overview.model";
import { HotHostsCard } from "./hot-hosts.card";
import { OverviewSettingsDialog } from "./overview-settings";
import { ServiceStatusCard } from "./service-status.card";
import { UptimeCard } from "./uptime.card";

export interface OverviewSlots {
  readonly errorBudget?: (range: TimeRange) => ReactNode;
  readonly onCall?: ReactNode;
  readonly incidents?: ReactNode;
}

const EMPTY: OverviewFilter = { environment: "", cluster: "", serviceIds: [], timeRange: DEFAULT_RANGE };

function SaveView({ token, baseUrl, filter, onClose, onSaved }: Readonly<{ token: string; baseUrl: string; filter: OverviewFilter; onClose: () => void; onSaved: () => void }>) {
  const [name, setName] = useState("");
  const [shared, setShared] = useState(false);
  const [busy, setBusy] = useState(false);
  const [refused, setRefused] = useState<FieldProblem>();
  const save = async () => {
    setBusy(true);
    setRefused(undefined);
    try {
      await createView(baseUrl, token, { ...filter, name: name.trim(), scope: shared ? "tenant" : "private", pinnedCards: [] });
      onSaved();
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
  const [turn, setTurn] = useState(0);
  const [copied, setCopied] = useState(false);
  const [now, setNow] = useState("");
  const [failed, setFailed] = useState<unknown>();
  useEffect(() => {
    setFilter(filterFromSearch(window.location.search));
    setNow(new Date().toISOString());
  }, []);
  const views = useCardLoad(useCallback(() => listViews(baseUrl, token), [baseUrl, token]));
  const view = views.data?.find((v) => v.id === viewId);
  const share = async () => {
    await navigator.clipboard.writeText(`${window.location.origin}${window.location.pathname}?${filterParams(filter)}#centralized-observability`);
    setCopied(true);
  };
  const remove = async () => {
    if (!view) return;
    try {
      await deleteView(baseUrl, token, view);
      setViewId("");
      setFailed(undefined);
    } catch (e) {
      setFailed(e);
    }
    views.reload();
  };

  return (
    <Stack gap={16}>
      <Group justify="space-between" align="flex-start" wrap="wrap">
        <Stack gap={2}>
          <Title order={2} fw={500}>Overview</Title>
          <Text className="watch-sub">{[filter.environment, now && utcStamp(now)].filter(Boolean).join(" · ")}</Text>
        </Stack>
        <Group gap={8} wrap="wrap">
          {Boolean(views.data?.length) && (
            <Select aria-label="Saved view" placeholder="Saved views" radius="xl" w={180} clearable value={viewId || null}
              data={(views.data ?? []).map((v) => ({ value: v.id, label: v.name }))}
              onChange={(id) => {
                setViewId(id ?? "");
                const next = views.data?.find((v) => v.id === id);
                setFilter(next ? { environment: next.environment, cluster: next.cluster, serviceIds: next.serviceIds, timeRange: next.timeRange } : EMPTY);
              }} />
          )}
          {view && <AppButton compact intent="secondary" className="watch-button" leftSection={<IconTrash size={14} aria-hidden="true" />} confirmMessage={`Delete the saved view ${view.name}.`} confirmLabel="Delete" onClick={() => void remove()}>Delete view</AppButton>}
          <AppButton compact intent="secondary" className="watch-button" leftSection={<IconDeviceFloppy size={14} aria-hidden="true" />} onClick={() => setSaving(true)}>Save view</AppButton>
          <AppButton compact intent="secondary" className="watch-button" leftSection={<IconSettings size={14} aria-hidden="true" />} onClick={() => setSetting(true)}>Settings</AppButton>
          <Select aria-label="Overview time range" radius="xl" w={140} allowDeselect={false} leftSection={<IconCalendar size={14} aria-hidden="true" />}
            data={[...TIME_RANGE_CHOICES]} value={filter.timeRange} onChange={(v) => { setCopied(false); if (v) setFilter((f) => ({ ...f, timeRange: v as TimeRange })); }} />
          <AppButton compact intent="secondary" className="watch-button" leftSection={<IconLink size={14} aria-hidden="true" />} onClick={() => void share()}>{copied ? "Link copied" : "Share"}</AppButton>
        </Group>
      </Group>
      {views.error && <ProblemAlert problem={views.error} actions={<AppButton compact intent="secondary" onClick={views.reload}>Retry</AppButton>} />}
      {failed !== undefined && <ProblemAlert problem={problemOf(failed)} onClose={() => setFailed(undefined)} />}
      <Grid key={turn} gap={16}>
        <Grid.Col span={{ base: 12, lg: 6 }}><ServiceStatusCard token={token} baseUrl={baseUrl} onOpen={onOpenTab && (() => onOpenTab("health-diagnostics"))} /></Grid.Col>
        {slots.errorBudget && <Grid.Col span={{ base: 12, sm: 6, lg: 3 }}>{slots.errorBudget(filter.timeRange)}</Grid.Col>}
        {slots.onCall && <Grid.Col span={{ base: 12, sm: 6, lg: 3 }}>{slots.onCall}</Grid.Col>}
        {slots.incidents && <Grid.Col span={{ base: 12, md: 6 }}>{slots.incidents}</Grid.Col>}
        <Grid.Col span={12}><UptimeCard token={token} baseUrl={baseUrl} /></Grid.Col>
        <Grid.Col span={{ base: 12, md: 6 }}><HotHostsCard token={token} baseUrl={baseUrl} onOpen={onOpenTab && (() => onOpenTab("servers-agents"))} /></Grid.Col>
      </Grid>
      {saving && <SaveView token={token} baseUrl={baseUrl} filter={filter} onClose={() => setSaving(false)} onSaved={views.reload} />}
      {setting && <OverviewSettingsDialog token={token} baseUrl={baseUrl} onClose={() => setSetting(false)} onSaved={() => setTurn((n) => n + 1)} />}
    </Stack>
  );
}
