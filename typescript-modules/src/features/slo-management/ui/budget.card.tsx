/**
 * Blueprint: error budget card of one SLO the reader picks: time left, what used it, availability and burn rates.
 * Invariants: all budget arithmetic comes from the server; a missing value reads Unknown, never zero.
 */
"use client";

import { useCallback, useEffect, useState } from "react";
import { Box, Group, Select, Stack, Text } from "@mantine/core";
import { useLocalStorage } from "@mantine/hooks";
import { IconExternalLink, IconGauge, IconInfoCircle } from "@tabler/icons-react";
import { AppButton } from "../../../shared/ui/action-button";
import { ProblemAlert } from "../../../shared/ui/problem-alert";
import { Pill, useCardLoad, WatchCard, type Tone } from "../../../shared/ui/watch-card";
import { getBudgetSummary, type BudgetBanner, type BudgetSummary } from "../adapter/budget-summary.adapter";
import { SloManagementHttpAdapter } from "../adapter/slo-management.adapter";

const BANNER: Record<BudgetBanner, { badge: string; tone: Tone; note: string }> = {
  OK: { badge: "Within budget", tone: "green", note: "No burn alert is active" },
  SLOW_BURN: { badge: "Slow burn", tone: "yellow", note: "Budget is burning slowly" },
  SEVERE_BURN: { badge: "Severe burn", tone: "red", note: "Budget is burning fast" },
  CRITICAL_BURN: { badge: "Critical burn", tone: "red", note: "Budget is burning critically fast" },
  FROZEN: { badge: "Frozen", tone: "red", note: "Deploys are frozen by the error budget" },
  SUPPRESSED_LOW_TRAFFIC: { badge: "Low traffic", tone: "gray", note: "Traffic is below the minimum, so burn alerts are off" },
  None: { badge: "Not evaluated", tone: "gray", note: "No evaluation yet" }
};

export function formatBudget(ms: number | null): string {
  if (ms === null) return "Unknown";
  const seconds = Math.floor(ms / 1000);
  const minutes = Math.floor(seconds / 60);
  if (minutes >= 60) return `${Math.floor(minutes / 60)} h ${minutes % 60} min`;
  return minutes ? `${minutes} min ${seconds % 60} s` : `${seconds} s`;
}

const percent = (ppm: number, digits: number) => `${(ppm / 10_000).toFixed(digits)}%`;
const burn = (milli: number | null) => (milli === null ? "Unknown" : `${(milli / 1000).toFixed(1)}×`);

function Line({ label, children }: Readonly<{ label: React.ReactNode; children: React.ReactNode }>) {
  return (
    <Group justify="space-between" wrap="nowrap" gap={8}>
      <Text component="div" className="watch-row" c="dimmed">{label}</Text>
      <Text component="div" className="watch-row" fw={600}>{children}</Text>
    </Group>
  );
}

