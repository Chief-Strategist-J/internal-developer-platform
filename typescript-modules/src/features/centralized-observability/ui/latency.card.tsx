/**
 * Blueprint: latency card: p50, p95 and p99 of the mesh with the SLO line and deployment markers.
 * Invariants: gaps stay gaps; without a histogram it says so, never 0 ms.
 */
"use client";

import { useCallback } from "react";
import { Box, Group, Stack, Text } from "@mantine/core";
import { IconStopwatch } from "@tabler/icons-react";
import { Pill, useCardLoad, utcStamp, utcTime, WatchCard } from "../../../shared/ui/watch-card";
import { getLatency } from "../adapter/overview.adapter";
import { formatMs, linePath, niceMax, type LatencySummary, type TimeRange } from "../models/overview.model";

const WIDTH = 600;
const HEIGHT = 160;
const SERIES = [
  { key: "p99Ms", label: "p99", color: "var(--mantine-color-violet-2)", dash: "3 3" },
  { key: "p95Ms", label: "p95", color: "var(--mantine-color-blue-4)", dash: undefined },
  { key: "p50Ms", label: "p50", color: "var(--mantine-color-teal-6)", dash: undefined }
] as const;

const at = (left: number, top: number) => ({ position: "absolute" as const, left: `${left}%`, top });

export function LatencyBody({ data }: Readonly<{ data: LatencySummary }>) {
  const values = (data.points ?? []).flatMap((p) => SERIES.map((s) => p[s.key])).filter((v): v is number => v !== null);
  if (values.length === 0) return <Text size="sm" c="dimmed">No latency histogram configured.</Text>;
  const max = niceMax(Math.max(...values, data.thresholdMs ?? 0));
  const first = Date.parse(data.points[0]!.at);
  const span = Date.parse(data.points[(data.points ?? []).length - 1]!.at) - first || 1;
  const y = (v: number) => HEIGHT - (v / max) * HEIGHT;
  const now = (key: (typeof SERIES)[number]["key"]) => formatMs(data.points.findLast((p) => p[key] !== null)?.[key]);
  const delta = data.deltaPercent;
  return (
    <Stack gap={8}>
      <Group gap={8} align="center">
        <Text className="watch-hero">{formatMs(data.medianP95Ms)}</Text>
        {delta !== null && <Pill tone={delta > 0 ? "red" : "green"} icon={delta > 0 ? "up" : "down"}>{`${Math.abs(delta).toFixed(1)}% ${delta > 0 ? "slower" : "faster"}`}</Pill>}
        <Text className="watch-sub">median p95{delta === null ? "" : ` · vs prior ${data.range}`}</Text>
      </Group>
      <Box className="watch-chart">
        <Box className="watch-axis">
          {[3, 2, 1, 0].map((i) => <span key={i}>{formatMs((max * i) / 3)}</span>)}
        </Box>
        <Box pos="relative" miw={0} pt={18}>
          <svg viewBox={`0 0 ${WIDTH} ${HEIGHT}`} width="100%" height={HEIGHT} preserveAspectRatio="none" role="img"
            aria-label={`Latency, median p95 ${formatMs(data.medianP95Ms)}, axis up to ${formatMs(max)}`} style={{ display: "block", overflow: "visible" }}>
            {[0, 1, 2, 3].map((i) => <line key={i} x1={0} x2={WIDTH} y1={(HEIGHT * i) / 3} y2={(HEIGHT * i) / 3} stroke="var(--border-subtle)" vectorEffect="non-scaling-stroke" />)}
            {data.thresholdMs !== null && <line x1={0} x2={WIDTH} y1={y(data.thresholdMs)} y2={y(data.thresholdMs)} stroke="var(--text-muted)" vectorEffect="non-scaling-stroke" />}
            {(data.changes ?? []).map((c) => {
              const x = ((Date.parse(c.occurredAt) - first) / span) * WIDTH;
              return <line key={`${c.occurredAt}${c.summary}`} x1={x} x2={x} y1={0} y2={HEIGHT} stroke="var(--text-muted)" vectorEffect="non-scaling-stroke"><title>{`${c.kind}: ${c.summary}, ${utcStamp(c.occurredAt)}`}</title></line>;
            })}
            {SERIES.map((s) => (
              <path key={s.key} d={linePath((data.points ?? []).map((p) => p[s.key]), max, WIDTH, HEIGHT)} fill="none" stroke={s.color} strokeWidth={1.5} strokeDasharray={s.dash} vectorEffect="non-scaling-stroke" />
            ))}
          </svg>
          {(data.changes ?? []).map((c) => (
            <Text key={`${c.occurredAt}${c.summary}`} className="watch-tag" style={at(Math.min(((Date.parse(c.occurredAt) - first) / span) * 100, 75), 0)}>{c.summary}</Text>
          ))}
          {data.thresholdMs !== null && <Text className="watch-tag" style={at(8, 18 + y(data.thresholdMs) - 2)}>SLO {formatMs(data.thresholdMs)}</Text>}
          <Group justify="space-between" mt={4}>
            {[0, 1, 2, 3, 4].map((i) => <Text key={i} className="watch-sub">{utcTime(new Date(first + (span * i) / 4).toISOString())}</Text>)}
          </Group>
        </Box>
      </Box>
      <Group gap={12}>
        {SERIES.map((s) => (
          <Group key={s.label} gap={6} wrap="nowrap">
            <Box w={10} style={{ borderTop: `2px ${s.dash ? "dotted" : "solid"} ${s.color}` }} />
            <Text className="watch-sub">{s.label} {now(s.key)} now</Text>
          </Group>
        ))}
        {data.serviceName && !data.changesAvailable && <Text className="watch-sub">Deployments could not be read</Text>}
      </Group>
    </Stack>
  );
}

export function LatencyCard({ token, baseUrl, range, serviceName }: Readonly<{ token: string; baseUrl: string; range: TimeRange; serviceName: string }>) {
  const load = useCardLoad(["latency.card:1", baseUrl, token, range, serviceName].join("|"), useCallback(() => getLatency(baseUrl, token, range, serviceName), [baseUrl, token, range, serviceName]));
  return (
    <WatchCard size="tall"
      title="Latency"
      icon={<IconStopwatch size={16} color="var(--mantine-color-pink-4)" aria-hidden="true" />}
      load={load}
      sub={(d) => `${d.serviceName || "All mesh services"} · all requests · last ${d.range}, times in UTC`}
      asOf={(d) => d.asOf}
    >
      {(d) => <LatencyBody data={d} />}
    </WatchCard>
  );
}
