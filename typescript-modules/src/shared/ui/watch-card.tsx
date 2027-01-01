/**
 * Blueprint: the card shell of the reliability overview: its own load, error, retry and freshness stamp.
 * Invariants: a card never shows another card's failure; missing data is never drawn as zero; times are UTC.
 */
"use client";

import React, { useCallback, useEffect, useId, useState } from "react";
import { Badge, Group, Paper, Skeleton, Stack, Text } from "@mantine/core";
import { IconAlertTriangle, IconCircleCheck, IconTrendingDown, IconTrendingUp } from "@tabler/icons-react";
import type { ProblemDetails } from "../errors/problem";
import { AppButton } from "./action-button";
import { ProblemAlert } from "./problem-alert";

/** A card's data is stale after this many missed check intervals. */
export const STALE_INTERVALS = 2;

export interface CardLoad<T> {
  readonly data?: T;
  readonly error?: ProblemDetails;
  readonly notConfigured?: boolean;
  readonly loading: boolean;
  readonly reload: () => void;
}

interface Failure { readonly problem?: ProblemDetails; readonly notConfigured?: boolean; readonly status?: number; readonly message?: string }

/** Loads one card. `every` returns how often to load again, in seconds, when the data says so. */
export function useCardLoad<T>(load: () => Promise<T>, every?: (data: T) => number | null | undefined): CardLoad<T> {
  const [state, setState] = useState<Omit<CardLoad<T>, "reload">>({ loading: true });
  const [turn, setTurn] = useState(0);
  const reload = useCallback(() => setTurn((n) => n + 1), []);
  useEffect(() => { setState({ loading: true }); }, [load]);
  useEffect(() => {
    let live = true;
    load().then(
      (data) => { if (live) setState({ data, loading: false }); },
      (e: Failure) => {
        if (!live) return;
        const error = e.problem ?? { detail: e.message ?? String(e), ...(e.status ? { status: e.status } : {}) };
        setState((last) => ({ ...(last.data === undefined ? {} : { data: last.data }), error, notConfigured: e.notConfigured ?? false, loading: false }));
      }
    );
    return () => { live = false; };
  }, [load, turn]);
  const seconds = state.data === undefined ? undefined : every?.(state.data);
  useEffect(() => {
    if (!seconds) return;
    const timer = setInterval(reload, seconds * 1000);
    return () => clearInterval(timer);
  }, [seconds, reload]);
  return { ...state, reload };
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
  readonly sub?: (data: T) => React.ReactNode;
  readonly badge?: (data: T) => React.ReactNode;
  readonly asOf?: (data: T) => string;
  readonly stale?: (data: T) => boolean;
  readonly children: (data: T) => React.ReactNode;
}

export function WatchCard<T>({ title, icon, load, sub, badge, asOf, stale, children }: WatchCardProps<T>) {
  const heading = useId();
  const { data } = load;
  const stamp = data === undefined ? undefined : asOf?.(data);
  return (
    <Paper component="section" aria-labelledby={heading} aria-busy={load.loading} className="watch-card" h="100%">
      <Group justify="space-between" align="flex-start" wrap="nowrap" gap={8}>
        <Stack gap={2} miw={0}>
          <Group gap={8} wrap="nowrap">
            {icon}
            <Text id={heading} component="h3" className="watch-title">{title}</Text>
          </Group>
          {data !== undefined && sub && <Text className="watch-sub">{sub(data)}</Text>}
        </Stack>
        {data !== undefined && badge?.(data)}
      </Group>
      {load.notConfigured ? (
        <Text size="sm" c="dimmed" mt={16}>Not configured</Text>
      ) : load.error ? (
        <Stack gap={8} mt={16}>
          <ProblemAlert problem={load.error} actions={<AppButton compact intent="secondary" aria-label={`Retry ${title}`} onClick={load.reload}>Retry</AppButton>} />
        </Stack>
      ) : null}
      {data !== undefined ? (
        <>
          <div className="watch-body">{children(data)}</div>
          {stamp && (
            <Group gap={8} mt={12} justify="flex-end">
              {stale?.(data) && <Pill tone="yellow" icon="warn">Stale</Pill>}
              <Text className="watch-sub">As of {utcTime(stamp)} UTC</Text>
            </Group>
          )}
        </>
      ) : load.loading ? (
        <Stack gap={8} mt={16} role="status" aria-label={`Loading ${title}`}>
          <Skeleton height={28} width="50%" />
          <Skeleton height={8} />
          <Skeleton height={80} />
        </Stack>
      ) : null}
    </Paper>
  );
}
