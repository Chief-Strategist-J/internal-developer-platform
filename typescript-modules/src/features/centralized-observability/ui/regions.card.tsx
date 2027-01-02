/**
 * Blueprint: probe regions card: pins on an offline dotted world map, latency against the 7 day baseline, and region registration.
 * Invariants: no map tiles are fetched; a silent region is gray Offline, never green; the secret is never read back.
 */
"use client";

import { useCallback, useState } from "react";
import { Box, Group, Modal, NumberInput, PasswordInput, Stack, Text, TextInput } from "@mantine/core";
import { IconActivity, IconAlertTriangle, IconCircleCheck, IconHelpCircle, IconMapPin, IconPlus, IconTrash } from "@tabler/icons-react";
import { AppButton } from "../../../shared/ui/action-button";
import { CARD_TEXT } from "../../../shared/constants/overview.constants";
import { EmptyState, ErrorState, ProblemAlert } from "../../../shared/ui/problem-alert";
import { pendingMark, Pill, useCardLoad, WatchCard } from "../../../shared/ui/watch-card";
import { createRegion, deleteRegion, getRegionReport, listRegions } from "../adapter/status.adapter";
import { problemOf } from "../adapter/monitoring.adapter";
import { formatMs } from "../models/overview.model";
import { mapPoint, type RegionInput, type RegionReport, type RegionStatus } from "../models/status.model";

const WIDTH = 360;
const HEIGHT = 180;
const STATE: Record<RegionStatus["state"], { label: string; color: string }> = {
  OK: { label: "OK", color: "var(--mantine-color-green-6)" },
  DEGRADED: { label: "Degraded", color: "var(--mantine-color-yellow-5)" },
  OFFLINE: { label: "Offline", color: "var(--mantine-color-gray-5)" },
  UNKNOWN: { label: "Unknown", color: "var(--mantine-color-gray-5)" }
};
const EMPTY: RegionInput = { code: "", label: "", lat: "", lon: "", endpointUrl: "", secret: "" };

function ManageRegions({ token, baseUrl, onClose }: Readonly<{ token: string; baseUrl: string; onClose: () => void }>) {
  const regions = useCardLoad(["regions.card:1", baseUrl, token].join("|"), useCallback(() => listRegions(baseUrl, token), [baseUrl, token]));
  const [input, setInput] = useState<RegionInput>(EMPTY);
  const [failed, setFailed] = useState<unknown>();
  const [busy, setBusy] = useState(false);
  const run = async (work: () => Promise<unknown>) => {
    if (busy) return;
    setBusy(true);
    setFailed(undefined);
    try {
      await work();
    } catch (e) {
      setFailed(e);
      regions.reload();
    } finally {
      setBusy(false);
    }
  };
  const text = (key: "code" | "label" | "endpointUrl", label: string, placeholder?: string) => (
    <TextInput label={label} required placeholder={placeholder} value={input[key]} onChange={(e) => setInput({ ...input, [key]: e.currentTarget.value })} />
  );
  const degrees = (key: "lat" | "lon", label: string, limit: number) => (
    <NumberInput label={label} required min={-limit} max={limit} value={input[key]} onChange={(v) => setInput({ ...input, [key]: typeof v === "number" ? v : "" })} />
  );
  return (
    <Modal opened onClose={onClose} title="Probe regions">
      <Stack gap={8}>
        {regions.error && <ErrorState problem={regions.error} onRetry={regions.reload} />}
        {regions.data?.length === 0 && <EmptyState message={CARD_TEXT.noneYet("probe regions")} />}
        {(regions.data ?? []).map((r) => (
          <Group key={r.id} justify="space-between" wrap="nowrap">
            <Text size="sm" truncate>{r.label} ({r.code}) · {r.endpointUrl}{pendingMark(r) ? ` · ${pendingMark(r)}` : ""}</Text>
            {!pendingMark(r) && <AppButton compact intent="secondary" aria-label={`Delete region ${r.label}`} leftSection={<IconTrash size={14} aria-hidden="true" />} confirmMessage={`Delete the region ${r.label}.`} confirmLabel="Delete" onClick={() => void run(() => regions.mutate((list) => list.filter((x) => x.id !== r.id), () => deleteRegion(baseUrl, token, r)))}>Delete</AppButton>}
          </Group>
        ))}
        <form onSubmit={(e) => { e.preventDefault(); void run(async () => {
          await regions.mutate((list) => {
            const row = { id: "pending", code: input.code, label: input.label, lat: Number(input.lat), lon: Number(input.lon), endpointUrl: input.endpointUrl, version: 0, pending: CARD_TEXT.saving };
            return [...list, row];
          }, () => createRegion(baseUrl, token, input));
          setInput(EMPTY);
        }); }}>
          <Stack gap={8}>
            {text("code", "Region code")}
            {text("label", "Label")}
            <Group grow>{degrees("lat", "Latitude", 90)}{degrees("lon", "Longitude", 180)}</Group>
            {text("endpointUrl", "Runner URL", "https://")}
            <PasswordInput label="Runner secret" required value={input.secret} onChange={(e) => setInput({ ...input, secret: e.currentTarget.value })} />
            {failed !== undefined && <ProblemAlert problem={problemOf(failed)} />}
            <Group justify="flex-end"><AppButton compact type="submit" loading={busy}>Add region</AppButton></Group>
          </Stack>
        </form>
      </Stack>
    </Modal>
  );
}

