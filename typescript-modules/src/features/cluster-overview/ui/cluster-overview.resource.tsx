"use client";

import React, { useCallback, useEffect, useRef, useState } from "react";
import { Alert, Badge, Group, Progress, Stack, Table, Text } from "@mantine/core";
import { THEME_STATUS_COLOR, UI_SPACE } from "../../../shared/theme/theme";
import { AppButton } from "../../../shared/ui/action-button";
import { AppSwitch } from "../../../shared/ui/inputs";
import { InfoHint } from "../../../shared/ui/info-hint";
import { SectionHeader } from "../../../shared/ui/section-header";
import { TableSkeleton } from "../../../shared/ui/shimmer";
import { NoticeAlert, type NoticeLike } from "../../../shared/ui/problem-alert";
import type { ClusterResult } from "../adapter/cluster-overview.adapter";
import { noticeOf } from "../controller/cluster-management.helpers";
import { AUTO_REFRESH_INTERVAL_MS, DESCRIPTIONS, PAGE_SIZE, TEXT, type DescriptionKey } from "../constants/cluster-overview.constants";
import { hasMoreRows, mergePages, pageCount, paginate, shouldPoll, toneFor, usageTone } from "../controller/cluster-overview.helpers";
import type { ListWire } from "../models/cluster-overview.model";

export interface ResourceState<T> { data: T | null; problem: string; notice: NoticeLike | null; loading: boolean; updated: string; reload: () => void; loadMore: () => void }

/** `key` identifies the query (token, namespace, ...): a new key reloads. Loads on mount, reloads on demand, and optionally polls; polling stops on unmount and while the page is hidden. `load(cursor)` fetches the page after `cursor`. */
export function useResource<T>(load: (cursor?: string) => Promise<ClusterResult<T>>, autoRefresh: boolean, key: string): ResourceState<T> {
  const [data, setData] = useState<T | null>(null);
  const [problem, setProblem] = useState("");
  const [notice, setNotice] = useState<NoticeLike | null>(null);
  const [loading, setLoading] = useState(false);
  const [updated, setUpdated] = useState("");
  const mounted = useRef(true);
  const loader = useRef(load);
  loader.current = load;
  const latest = useRef<T | null>(null);
  const requestId = useRef(0);
  const inFlight = useRef(false);
  const pagedFurther = useRef(false);

  // A newer request supersedes an older one: only the newest response is applied, so a slow answer for an old key never overwrites a new one.
  const fetchPage = useCallback(async (cursor?: string) => {
    const id = ++requestId.current;
    inFlight.current = true;
    setLoading(true);
    const res = await loader.current(cursor);
    if (!mounted.current || id !== requestId.current) return;
    inFlight.current = false;
    if (res.ok) {
      const next = cursor && latest.current !== null ? mergePages(latest.current, res.data) : res.data;
      latest.current = next;
      pagedFurther.current = Boolean(cursor);
      setData(next); setProblem(""); setNotice(null); setUpdated(TEXT.refreshed);
    } else { setProblem(res.problem); setNotice(noticeOf(res)); setUpdated(""); }
    setLoading(false);
  }, []);

  useEffect(() => { mounted.current = true; latest.current = null; pagedFurther.current = false; void fetchPage(); return () => { mounted.current = false; }; }, [fetchPage, key]);
  useEffect(() => {
    if (!autoRefresh) return;
    // Skips a tick while a request is still running, and while extra pages are loaded (a refresh would drop them).
    const timer = setInterval(() => {
      if (inFlight.current || pagedFurther.current) return;
      if (shouldPoll({ enabled: autoRefresh, mounted: mounted.current, hidden: document.hidden })) void fetchPage();
    }, AUTO_REFRESH_INTERVAL_MS);
    return () => clearInterval(timer);
  }, [autoRefresh, fetchPage]);
  const loadMore = () => { const cursor = (latest.current as Partial<ListWire<unknown>> | null)?.nextCursor; if (cursor) void fetchPage(cursor); };
  return { data, problem, notice, loading, updated, reload: () => { pagedFurther.current = false; void fetchPage(); }, loadMore };
}

export function Hint({ id, subject }: { id: DescriptionKey; subject: string }) { return <InfoHint subject={subject} text={DESCRIPTIONS[id]} />; }

export function TitleWithHint({ title, hint }: { title: string; hint: DescriptionKey }) {
  return <Group component="span" gap={4} wrap="nowrap" style={{ display: "inline-flex" }}>{title}<Hint id={hint} subject={title} /></Group>;
}

export function StatusBadge({ status, label }: { status: string; label?: string }) {
  return <Badge size="sm" variant="light" color={toneFor(status)}>{label ?? status}</Badge>;
}

