"use client";

import { useCallback, useEffect, useState } from "react";
import { ActionIcon, Avatar, Badge, Group, NumberInput, Paper, SimpleGrid, Stack, Text, ThemeIcon, UnstyledButton } from "@mantine/core";
import { IconArrowRight, IconGauge, IconRefresh } from "@tabler/icons-react";
import { UI_SPACE } from "../../../shared/theme/theme";
import { AppButton } from "../../../shared/ui/action-button";
import { AppSelect } from "../../../shared/ui/inputs";
import { NoticeAlert } from "../../../shared/ui/problem-alert";
import { TableSkeleton } from "../../../shared/ui/shimmer";
import { newIdempotencyKey } from "../../../shared/utils.keys";
import type { ClusterManagementHttpAdapter } from "../adapter/cluster-management.adapter";
import type { ClusterResult } from "../adapter/cluster-overview.adapter";
import { capacityNode, ceilingOf, cores, MOVABLE_KINDS, previewMove, toMillis } from "../controller/cluster-capacity.helpers";
import type { ListPageWire, NodeWire, PodWire } from "../models/cluster-management.model";
import type { CapacityNode, CapacityWorkload, MovePreview } from "../models/cluster-capacity.model";

/** The capacity line sits at this share of the bar, leaving room for the overflow. */
const CEILING_SHARE = 0.8;
const HATCH = "repeating-linear-gradient(135deg, var(--mantine-color-red-9) 0 2px, transparent 2px 6px)";
const BLOCKED_TEXT: Record<Exclude<MovePreview["blocked"], "">, string> = {
  kind: "Only Deployments and StatefulSets can be moved.",
  unavailable: "The target node is not ready or not schedulable.",
  tainted: "The target node has a taint that blocks scheduling.",
  over: "The move would put the target node over capacity."
};
const PICK = { padding: "6px 10px", borderRadius: "var(--mantine-radius-md)", background: "var(--mantine-color-default-hover)" };

type Selection = { node: string; key: string } | null;
interface Board { nodes: CapacityNode[]; at: Date }

async function allPages<T>(read: (cursor?: string) => Promise<ClusterResult<ListPageWire<T>>>): Promise<T[]> {
  const items: T[] = [];
  let cursor: string | undefined;
  do {
    const res = await read(cursor);
    if (!res.ok) throw new Error(res.problem);
    if (!res.data.items) throw new Error("Node capacity is available to platform operators only.");
    items.push(...res.data.items);
    cursor = res.data.hasMore ? res.data.nextCursor : undefined;
  } while (cursor);
  return items;
}

async function readBoard(api: ClusterManagementHttpAdapter): Promise<Board> {
  const limits = await api.capacityLimits();
  if (!limits.ok) throw new Error(limits.problem);
  const nodes = await allPages<NodeWire>((c) => api.nodes(c) as Promise<ClusterResult<ListPageWire<NodeWire>>>);
  const cards = await Promise.all(nodes.map(async (n) => capacityNode(n, await allPages<PodWire>((c) => api.nodePods(n.name, c)), limits.data.items)));
  return { nodes: cards, at: new Date() };
}

function Bar({ node, selected }: { node: CapacityNode; selected: string }) {
  const ceiling = ceilingOf(node);
  const scale = Math.max(ceiling / CEILING_SHARE, node.usedMillis) || 1;
  const pct = (millis: number) => `${(millis / scale) * 100}%`;
  let start = 0;
  const parts = node.workloads.filter((w) => w.cpuMillis > 0).flatMap((w) => {
    const from = start;
    start += w.cpuMillis;
    const cut = Math.min(Math.max(ceiling, from), start);
    return [{ w, from, size: cut - from, over: false }, { w, from: cut, size: start - cut, over: true }].filter((p) => p.size > 0);
  });
  return (
    <Stack gap={4}>
      <div role="img" aria-label={`${cores(node.usedMillis)} of ${cores(ceiling)} cores requested`} style={{ position: "relative", height: 34, borderRadius: 8, background: "var(--mantine-color-default-hover)", overflow: "hidden" }}>
        {parts.map(({ w, from, size, over }) => (
          <div key={`${w.key}-${over}`} title={`${w.namespace}/${w.name}: ${cores(w.cpuMillis)} cores`} style={{ position: "absolute", top: 2, bottom: 2, left: pct(from), width: `calc(${pct(size)} - 2px)`, borderRadius: 6, overflow: "hidden", display: "flex", alignItems: "center", justifyContent: "center", background: over ? HATCH : w.key === selected ? "var(--mantine-color-blue-filled)" : "var(--mantine-color-default)" }}>
            <Text size="xs" fw={600} c={w.key === selected && !over ? "white" : undefined} className="tabular-nums">{cores(size)}</Text>
          </div>
        ))}
        <div style={{ position: "absolute", top: 0, bottom: 0, left: pct(ceiling), width: 2, background: "var(--mantine-color-text)" }} />
      </div>
      <div style={{ position: "relative", height: 16 }}>
        <Text size="xs" c="dimmed" pos="absolute" left={0}>0</Text>
        <Text size="xs" c="dimmed" pos="absolute" left={pct(ceiling)} className="tabular-nums" style={{ transform: "translateX(-50%)", whiteSpace: "nowrap" }}>{cores(ceiling)} cores {node.limit ? "limit" : "allocatable"}</Text>
      </div>
    </Stack>
  );
}