/** Rough continent outlines as [longitude, latitude]: artwork for the dotted map, not data. */
const LAND: readonly (readonly (readonly [number, number])[])[] = [
  [[-168, 66], [-140, 70], [-95, 72], [-80, 73], [-62, 60], [-55, 50], [-70, 44], [-76, 35], [-81, 26], [-90, 30], [-97, 26], [-97, 18], [-83, 10], [-80, 8], [-92, 15], [-106, 23], [-115, 30], [-124, 40], [-125, 49], [-135, 58], [-152, 59], [-165, 55]],
  [[-80, 10], [-60, 10], [-50, 0], [-35, -6], [-40, -22], [-48, -28], [-58, -38], [-65, -42], [-68, -55], [-73, -50], [-71, -30], [-70, -18], [-81, -5], [-78, 2]],
  [[-52, 60], [-43, 60], [-20, 70], [-20, 80], [-60, 82], [-72, 78], [-55, 70]],
  [[-17, 15], [-10, 30], [0, 36], [10, 37], [32, 31], [35, 28], [43, 12], [51, 12], [40, -3], [40, -16], [33, -26], [20, -35], [12, -18], [9, 4], [-8, 4]],
  [[-10, 36], [-9, 43], [-2, 44], [-5, 48], [5, 53], [8, 58], [5, 62], [15, 69], [30, 71], [70, 73], [105, 77], [140, 73], [180, 68], [170, 60], [157, 51], [135, 55], [141, 45], [129, 35], [121, 40], [122, 30], [110, 20], [109, 12], [104, 9], [103, 1], [98, 8], [94, 17], [89, 22], [80, 13], [77, 8], [72, 20], [66, 25], [57, 25], [48, 30], [56, 22], [52, 17], [43, 13], [35, 28], [36, 36], [27, 37], [23, 37], [18, 40], [12, 45], [3, 43]],
  [[-6, 50], [2, 51], [-2, 58], [-6, 58]],
  [[130, 31], [137, 35], [141, 36], [142, 45], [140, 40], [133, 34]],
  [[95, 5], [106, -6], [120, -9], [140, -8], [150, -10], [131, -2], [118, 4], [110, 1]],
  [[113, -22], [122, -18], [136, -12], [142, -11], [153, -27], [147, -38], [135, -35], [115, -34]],
  [[167, -46], [175, -36], [178, -38], [171, -44]]
];
const STEP = 3;

function inside(lon: number, lat: number, ring: (typeof LAND)[number]): boolean {
  return ring.reduce((odd, [x1, y1], i) => {
    const [x2, y2] = ring[(i + ring.length - 1) % ring.length]!;
    return y1 > lat !== y2 > lat && lon < x1 + ((lat - y1) / (y2 - y1)) * (x2 - x1) ? !odd : odd;
  }, false);
}

/** One round-capped zero length segment per land dot, so the whole map is a single path. */
const DOTS = (() => {
  let path = "";
  for (let lat = 78; lat >= -57; lat -= STEP) {
    for (let lon = -180; lon < 180; lon += STEP) {
      if (LAND.some((ring) => inside(lon, lat, ring))) {
        const p = mapPoint(lat, lon, WIDTH, HEIGHT);
        path += `M${p.x} ${p.y}h0`;
      }
    }
  }
  return path;
})();