/** Bar with the numbers beside it, so the value never depends on colour. */
export function UsageBar({ label, pct, text }: { label: string; pct: number; text: string }) {
  return (
    <Stack gap={2}>
      <Text size="xs" className="tabular-nums">{label}: {text} ({pct}%)</Text>
      <Progress value={pct} color={usageTone(pct)} size="sm" aria-label={`${label} ${pct}%`} />
    </Stack>
  );
}

export interface Column<R> { header: string; hint?: DescriptionKey; cell: (row: R) => React.ReactNode; align?: "right" }

export function DataTable<R>({ caption, columns, rows, rowKey }: { caption: string; columns: Column<R>[]; rows: readonly R[]; rowKey: (row: R) => string }) {
  const [page, setPage] = useState(0);
  const pages = pageCount(rows.length, PAGE_SIZE);
  const current = Math.min(page, pages - 1);
  return (
    <Stack gap={4}>
      <Table.ScrollContainer minWidth={720}>
        <Table striped highlightOnHover fz="sm" verticalSpacing={8}>
          <Table.Caption>{caption}</Table.Caption>
          <Table.Thead>
            <Table.Tr>
              {columns.map((c) => (
                <Table.Th key={c.header} scope="col" ta={c.align}>{c.hint ? <TitleWithHint title={c.header} hint={c.hint} /> : c.header}</Table.Th>
              ))}
            </Table.Tr>
          </Table.Thead>
          <Table.Tbody>
            {paginate(rows, current, PAGE_SIZE).map((row) => (
              <Table.Tr key={rowKey(row)}>{columns.map((c) => <Table.Td key={c.header} ta={c.align}>{c.cell(row)}</Table.Td>)}</Table.Tr>
            ))}
          </Table.Tbody>
        </Table>
      </Table.ScrollContainer>
      {pages > 1 && (
        <Group gap={8} justify="flex-end">
          <AppButton compact intent="secondary" disabled={current === 0} onClick={() => setPage(current - 1)}>{TEXT.previous}</AppButton>
          <Text size="sm" className="tabular-nums" aria-live="polite">{current + 1} / {pages}</Text>
          <AppButton compact intent="secondary" disabled={current >= pages - 1} onClick={() => setPage(current + 1)}>{TEXT.next}</AppButton>
        </Group>
      )}
    </Stack>
  );
}

/** Section with title, info icon, refresh, optional auto refresh and the loading, error, partial and empty states. */
export function ResourceSection<T>({ title, hint, resource, actions, children, rowsOf, auto, emptyText }: {
  title: string; hint: DescriptionKey; resource: ResourceState<T>; actions?: React.ReactNode; emptyText?: string;
  children: (data: T) => React.ReactNode; rowsOf?: (data: T) => number; auto?: { value: boolean; onChange: (v: boolean) => void };
}) {
  const { data, problem, notice, loading, updated, reload, loadMore } = resource;
  const list = data as unknown as Partial<ListWire<unknown>> | null;
  const partial = Boolean(list?.partial) || Boolean((data as { partial?: boolean } | null)?.partial);
  const empty = data !== null && rowsOf !== undefined && rowsOf(data) === 0;
  return (
    <Stack gap={8}>
      <SectionHeader
        title={title}
        count={data && rowsOf ? rowsOf(data) : undefined}
        badge={<Hint id={hint} subject={title} />}
        actions={
          <>
            {actions}
            {auto && <AppSwitch label={TEXT.autoRefresh} checked={auto.value} onChange={(e) => auto.onChange(e.currentTarget.checked)} />}
            <AppButton compact intent="secondary" loading={loading} onClick={reload}>{TEXT.refresh}</AppButton>
          </>
        }
      />
      <Text size="xs" c="dimmed" role="status" aria-live="polite">{updated}</Text>
      {problem && <NoticeAlert notice={notice ?? { ok: false, text: problem }} />}
      {partial && <Alert color={THEME_STATUS_COLOR.pending} role="status">{TEXT.partial}</Alert>}
      {list?.truncated && <Alert color={THEME_STATUS_COLOR.pending} role="status">{TEXT.truncated}</Alert>}
      {hasMoreRows(list) && !list?.truncated && <Alert color={THEME_STATUS_COLOR.pending} role="status">{TEXT.moreRows}</Alert>}
      {list?.hasMore && list.nextCursor && <Group justify="flex-end" wrap="wrap"><AppButton compact intent="secondary" loading={loading} onClick={loadMore}>{TEXT.loadMore}</AppButton></Group>}
      {loading && !data && <TableSkeleton rows={4} columns={4} />}
      {empty ? <Alert variant="light" color={THEME_STATUS_COLOR.neutral}>{emptyText ?? TEXT.noRows}</Alert> : data && children(data)}
    </Stack>
  );
}
