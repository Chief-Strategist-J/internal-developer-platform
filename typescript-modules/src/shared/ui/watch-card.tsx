/**
 * Blueprint: the one card kit of every overview: card shell, summary card, grid and small parts.
 * Invariants: a card never shows another card's failure; missing data is never drawn as zero; times are UTC;
 * a card keeps its size while loading, empty or failed; an unconfirmed change is marked until the server answers.
 */
"use client";

import React, { useCallback, useEffect, useId, useRef, useState } from "react";
import { Badge, Box, Group, Paper, SimpleGrid, Skeleton, Stack, Text } from "@mantine/core";
import { IconAlertTriangle, IconCircleCheck, IconExternalLink, IconTrendingDown, IconTrendingUp } from "@tabler/icons-react";
import type { Result } from "../client-kernel/index";
import { CARD_HEIGHT, CARD_TEXT, LIST_HEIGHT, ROW_GAP, ROW_HEIGHT, ROW_LIMIT, STALE_INTERVALS, type CardSize } from "../constants/overview.constants";
import { CLUSTER_SELECT } from "../constants/system.constants";
import { httpError, problemFrom, type ProblemDetails } from "../errors/problem";
import { authHeaders } from "../utils.live";
import { fetchAllPages } from "../utils.pages";
import { problem, tone as plainTone, word } from "../utils.plain";
import { AppButton } from "./action-button";
import { EmptyState, ErrorState } from "./problem-alert";

export { STALE_INTERVALS };

/** The mark of a row the server has not confirmed yet. */
export const pendingMark = (row: object) => (row as { readonly pending?: string }).pending;

/** A change shown before the server confirms it; the rows it touches must carry a pending mark. */
export type Patch<T> = (data: T) => T;

export interface CardLoad<T> {
  readonly data?: T;
  readonly error?: ProblemDetails;
  readonly notConfigured?: boolean;
  readonly loading: boolean;
  readonly reload: () => void;
}

export interface LiveCard<T> extends CardLoad<T> {
  /** Shows `patch` at once, sends `work`, then reads again. A refused change is rolled back and thrown to the caller. */
  readonly mutate: (patch: Patch<T>, work: () => Promise<unknown>) => Promise<void>;
}

// Last answer per card, so a revisit or tab switch shows it while reading again. Keys carry the token.
const cache = new Map<string, unknown>();

interface State<T> { readonly key: string; readonly data?: T; readonly error?: ProblemDetails; readonly notConfigured?: boolean; readonly loading: boolean }

/** Loads one card. `key` names the read and its inputs. `every` returns how often to load again, in seconds. */
export function useCardLoad<T>(key: string, load: () => Promise<T>, every?: (data: T) => number | null | undefined): LiveCard<T> {
  const [state, setState] = useState<State<T>>();
  const [patches, setPatches] = useState<readonly Patch<T>[]>([]);
  const latest = useRef(0);
  const refresh = useCallback(async () => {
    const turn = ++latest.current;
    const cached = () => (cache.has(key) ? { data: cache.get(key) as T } : {});
    setState((last) => (last?.key === key ? { ...last, loading: true } : { key, ...cached(), loading: true }));
    try {
      const data = await load();
      if (turn !== latest.current) return;
      cache.set(key, data);
      setState({ key, data, loading: false });
    } catch (e) {
      if (turn !== latest.current) return;
      setState({ key, ...cached(), error: problemFrom(e), notConfigured: (e as { notConfigured?: boolean }).notConfigured ?? false, loading: false });
    }
  }, [key, load]);
  useEffect(() => {
    void refresh();
    return () => { latest.current++; };
  }, [refresh]);
  const reload = useCallback(() => void refresh(), [refresh]);
  const mutate = useCallback(async (patch: Patch<T>, work: () => Promise<unknown>) => {
    setPatches((all) => [...all, patch]);
    try {
      await work();
      await refresh();
    } finally {
      setPatches((all) => all.filter((p) => p !== patch));
    }
  }, [refresh]);
  const current: State<T> = state?.key === key ? state : { key, ...(cache.has(key) ? { data: cache.get(key) as T } : {}), loading: true };
  const data = current.data === undefined ? undefined : patches.reduce<T>((d, patch) => patch(d), current.data);
  const seconds = data === undefined ? undefined : every?.(data);
  useEffect(() => {
    if (!seconds) return;
    const timer = setInterval(reload, seconds * 1000);
    return () => clearInterval(timer);
  }, [seconds, reload]);
  const { error, notConfigured, loading } = current;
  return { ...(data === undefined ? {} : { data }), ...(error ? { error } : {}), ...(notConfigured ? { notConfigured } : {}), loading, reload, mutate };
}