function Region({ region }: Readonly<{ region: RegionStatus }>) {
  const Icon = region.state === "OK" ? IconCircleCheck : region.state === "DEGRADED" ? IconAlertTriangle : IconHelpCircle;
  const delta = region.deltaPercent;
  return (
    <Box component="li">
      <Group justify="space-between" wrap="nowrap" gap={8}>
        <Group gap={8} wrap="nowrap" miw={0}>
          <Icon size={14} color={STATE[region.state].color} aria-hidden="true" />
          <Text className="watch-row" truncate>{region.label}</Text>
        </Group>
        <Text className="watch-row" fw={600}>{formatMs(region.medianMs)}</Text>
      </Group>
      <Group gap={6} pl={22}>
        <Text className="watch-sub">{STATE[region.state].label}</Text>
        {region.state === "DEGRADED" && delta !== null
          ? <Pill tone="red" icon="up">{`${delta.toFixed(1)}% slower`}</Pill>
          : delta !== null && <Text className="watch-sub">· {delta > 0 ? "+" : ""}{delta.toFixed(1)}% vs usual</Text>}
      </Group>
    </Box>
  );
}

export function RegionsBody({ data }: Readonly<{ data: RegionReport }>) {
  return (
    <Stack gap={10}>
      <svg viewBox={`0 20 ${WIDTH} 128`} width="100%" role="img" aria-label="Probe regions on a world map">
        <path d={DOTS} stroke="var(--border-input-hover)" strokeWidth={1.6} strokeLinecap="round" fill="none" />
        {(data.regions ?? []).map((r) => {
          const p = mapPoint(r.lat, r.lon, WIDTH, HEIGHT);
          const title = <title>{`${r.label}: ${STATE[r.state].label}`}</title>;
          return r.state === "DEGRADED"
            ? <path key={r.id} d={`M${p.x} ${p.y - 4}l4 7h-8z`} fill={STATE[r.state].color}>{title}</path>
            : <circle key={r.id} cx={p.x} cy={p.y} r={3} fill={STATE[r.state].color}>{title}</circle>;
        })}
      </svg>
      <Group gap={16} justify="center">
        <Text className="watch-sub">● Healthy</Text>
        <Text className="watch-sub">▲ Degraded</Text>
      </Group>
      {(data.regions ?? []).length === 0 ? (
        <Text size="sm" c="dimmed">Not configured: no probe regions yet.</Text>
      ) : (
        <Box component="ul" aria-label="Probe regions" m={0} p={0} style={{ listStyle: "none", display: "grid", gridTemplateColumns: "repeat(auto-fit, minmax(170px, 1fr))", gap: "10px 20px" }}>
          {(data.regions ?? []).map((r) => <Region key={r.id} region={r} />)}
        </Box>
      )}
    </Stack>
  );
}

export function RegionsCard({ token, baseUrl, onOpen }: Readonly<{ token: string; baseUrl: string; onOpen?: () => void }>) {
  const load = useCardLoad(["regions.card:2", baseUrl, token].join("|"), useCallback(() => getRegionReport(baseUrl, token), [baseUrl, token]));
  const [managing, setManaging] = useState(false);
  const degraded = load.data?.regions.filter((r) => r.state === "DEGRADED").length;
  return (
    <>
      <WatchCard size="tall" title="Regions" icon={<IconMapPin size={16} color="var(--mantine-color-blue-4)" aria-hidden="true" />} load={load}
        sub={(d) => `1 h median against 7 days · degraded above ${d.degradedPercent}%`} asOf={(d) => d.asOf}
        badge={() => (degraded ? <Pill tone="yellow" icon="warn">{`${degraded} degraded`}</Pill> : null)}>
        {(d) => (
          <Stack gap={12}>
            <RegionsBody data={d} />
            <Group gap={8}>
              {onOpen && <AppButton compact intent="secondary" className="watch-button" leftSection={<IconActivity size={14} aria-hidden="true" />} onClick={onOpen}>View check results</AppButton>}
              <AppButton compact intent="secondary" className="watch-button" leftSection={<IconPlus size={14} aria-hidden="true" />} onClick={() => setManaging(true)}>Manage regions</AppButton>
            </Group>
          </Stack>
        )}
      </WatchCard>
      {managing && <ManageRegions token={token} baseUrl={baseUrl} onClose={() => { setManaging(false); load.reload(); }} />}
    </>
  );
}
