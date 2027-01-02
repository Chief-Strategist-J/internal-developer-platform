/**
 * Blueprint: 90 day uptime card: one bar per UTC day per service, from the daily health check rollups.
 * Invariants: a day without checks is gray, never green; uptime without data reads Unknown.
 */
"use client";

import { useCallback, useState } from "react";
import { Box, Group, Stack, Text } from "@mantine/core";
import { IconCalendarStats, IconList } from "@tabler/icons-react";
import { AppButton } from "../../../shared/ui/action-button";
import { UPTIME_PREVIEW } from "../../../shared/constants/overview.constants";
import { Pill, useCardLoad, utcDay, WatchCard } from "../../../shared/ui/watch-card";
import { getUptime } from "../adapter/overview.adapter";
import { downtimeOf, formatDowntime, type DayStatus, type UptimeService, type UptimeSummary } from "../models/overview.model";

/** Services shown before "View all". */
const DAY: Record<DayStatus, { label: string; color: string }> = {
  UP: { label: "Up", color: "var(--mantine-color-green-8)" },
  SLOW: { label: "Slow", color: "var(--mantine-color-yellow-5)" },
  DOWN: { label: "Down", color: "var(--mantine-color-red-5)" },
  NO_DATA: { label: "No data", color: "var(--border-input)" }
};

function Bars({ service, days }: Readonly<{ service: UptimeService; days: number }>) {
  const uptime = service.uptimePercent === null ? "Unknown" : `${service.uptimePercent.toFixed(3)}%`;
  const down = downtimeOf(service);
  const coverage = service.observedDays < days ? ` · ${service.observedDays} of ${days} days observed` : "";
  return (
    <Box component="li">
      <Group justify="space-between" wrap="nowrap">
        <Group gap={8} wrap="nowrap" miw={0}>
          <Text className="watch-row" truncate>{service.name}</Text>
          <Text className="watch-sub">{service.observedDays === 0 ? "no checks" : formatDowntime(down)}{coverage}</Text>
        </Group>
        <Text className="watch-row" fw={600}>{uptime}</Text>
      </Group>
      <Box className="watch-days" role="img" aria-label={`${service.name}: uptime ${uptime}, ${formatDowntime(down)}`}>
        {(service.days ?? []).map((d) => <span key={d.date} title={`${d.date}: ${DAY[d.status].label}`} style={{ background: DAY[d.status].color }} />)}
      </Box>
    </Box>
  );
}

export function UptimeBody({ data }: Readonly<{ data: UptimeSummary }>) {
  const [all, setAll] = useState(false);
  const ordered = [...data.services].sort((a, b) => downtimeOf(b) - downtimeOf(a) || a.name.localeCompare(b.name));
  const shown = all ? ordered : ordered.slice(0, UPTIME_PREVIEW);
  if (ordered.length === 0) return <Text size="sm" c="dimmed">Not configured: no health checks yet.</Text>;
  const first = ordered[0]?.days[0]?.date;
  return (
    <Stack gap={10}>
      <Stack component="ul" gap={10} m={0} p={0} style={{ listStyle: "none" }} aria-label="Uptime by service">
        {shown.map((s) => <Bars key={s.name} service={s} days={data.days} />)}
      </Stack>
      <Group justify="space-between">
        <Text className="watch-sub">{first ? utcDay(first) : ""}</Text>
        <Text className="watch-sub">Today</Text>
      </Group>
      <Group justify="space-between">
        <Group gap={16}>
          {Object.values(DAY).map((d) => (
            <Group key={d.label} gap={6} wrap="nowrap">
              <Box w={6} h={12} style={{ borderRadius: 3, background: d.color }} />
              <Text className="watch-sub">{d.label}</Text>
            </Group>
          ))}
        </Group>
        {ordered.length > UPTIME_PREVIEW && (
          <AppButton compact intent="secondary" className="watch-button" leftSection={<IconList size={14} aria-hidden="true" />} aria-expanded={all} onClick={() => setAll(!all)}>
            {all ? "View less" : `View all ${ordered.length} services`}
          </AppButton>
        )}
      </Group>
    </Stack>
  );
}

export function UptimeCard({ token, baseUrl }: Readonly<{ token: string; baseUrl: string }>) {
  const load = useCardLoad(["uptime.card:1", baseUrl, token].join("|"), useCallback(() => getUptime(baseUrl, token), [baseUrl, token]));
  return (
    <WatchCard
      title="Uptime history"
      icon={<IconCalendarStats size={16} color="var(--mantine-color-blue-4)" aria-hidden="true" />}
      load={load}
      sub={(d) => `${(d.services ?? []).length ? `${Math.min((d.services ?? []).length, UPTIME_PREVIEW)} of ${(d.services ?? []).length} services` : "No services"} · one bar per day, from health checks · last ${d.days} days`}
      badge={(d) => <Pill tone={d.downDays ? "red" : "gray"} icon="warn">{`${d.downDays} days with downtime`}</Pill>}
      asOf={(d) => d.asOf}
    >
      {(d) => <UptimeBody data={d} />}
    </WatchCard>
  );
}