const parts = (iso: string, options: Intl.DateTimeFormatOptions) => new Intl.DateTimeFormat("en-US", { timeZone: "UTC", hourCycle: "h23", ...options }).format(new Date(iso));
export const utcTime = (iso: string) => parts(iso, { hour: "2-digit", minute: "2-digit" });
export const utcDay = (iso: string) => parts(iso, { month: "short", day: "numeric" });
export const utcStamp = (iso: string) => `${parts(iso, { weekday: "short", month: "short", day: "numeric" })}, ${utcTime(iso)} UTC`;

export function isStale(asOf: string, intervalSeconds: number | null | undefined, now = Date.now()): boolean {
  return Boolean(intervalSeconds) && now - Date.parse(asOf) > STALE_INTERVALS * intervalSeconds! * 1000;
}

export type Tone = "green" | "yellow" | "red" | "blue" | "gray";

const TONE_ICON = { check: IconCircleCheck, warn: IconAlertTriangle, up: IconTrendingUp, down: IconTrendingDown } as const;

export function Pill({ tone, icon, children }: Readonly<{ tone: Tone; icon?: keyof typeof TONE_ICON | React.ReactNode; children: React.ReactNode }>) {
  const Icon = typeof icon === "string" && icon in TONE_ICON ? TONE_ICON[icon as keyof typeof TONE_ICON] : null;
  return (
    <Badge className="watch-pill" variant="light" color={tone} radius="xl" leftSection={Icon ? <Icon size={12} aria-hidden="true" /> : (icon as React.ReactNode)}>
      {children}
    </Badge>
  );
}

export interface WatchCardProps<T> {
  readonly title: string;
  readonly icon: React.ReactNode;
  readonly load: CardLoad<T>;
  readonly size?: CardSize;
  readonly sub?: (data: T) => React.ReactNode;
  readonly badge?: (data: T) => React.ReactNode;
  readonly asOf?: (data: T) => string;
  readonly stale?: (data: T) => boolean;
  /** The action that connects what is not configured. */
  readonly setUp?: { label: string; onClick: () => void };
  readonly children: (data: T) => React.ReactNode;
}

/** Header, sub line and freshness stamp keep their rows in every state, so nothing moves when data arrives. */
export function WatchCard<T>({ title, icon, load, size = "list", sub, badge, asOf, stale, setUp, children }: WatchCardProps<T>) {
  const heading = useId();
  const { data, error } = load;
  const stamp = data === undefined ? undefined : asOf?.(data);
  return (
    <Paper component="section" aria-labelledby={heading} aria-busy={load.loading} className="watch-card" h="100%" mih={CARD_HEIGHT[size]} style={{ display: "flex", flexDirection: "column" }}>
      <Group justify="space-between" wrap="nowrap" gap={8} mih={22}>
        <Group gap={8} wrap="nowrap" miw={0}>
          {icon}
          <Text id={heading} component="h3" className="watch-title">{title}</Text>
        </Group>
        {data !== undefined && badge?.(data)}
      </Group>
      {sub && <Text component="div" className="watch-sub" mt={2} mih={18}>{data !== undefined && sub(data)}</Text>}
      {error && !load.notConfigured && <Box mt={16}><ErrorState problem={error} onRetry={load.reload} retryLabel={`${CARD_TEXT.retry} ${title}`} /></Box>}
      {load.notConfigured ? (
        <Box mt={16}><EmptyState message={error && error.detail !== CARD_TEXT.notConfigured ? `${CARD_TEXT.notConfigured}: ${error.detail}` : CARD_TEXT.notConfigured} action={setUp} /></Box>
      ) : data !== undefined ? (
        <div className="watch-body">{children(data)}</div>
      ) : load.loading ? (
        <Stack gap={8} mt={14} style={{ flex: 1 }} role="status" aria-label={CARD_TEXT.loading(title)}>
          <Skeleton height={36} width="50%" />
          <Skeleton height={8} />
          <Skeleton style={{ flex: 1 }} />
          <Skeleton height={26} width="40%" radius="xl" />
        </Stack>
      ) : null}
      {asOf && (
        <Group gap={8} mt={12} mih={20} justify="flex-end">
          {stamp && stale?.(data!) && <Pill tone="yellow" icon="warn">{CARD_TEXT.stale}</Pill>}
          {stamp && <Text className="watch-sub">As of {utcTime(stamp)} UTC</Text>}
        </Group>
      )}
    </Paper>
  );
}

/** Turns an adapter's Result into the promise a card loads. */
export const unwrap = async <T,>(pending: Promise<Result<T, Error>>): Promise<T> => {
  const res = await pending;
  if (!res.success) throw res.error;
  return res.data;
};