function LimitEditor({ node, onSave }: { node: CapacityNode; onSave: (cpuMillis: number | null) => void }) {
  const [value, setValue] = useState<number | string>(node.limit ? node.limit.cpuMillis / 1000 : "");
  return (
    <Group gap={UI_SPACE.sm} align="flex-end">
      <NumberInput size="xs" label="Team CPU limit (cores)" min={0.001} decimalScale={3} value={value} onChange={setValue} />
      <AppButton size="xs" intent="primary" disabled={typeof value !== "number" || value <= 0} onClick={() => onSave(toMillis(value as number))}>Save limit</AppButton>
      {node.limit && <AppButton size="xs" intent="secondary" onClick={() => onSave(null)}>Clear</AppButton>}
    </Group>
  );
}

function NodeCard({ node, selection, onSelect, onSave }: { node: CapacityNode; selection: Selection; onSelect: (s: Selection) => void; onSave: (cpuMillis: number | null) => void }) {
  const [editing, setEditing] = useState(false);
  const free = ceilingOf(node) - node.usedMillis;
  const selected = selection?.node === node.name ? selection.key : "";
  const about = [node.roles.join(", ") || "worker", node.taints.length ? `tainted: ${node.taints.join(", ")}` : "no taints", ...(node.ready ? [] : ["not ready"]), ...(node.schedulable ? [] : ["cordoned"])];
  return (
    <Paper p="md" radius="md" bg="var(--bg-surface)">
      <Stack gap="sm">
        <Group justify="space-between" align="flex-start" wrap="nowrap">
          <Group gap="sm" wrap="nowrap" miw={0}>
            <Avatar radius="xl" size={28} color="yellow">{node.name.charAt(0).toUpperCase()}</Avatar>
            <Stack gap={0} miw={0}>
              <Text size="sm" fw={600} truncate>{node.name}</Text>
              <Text size="xs" c="dimmed">{about.join(" \u00b7 ")}</Text>
            </Stack>
          </Group>
          <UnstyledButton onClick={() => setEditing((v) => !v)} aria-expanded={editing} aria-label={`Set the CPU limit of ${node.name}`} ta="right">
            <Text size="md" c="dimmed" className="tabular-nums"><Text span fw={700} c="var(--mantine-color-text)">{cores(node.usedMillis)}</Text> / {cores(ceilingOf(node))} cores</Text>
            <Text size="xs" c={free < 0 ? "red" : "teal"} className="tabular-nums">{free < 0 ? `${cores(-free)} cores over` : `${cores(free)} cores free`}</Text>
          </UnstyledButton>
        </Group>
        {editing && <LimitEditor node={node} onSave={(v) => { setEditing(false); onSave(v); }} />}
        <Bar node={node} selected={selected} />
        <Group gap={6}>
          {node.workloads.map((w) => (
            <UnstyledButton key={w.key} aria-pressed={w.key === selected} disabled={!MOVABLE_KINDS.has(w.kind)} title={`${w.kind} ${w.namespace}/${w.name}`}
              onClick={() => onSelect(w.key === selected ? null : { node: node.name, key: w.key })}
              style={{ ...PICK, border: `1px solid ${w.key === selected ? "var(--mantine-color-blue-filled)" : "transparent"}` }}>
              <Text size="xs">{w.name} <Text span c="dimmed" className="tabular-nums">{cores(w.cpuMillis)}</Text></Text>
            </UnstyledButton>
          ))}
        </Group>
      </Stack>
    </Paper>
  );
}

function Delta({ node, before, after }: { node: CapacityNode; before: number; after: number }) {
  const ceiling = ceilingOf(node);
  const free = ceiling - after;
  return (
    <Text size="xs" c="dimmed" className="tabular-nums">
      {node.name} <Text span c="var(--mantine-color-text)">{cores(before)} → {cores(after)}</Text> / {cores(ceiling)} cores{" "}
      <Text span fw={600} c={free < 0 ? "red" : free === 0 ? "var(--mantine-color-text)" : "teal"}>{free < 0 ? `${cores(-free)} over` : free === 0 ? "At capacity" : `${cores(free)} free`}</Text>
    </Text>
  );
}

