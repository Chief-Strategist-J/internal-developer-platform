/**
 * Blueprint: service status card: operational count, one segment per service worst first, and p95 per service.
 * Invariants: a service without samples reads Unknown, never green and never 0 ms.
 */
"use client";

import { useCallback } from "react";
import { Box, Group, Text } from "@mantine/core";
import { IconAlertTriangle, IconCircleCheck, IconCircleX, IconExternalLink, IconHelpCircle, IconListCheck } from "@tabler/icons-react";
import { AppButton } from "../../../shared/ui/action-button";
import { isStale, Pill, useCardLoad, WatchCard, type Tone } from "../../../shared/ui/watch-card";
import { getServiceStatus } from "../adapter/overview.adapter";
import { formatMs, formatWindow, worstFirst, type ServiceState, type ServiceStatus, type ServiceStatusSummary } from "../models/overview.model";

const STATE: Record<ServiceState, { label: string; tone: Tone; Icon: typeof IconCircleCheck }> = {
  DOWN: { label: "Down", tone: "red", Icon: IconCircleX },
  DEGRADED: { label: "Degraded", tone: "yellow", Icon: IconAlertTriangle },
  UNKNOWN: { label: "Unknown", tone: "gray", Icon: IconHelpCircle },
  OPERATIONAL: { label: "Operational", tone: "green", Icon: IconCircleCheck }
};
const color = (tone: Tone) => `var(--mantine-color-${tone}-${tone === "gray" ? 5 : 4})`;

function Row({ service }: Readonly<{ service: ServiceStatus }>) {
  const state = STATE[service.state];
  return (
    <Group component="li" gap={8} wrap="nowrap" className="watch-row" aria-label={`${service.name}: ${state.label}, p95 ${formatMs(service.p95Ms)}`}>
      <state.Icon size={14} color={color(state.tone)} aria-hidden="true" />
      <Text className="watch-row" truncate style={{ flex: 1 }}>{service.name}</Text>
      {service.state !== "OPERATIONAL" && <Pill tone={state.tone}>{state.label}</Pill>}
      <Text className="watch-row" c="dimmed">{formatMs(service.p95Ms)}</Text>
    </Group>
  );
}

export function ServiceStatusBody({ data, onOpen }: Readonly<{ data: ServiceStatusSummary; onOpen?: () => void }>) {
  const services = worstFirst(data.services);
  return (
    <>
      <Group gap={8} align="baseline">
        <Text className="watch-hero">{data.total === 0 ? "Unknown" : `${data.operational} of ${data.total}`}</Text>
        <Text className="watch-sub">services operational</Text>
      </Group>
      {services.length === 0 ? (
        <Text size="sm" c="dimmed" mt={12}>Not configured: no health checks yet.</Text>
      ) : (
        <>
          <Box className="watch-segments" role="img" aria-label={`Service states, worst first: ${services.map((s) => `${s.name} ${STATE[s.state].label}`).join(", ")}`}>
            {services.map((s) => <span key={s.name} style={{ background: color(STATE[s.state].tone) }} />)}
          </Box>
          <Box component="ul" aria-label="Services" m={0} p={0} style={{ listStyle: "none", display: "grid", gridAutoFlow: "column", gridTemplateRows: `repeat(${Math.ceil(services.length / 2)}, auto)`, gridAutoColumns: "minmax(0, 1fr)", columnGap: 16, rowGap: 6 }}>
            {services.map((s) => <Row key={s.name} service={s} />)}
          </Box>
        </>
      )}
      {onOpen && (
        <AppButton compact intent="secondary" className="watch-button" mt={16} leftSection={<IconExternalLink size={14} aria-hidden="true" />} onClick={onOpen}>Open health checks</AppButton>
      )}
    </>
  );
}

export function ServiceStatusCard({ token, baseUrl, onOpen }: Readonly<{ token: string; baseUrl: string; onOpen?: () => void }>) {
  const load = useCardLoad(useCallback(() => getServiceStatus(baseUrl, token), [baseUrl, token]), (d) => d.checkIntervalSeconds);
  return (
    <WatchCard
      title="Service status"
      icon={<IconListCheck size={16} color="var(--mantine-color-violet-4)" aria-hidden="true" />}
      load={load}
      sub={(d) => `${d.total} services · ${d.checkIntervalSeconds ? `health checks every ${d.checkIntervalSeconds} s` : "check interval unknown"} · response p95, last ${formatWindow(d.windowSeconds)}`}
      asOf={(d) => d.asOf}
      stale={(d) => d.services.some((s) => s.stale) || isStale(d.asOf, d.checkIntervalSeconds)}
    >
      {(d) => <ServiceStatusBody data={d} onOpen={onOpen} />}
    </WatchCard>
  );
}