export function OverviewGrid({ children }: Readonly<{ children: React.ReactNode }>) {
  return (
    <Box className="watch-page" data-mantine-color-scheme="dark">
      <SimpleGrid cols={{ base: 1, md: 2, xl: 3 }} spacing={16} verticalSpacing={16}>{children}</SimpleGrid>
    </Box>
  );
}

export function Hero({ value, caption }: Readonly<{ value: React.ReactNode; caption: string }>) {
  return (
    <Group gap={6} align="baseline">
      <Text className="watch-hero">{value}</Text>
      <Text className="watch-sub">{caption}</Text>
    </Group>
  );
}

export interface Segment { readonly label: string; readonly count: number; readonly tone: Tone }

/** One bar split by count, with its legend. Nothing is drawn when there is nothing to count. */
export function Segments({ parts }: Readonly<{ parts: readonly Segment[] }>) {
  const shown = parts.filter((p) => p.count > 0);
  if (shown.length === 0) return null;
  return (
    <>
      <div className="watch-segments" role="img" aria-label={shown.map((p) => `${p.label} ${p.count}`).join(", ")}>
        {shown.map((p) => <span key={p.label} style={{ flexGrow: p.count, background: `var(--mantine-color-${p.tone}-5)` }} />)}
      </div>
      <Group gap={12} mb={8}>
        {shown.map((p) => (
          <Group key={p.label} gap={6} wrap="nowrap">
            <Box w={6} h={6} style={{ background: `var(--mantine-color-${p.tone}-5)` }} />
            <Text className="watch-sub">{p.label} {p.count}</Text>
          </Group>
        ))}
      </Group>
    </>
  );
}

export interface Row { readonly key: string; readonly label: React.ReactNode; readonly note?: React.ReactNode; readonly value?: React.ReactNode }

export function ShortList({ rows, empty }: Readonly<{ rows: readonly Row[]; empty: string }>) {
  if (rows.length === 0) return <EmptyState message={empty} />;
  return (
    <Stack component="ul" gap={8} m={0} mb={12} p={0} style={{ listStyle: "none" }}>
      {rows.slice(0, ROW_LIMIT).map((r) => (
        <Group component="li" key={r.key} justify="space-between" wrap="nowrap" gap={8}>
          <Box miw={0}>
            <Text component="div" className="watch-row" truncate>{r.label}</Text>
            {r.note && <Text component="div" className="watch-sub" truncate>{r.note}</Text>}
          </Box>
          {r.value !== undefined && <Text component="div" className="watch-row">{r.value}</Text>}
        </Group>
      ))}
      {rows.length > ROW_LIMIT && <Text component="li" className="watch-sub">{rows.length - ROW_LIMIT} more</Text>}
    </Stack>
  );
}

export function CardButton({ onClick, children }: Readonly<{ onClick: () => void; children: React.ReactNode }>) {
  return <AppButton compact intent="secondary" className="watch-button" onClick={onClick}>{children}</AppButton>;
}

export function countBy<T>(items: readonly T[], key: (item: T) => string): Map<string, number> {
  const counts = new Map<string, number>();
  for (const item of items) counts.set(key(item), (counts.get(key(item)) ?? 0) + 1);
  return counts;
}

export interface OverviewPageProps {
  token: string;
  baseUrl: string;
  /** Opens a side menu screen; the page's own id opens its console. */
  open: (featureId: string) => void;
}

const GOOD = /^(connected|available|applied|converged|enrolled|completed|reachable)$/i;
const WAITING = /pending|await|paus|draft|progress|sync|request|plan|queued|abort|rolling|validat|routing|analy|promot/i;

export function stateTone(state: string): Tone {
  if (GOOD.test(state)) return "green";
  const found = plainTone(state);
  return found === "gray" && WAITING.test(state) ? "yellow" : found;
}

/** "3 of 4", or just "0" when there is nothing to count. */
export const ratio = (some: number, all: number) => (all ? `${some} of ${all}` : "0");

/** The cluster the platform deploys to, as listed by the platform itself. */
export async function platformCluster(token: string, baseUrl: string): Promise<string> {
  const { response, body } = await fetchAllPages(`${baseUrl}${CLUSTER_SELECT.path}`, { headers: authHeaders(token), cache: "no-store" });
  if (!response.ok) throw httpError(response.status, body, body?.detail ?? problem(response.status));
  const rows: { id: string; platform?: boolean }[] = Array.isArray(body?.data) ? body.data : body?.data?.items ?? [];
  const found = rows.find((r) => r.platform === true);
  if (!found) throw Object.assign(new Error(CLUSTER_SELECT.noTarget), { notConfigured: true });
  return found.id;
}

const TONE_ORDER: readonly Tone[] = ["red", "yellow", "blue", "gray", "green"];

