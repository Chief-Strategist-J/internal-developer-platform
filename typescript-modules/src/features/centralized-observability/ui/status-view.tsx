/**
 * Blueprint: what a status page reader sees: public aliases, current state and daily uptime bars.
 * Invariants: only the fields of the public view are drawn; no data is gray and Unknown.
 */
"use client";

import { Box, Group, Stack, Text, Title } from "@mantine/core";
import { utcStamp } from "../../../shared/ui/watch-card";
import type { StatusView } from "../models/status.model";

const DAY = { UP: "var(--mantine-color-green-8)", SLOW: "var(--mantine-color-yellow-5)", DOWN: "var(--mantine-color-red-5)", NO_DATA: "var(--border-input)" } as const;
const STATE = { OPERATIONAL: "Operational", DEGRADED: "Degraded", DOWN: "Down", UNKNOWN: "Unknown" } as const;

export function StatusViewBody({ view }: Readonly<{ view: StatusView }>) {
  return (
    <Stack gap={16}>
      <Stack gap={2}>
        <Title order={2} fw={500}>{view.name}</Title>
        <Text size="sm" c="dimmed">As of {utcStamp(view.asOf)}</Text>
      </Stack>
      {(view.components ?? []).map((c) => (
        <Box key={c.alias}>
          <Group justify="space-between" wrap="nowrap">
            <Text fw={600} truncate>{c.alias}</Text>
            <Text size="sm">{STATE[c.state]} · {c.uptimePercent === null ? "Unknown" : `${c.uptimePercent.toFixed(3)}%`}</Text>
          </Group>
          <Box className="watch-days" role="img" aria-label={`${c.alias}: ${STATE[c.state]}`}>
            {(c.days ?? []).map((d) => <span key={d.date} title={`${d.date}: ${d.status}`} style={{ background: DAY[d.status] }} />)}
          </Box>
        </Box>
      ))}
    </Stack>
  );
}
