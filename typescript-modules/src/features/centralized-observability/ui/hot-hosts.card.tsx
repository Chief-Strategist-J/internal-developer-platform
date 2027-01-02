/**
 * Blueprint: hot hosts card: the busiest hosts by CPU with zone, memory and the tenant's alert line.
 * Invariants: a host without telemetry is counted, never drawn at 0%.
 */
"use client";

import { useCallback } from "react";
import { Box, Group, Stack, Table, Text, UnstyledButton } from "@mantine/core";
import { IconServer } from "@tabler/icons-react";
import { AppButton } from "../../../shared/ui/action-button";
import { Pill, useCardLoad, utcTime, WatchCard } from "../../../shared/ui/watch-card";
import { getHotHosts } from "../adapter/overview.adapter";
import type { HotHostSummary } from "../models/overview.model";

const CPU = "var(--mantine-color-blue-5)";
const MEMORY = "var(--mantine-color-teal-6)";
const OVER = "var(--mantine-color-yellow-5)";

function Meter({ label, value, color, line }: Readonly<{ label: string; value: number | null; color: string; line: number }>) {
  if (value === null) return <Text className="watch-sub">Unknown</Text>;
  return (
    <Group gap={10} wrap="nowrap" role="meter" aria-label={label} aria-valuemin={0} aria-valuemax={100} aria-valuenow={Math.round(value)}>
      <Box className="watch-meter">
        <span style={{ width: `${Math.min(value, 100)}%`, background: color }} />
        <i style={{ left: `${line}%` }} />
      </Box>
      <Text className="watch-row" w={34} ta="right" c={color === OVER ? OVER : undefined}>{Math.round(value)}%</Text>
    </Group>
  );
}

function Legend({ color, children }: Readonly<{ color: string; children: React.ReactNode }>) {
  return (
    <Group gap={6} wrap="nowrap">
      <Box w={7} h={7} style={{ background: color, borderRadius: 1 }} />
      <Text component="span" className="watch-sub">{children}</Text>
    </Group>
  );
}

export function HotHostsBody({ data, onOpen }: Readonly<{ data: HotHostSummary; onOpen?: () => void }>) {
  return (
    <Stack gap={10}>
      <Group gap={16}>
        <Legend color={OVER}>Over {data.alertPercent}%</Legend>
        <Text className="watch-sub">¦ Alert line at {data.alertPercent}%</Text>
      </Group>
      {(data.hosts ?? []).length === 0 ? (
        <Text size="sm" c="dimmed">No host reports metrics.</Text>
      ) : (
        <Table.ScrollContainer minWidth={380}>
          <Table striped={false} withTableBorder={false} withRowBorders={false} verticalSpacing={2} horizontalSpacing={6} stickyHeader={false} className="watch-table" aria-label="Hot hosts">
            <Table.Thead>
              <Table.Tr>
                <Table.Th>Host</Table.Th>
                <Table.Th>Zone</Table.Th>
                <Table.Th><Legend color={CPU}>CPU</Legend></Table.Th>
                <Table.Th><Legend color={MEMORY}>Memory</Legend></Table.Th>
              </Table.Tr>
            </Table.Thead>
            <Table.Tbody>
              {(data.hosts ?? []).map((h) => (
                <Table.Tr key={h.instance}>
                  <Table.Td>
                    <UnstyledButton onClick={onOpen} title={h.instance}>
                      <Group gap={6} wrap="nowrap"><IconServer size={14} aria-hidden="true" /><Text className="watch-row">{h.name}</Text></Group>
                    </UnstyledButton>
                  </Table.Td>
                  <Table.Td><Text className="watch-sub">{h.zone ?? "Unknown"}</Text></Table.Td>
                  <Table.Td><Meter label={`${h.name} CPU`} value={h.cpuPercent} color={h.aboveAlert ? OVER : CPU} line={data.alertPercent} /></Table.Td>
                  <Table.Td><Meter label={`${h.name} memory`} value={h.memoryPercent} color={MEMORY} line={data.alertPercent} /></Table.Td>
                </Table.Tr>
              ))}
            </Table.Tbody>
          </Table>
        </Table.ScrollContainer>
      )}
      {data.withoutMetrics > 0 && <Text className="watch-sub">{data.withoutMetrics} hosts without metrics</Text>}
      {onOpen && <AppButton compact intent="secondary" className="watch-button" leftSection={<IconServer size={14} aria-hidden="true" />} onClick={onOpen}>{`View all ${data.totalHosts} hosts`}</AppButton>}
    </Stack>
  );
}

export function HotHostsCard({ token, baseUrl, onOpen }: Readonly<{ token: string; baseUrl: string; onOpen?: () => void }>) {
  const load = useCardLoad(["hot-hosts.card:1", baseUrl, token].join("|"), useCallback(() => getHotHosts(baseUrl, token), [baseUrl, token]));
  return (
    <WatchCard
      title="Hot hosts"
      icon={<IconServer size={16} color="var(--mantine-color-blue-4)" aria-hidden="true" />}
      load={load}
      sub={(d) => `Busiest of ${d.totalHosts} by CPU · 5-min avg, ${utcTime(d.asOf)} UTC`}
      badge={(d) => <Pill tone={d.aboveCount ? "yellow" : "green"} icon={d.aboveCount ? "warn" : "check"}>{`${d.aboveCount} over ${d.alertPercent}%`}</Pill>}
      asOf={(d) => d.asOf}
    >
      {(d) => <HotHostsBody data={d} onOpen={onOpen} />}
    </WatchCard>
  );
}