export interface SummaryItem {
  readonly key?: string;
  readonly name: string;
  readonly detail?: string;
  readonly value?: React.ReactNode;
  /** State of the row. A raw server code is worded and coloured here; with `tone` it is shown as given. */
  readonly state?: string;
  readonly tone?: Tone;
}

export interface Summary {
  /** Absent when the card has no list. */
  readonly items?: readonly SummaryItem[];
  /** What the headline counts. */
  readonly unit: string;
  /** Defaults to the number of items. */
  readonly headline?: string;
  /** States to count when they are not one per item. */
  readonly states?: readonly string[];
}

const shown = (state: string, tone?: Tone) => (tone ? { state, tone } : { state: word(state), tone: stateTone(state) });

export function groupStates(items: readonly { readonly state?: string; readonly tone?: Tone }[]) {
  const groups = new Map<string, { state: string; tone: Tone; count: number }>();
  for (const item of items) {
    if (!item.state) continue;
    const { state, tone } = shown(item.state, item.tone);
    groups.set(state, { state, tone, count: (groups.get(state)?.count ?? 0) + 1 });
  }
  return [...groups.values()].sort((a, b) => TONE_ORDER.indexOf(a.tone) - TONE_ORDER.indexOf(b.tone));
}

export interface SummaryCardProps {
  readonly title: string;
  readonly icon: React.ReactNode;
  readonly sub?: string;
  readonly token: string;
  readonly baseUrl: string;
  /** Module-level function, so the card loads once per token. */
  readonly load: (token: string, baseUrl: string) => Promise<Summary>;
  /** What is missing when the list is empty. */
  readonly empty?: string;
  readonly action: string;
  readonly onAction: () => void;
}

const dot = (tone: Tone) => `var(--mantine-color-${tone}-${tone === "gray" ? 5 : 4})`;
const rank = (item: SummaryItem) => TONE_ORDER.indexOf(item.tone ?? "gray");

/** Headline count, state pills, segment bar, short list and one action over a single read. */
export function SummaryCard({ title, icon, sub, token, baseUrl, load, empty, action, onAction }: Readonly<SummaryCardProps>) {
  const read = useCallback(async () => ({ ...(await load(token, baseUrl)), asOf: new Date().toISOString() }), [load, token, baseUrl]);
  const state = useCardLoad([title, String(load), baseUrl, token].join("|"), read);
  return (
    <WatchCard title={title} icon={icon} load={state} asOf={(d) => d.asOf} setUp={{ label: action, onClick: onAction }} {...(sub ? { sub: () => sub } : {})}>
      {({ items, unit, headline, states }) => {
        const groups = groupStates(states ? states.map((s) => ({ state: s })) : items ?? []);
        const rows = [...(items ?? [])].sort((a, b) => rank(a) - rank(b)).slice(0, ROW_LIMIT);
        return (
          <>
            <Group gap={8} align="baseline">
              <Text className="watch-hero">{headline ?? items?.length}</Text>
              <Text className="watch-sub">{unit}</Text>
            </Group>
            <Box className="watch-segments" aria-hidden="true">
              {groups.length === 0
                ? <span style={{ background: "var(--border-subtle)" }} />
                : groups.map((g) => <span key={g.state} title={`${g.state}: ${g.count}`} style={{ flex: g.count, background: dot(g.tone) }} />)}
            </Box>
            <Group gap={6} mb={10} mih={22}>
              {groups.map((g) => <Pill key={g.state} tone={g.tone}>{`${g.state} ${g.count}`}</Pill>)}
            </Group>
            <Box mih={LIST_HEIGHT} mb={14}>
              {items?.length === 0 ? <EmptyState message={empty ?? CARD_TEXT.noneYet(unit)} /> : (
                <Box component="ul" aria-label={title} m={0} p={0} style={{ listStyle: "none", display: "flex", flexDirection: "column", gap: ROW_GAP }}>
                  {rows.map((item, i) => {
                    const row = item.state ? shown(item.state, item.tone) : undefined;
                    return (
                      <Group component="li" key={item.key ?? `${item.name}:${i}`} gap={8} mih={ROW_HEIGHT} wrap="nowrap" className="watch-row">
                        <Text className="watch-row" truncate style={{ flex: 1 }} title={item.name}>{item.name}</Text>
                        {item.detail && <Text className="watch-row" c="dimmed" truncate>{item.detail}</Text>}
                        {row && <Pill tone={row.tone}>{row.state}</Pill>}
                        {item.value !== undefined && <Text className="watch-row" c="dimmed">{item.value}</Text>}
                      </Group>
                    );
                  })}
                </Box>
              )}
            </Box>
            <AppButton compact intent="secondary" className="watch-button" mt="auto" leftSection={<IconExternalLink size={14} aria-hidden="true" />} onClick={onAction}>{action}</AppButton>
          </>
        );
      }}
    </WatchCard>
  );
}