function MoveBar({ nodes, workload, source, busy, onMove }: { nodes: CapacityNode[]; workload: CapacityWorkload; source: CapacityNode; busy: boolean; onMove: (target: string) => void }) {
  const others = nodes.filter((n) => n.name !== source.name).sort((a, b) => ceilingOf(b) - b.usedMillis - (ceilingOf(a) - a.usedMillis));
  const [picked, setPicked] = useState<string | null>(null);
  const target = others.find((n) => n.name === picked) ?? others.find((n) => !previewMove(nodes, workload, source, n).blocked) ?? others[0];
  if (!target) return <Paper p="md" radius="md"><Text size="sm" c="dimmed">This cluster has one node, so there is nowhere to move {workload.name}.</Text></Paper>;
  const p = previewMove(nodes, workload, source, target);
  return (
    <Paper p="md" radius="md">
      <Group justify="space-between" align="center">
        <Stack gap={4}>
          <Text size="sm" fw={600}>Move {workload.name} <Text span c="dimmed">· {cores(p.movedMillis)} cores</Text> from {source.name} to {target.name}</Text>
          <Group gap="lg"><Delta node={source} before={p.sourceBefore} after={p.sourceAfter} /><Delta node={target} before={p.targetBefore} after={p.targetAfter} /></Group>
          <Text size="xs" c={p.blocked ? "red" : "dimmed"}>{p.blocked ? BLOCKED_TEXT[p.blocked] : "Moving pins the workload to the node and restarts its pods."}</Text>
        </Stack>
        <Group gap="sm">
          {others.length > 1 && <AppSelect aria-label="Target node" size="xs" value={target.name} data={others.map((n) => ({ value: n.name, label: n.name }))} onChange={setPicked} />}
          <AppButton intent="primary" radius="xl" loading={busy} disabled={Boolean(p.blocked)} rightSection={<IconArrowRight size={16} aria-hidden="true" />} onClick={() => onMove(target.name)}>Move to {target.name}</AppButton>
        </Group>
      </Group>
    </Paper>
  );
}

export function CapacityTab({ api, version }: { api: ClusterManagementHttpAdapter; version: number }) {
  const [board, setBoard] = useState<Board | null>(null);
  const [error, setError] = useState("");
  const [stale, setStale] = useState(false);
  const [busy, setBusy] = useState(false);
  const [selection, setSelection] = useState<Selection>(null);
  const [moved, setMoved] = useState<CapacityWorkload | null>(null);

  const load = useCallback(async () => {
    try {
      setBoard(await readBoard(api));
      setStale(false);
      setError("");
    } catch (e) {
      setStale(true);
      setError(e instanceof Error ? e.message : "The cluster could not be read.");
    }
  }, [api]);
  useEffect(() => { void load(); }, [load, version]);

  const act = async (call: Promise<ClusterResult<unknown>>) => {
    setBusy(true);
    const res = await call;
    await load();
    if (res.ok) setSelection(null);
    else setError(res.problem);
    setBusy(false);
    return res.ok;
  };
  const pin = (w: CapacityWorkload, nodeName: string) =>
    act(api.updateWorkload({ kind: w.kind as "Deployment", namespace: w.namespace, name: w.name }, { nodeName }, newIdempotencyKey()));

  if (!board) return error ? <NoticeAlert notice={{ ok: false, text: `Capacity is unavailable. ${error}` }} /> : <TableSkeleton />;
  const over = board.nodes.filter((n) => n.usedMillis > ceilingOf(n)).length;
  const source = board.nodes.find((n) => n.name === selection?.node);
  const workload = source?.workloads.find((w) => w.key === selection?.key);
  return (
    <Stack gap="sm">
      <Paper p="lg" radius="md" withBorder>
        <Stack gap="md">
          <Group justify="space-between" align="flex-start">
            <Group gap="sm">
              <ThemeIcon variant="default" size={32} radius="md"><IconGauge size={18} aria-hidden="true" /></ThemeIcon>
              <Stack gap={0}>
                <Text fw={600}>Cluster capacity</Text>
                <Text size="xs" c="dimmed">CPU requests as of {board.at.toLocaleString()} · {board.nodes.length} nodes</Text>
              </Stack>
            </Group>
            <Group gap="sm">
              {stale && <Badge color="yellow" variant="light">Stale</Badge>}
              <Badge color={over ? "red" : "teal"} variant="light" radius="xl" tt="none">● {over} over capacity</Badge>
              <ActionIcon variant="subtle" aria-label="Refresh capacity" onClick={() => void load()}><IconRefresh size={16} /></ActionIcon>
            </Group>
          </Group>
          {error && <NoticeAlert notice={{ ok: false, text: error }} />}
          {moved && (
            <Group gap="sm">
              <Text size="sm">{moved.name} is pinned to a node.</Text>
              <AppButton size="xs" loading={busy} onClick={() => void pin(moved, "").then((ok) => ok && setMoved(null))}>Undo: remove the pin</AppButton>
            </Group>
          )}
          <SimpleGrid cols={{ base: 1, lg: 2 }} spacing="sm">
            {board.nodes.map((n) => (
              <NodeCard key={n.name} node={n} selection={selection} onSelect={setSelection}
                onSave={(cpu) => void act(api.setCapacityLimit(n.name, cpu, n.limit?.version ?? 0, newIdempotencyKey()))} />
            ))}
          </SimpleGrid>
        </Stack>
      </Paper>
      {source && workload && (
        <MoveBar nodes={board.nodes} workload={workload} source={source} busy={busy}
          onMove={(target) => void pin(workload, target).then((ok) => ok && setMoved(workload))} />
      )}
    </Stack>
  );
}