export function BudgetBody({ data, onOpen }: Readonly<{ data: BudgetSummary; onOpen?: () => void }>) {
  const banner = BANNER[data.banner ?? "None"];
  const incident = data.incident?.incidentId;
  const parts = [
    { label: "Left", ms: data.remainingMs, color: "var(--mantine-color-green-3)" },
    { label: "Used before today", ms: data.usedBeforeTodayMs, color: "var(--mantine-color-red-2)" },
    { label: incident ? `Used today · ${incident}` : "Used today", ms: data.usedTodayMs, color: "var(--mantine-color-red-5)" }
  ];
  const delta = data.availabilityDeltaPpm;
  return (
    <Stack gap={8}>
      <Group gap={6} align="baseline">
        <Text className="watch-hero">{formatBudget(data.remainingMs)}</Text>
        <Text className="watch-sub">left</Text>
      </Group>
      <Group gap={2} wrap="nowrap" h={8} role="img" aria-label={parts.map((p) => `${p.label} ${formatBudget(p.ms)}`).join(", ")} style={{ background: "var(--border-subtle)", borderRadius: 4, overflow: "hidden" }}>
        {data.totalBudgetMs > 0 && parts.map((p) => <Box key={p.label} h={8} w={`${(100 * Math.max(p.ms ?? 0, 0)) / data.totalBudgetMs}%`} style={{ background: p.color }} />)}
      </Group>
      <Stack gap={2}>
        {parts.map((p) => (
          <Group key={p.label} justify="space-between" wrap="nowrap" gap={8}>
            <Group gap={8} wrap="nowrap"><Box w={6} h={6} style={{ background: p.color, flexShrink: 0 }} /><Text className="watch-sub">{p.label}</Text></Group>
            <Text className="watch-sub">{formatBudget(p.ms)}</Text>
          </Group>
        ))}
      </Stack>
      <Stack gap={6} mt={8}>
        <Line label="Availability">{data.availabilityPpm === null ? "Unknown" : percent(data.availabilityPpm, 3)}</Line>
        <Line label={delta === null ? "Prior month" : `vs ${data.previousMonth}`}>
          {delta === null ? "No prior month baseline" : <Pill tone={delta < 0 ? "red" : "green"} icon={delta < 0 ? "down" : "up"}>{`${percent(Math.abs(delta), 2).replace("%", "")} pp ${delta < 0 ? "worse" : "better"}`}</Pill>}
        </Line>
        <Line label="Burn rate, 1 h">{burn(data.burnRate1hMilli)}</Line>
        <Line label="Burn rate, 6 h">{burn(data.burnRate6hMilli)}</Line>
      </Stack>
      <Group className="watch-note" gap={8} wrap="nowrap" role="status">
        <IconInfoCircle size={15} color="var(--mantine-color-blue-4)" aria-hidden="true" style={{ flexShrink: 0 }} />
        <Text className="watch-row">{banner.note}</Text>
      </Group>
      {onOpen && <AppButton compact intent="secondary" className="watch-button" leftSection={<IconExternalLink size={14} aria-hidden="true" />} onClick={onOpen}>Open SLO</AppButton>}
    </Stack>
  );
}

export function ErrorBudgetCard({ token, baseUrl, onOpen }: Readonly<{ token: string; baseUrl: string; onOpen?: () => void }>) {
  const [sloId, setSloId] = useLocalStorage({ key: "idp-overview-slo", defaultValue: "" });
  const [options, setOptions] = useState<{ value: string; label: string }[]>();
  const [failed, setFailed] = useState("");
  useEffect(() => {
    void new SloManagementHttpAdapter(baseUrl).listSLOs(token).then((res) => {
      if (res.success) setOptions(res.data.items.map((s) => ({ value: s.publicId || s.id, label: `${s.serviceName} · ${s.name}` })));
      else setFailed(res.error.message);
    });
  }, [baseUrl, token]);
  const picked = options?.some((o) => o.value === sloId) ? sloId : options?.[0]?.value ?? "";
  const load = useCardLoad(["budget.card:1", baseUrl, token, picked].join("|"), useCallback(() => (picked ? getBudgetSummary(baseUrl, token, picked) : new Promise<BudgetSummary>(() => undefined)), [baseUrl, token, picked]));
  return (
    <Stack gap={8} h="100%">
      {failed && <ProblemAlert problem={{ detail: failed }} />}
      {options && options.length === 0 ? (
        <Text size="sm" c="dimmed">Error budget: not configured. Create an SLO first.</Text>
      ) : (
        <WatchCard
          title="Error budget"
          icon={<IconGauge size={16} color="var(--mantine-color-cyan-4)" aria-hidden="true" />}
          load={load}
          sub={(d) => (
            <Group gap={4} wrap="wrap">
              {options && options.length > 1
                ? <Select aria-label="SLO" variant="unstyled" size="xs" w={120} className="watch-pick" allowDeselect={false} comboboxProps={{ width: 260 }} data={options} value={picked} onChange={(v) => v && setSloId(v)} />
                : <span>{d.serviceName}</span>}
              <span>· SLO {percent(d.targetPpm, 1)} · {d.windowDays} days</span>
            </Group>
          )}
          badge={(d) => <Pill tone={BANNER[d.banner ?? "None"].tone} icon={d.banner === "OK" ? "check" : "warn"}>{BANNER[d.banner ?? "None"].badge}</Pill>}
          asOf={(d) => d.asOf}
        >
          {(d) => <BudgetBody data={d} onOpen={onOpen} />}
        </WatchCard>
      )}
    </Stack>
  );
}
