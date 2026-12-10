"use client";

import React from "react";
import { Background, Controls, Edge, Handle, MarkerType, Node, NodeProps, Position, ReactFlow } from "@xyflow/react";
import { Box, Group, Paper, Stack, Text, ThemeIcon, useComputedColorScheme } from "@mantine/core";
import {
  IconBellRinging, IconBox, IconChartBar, IconCircleCheck, IconCloud, IconDatabase, IconDeviceHeartMonitor, IconFileText,
  IconGitBranch, IconKey, IconRoute, IconServer, IconShieldCheck, IconStack2, IconUser, IconUsers
} from "@tabler/icons-react";
import { FlowNode, FlowStep, NodeIcon, Tone } from "../types/flow.types";

const ICONS: Record<NodeIcon, typeof IconBox> = {
  users: IconUsers, router: IconRoute, pods: IconStack2, monitor: IconDeviceHeartMonitor, git: IconGitBranch, store: IconDatabase,
  pager: IconBellRinging, shield: IconShieldCheck, key: IconKey, cloud: IconCloud, check: IconCircleCheck, doc: IconFileText,
  chart: IconChartBar, box: IconBox, server: IconServer, person: IconUser
};
const SIDES = [Position.Top, Position.Right, Position.Bottom, Position.Left];

type CardData = { icon: NodeIcon; label: string; tone: Tone; active: boolean; tag: string };

function CardNode({ data }: NodeProps<Node<CardData>>) {
  const Icon = ICONS[data.icon];
  return (
    <Paper w={150} p={6} style={{ cursor: "pointer", borderWidth: 1.5, borderColor: data.active ? `var(--mantine-color-${data.tone}-6)` : undefined }} role="button" aria-label={`Show data for ${data.label}`} shadow={data.active ? "md" : "xs"} bg={data.active ? `var(--mantine-color-${data.tone}-light)` : undefined}>
      {SIDES.map((side) => <React.Fragment key={side}>
        <Handle id={`s-${side}`} type="source" position={side} style={{ opacity: 0 }} />
        <Handle id={`t-${side}`} type="target" position={side} style={{ opacity: 0 }} />
      </React.Fragment>)}
      <Group gap={6} wrap="nowrap">
        <ThemeIcon size={30} variant="light" color={data.tone}><Icon size={18} /></ThemeIcon>
        <Stack gap={0}>
          <Text size="xs" fw={600} lh={1.3}>{data.label}</Text>
          {data.tag && data.tag !== data.label && <Text size="xs" c={`${data.tone}.8`} lh={1.2}>{data.tag}</Text>}
        </Stack>
      </Group>
    </Paper>
  );
}

const NODE_TYPES = { card: CardNode };

function sides(a: FlowNode, b: FlowNode): [Position, Position] {
  const dx = b.x - a.x, dy = b.y - a.y;
  if (Math.abs(dx) > Math.abs(dy)) return dx > 0 ? [Position.Right, Position.Left] : [Position.Left, Position.Right];
  return dy > 0 ? [Position.Bottom, Position.Top] : [Position.Top, Position.Bottom];
}

export function FlowDiagram({ nodes, step, playing, onSelect, pannable = false }: { nodes: readonly FlowNode[]; step: FlowStep; pannable?: boolean; playing: boolean; onSelect: (node: FlowNode) => void }) {
  const scheme = useComputedColorScheme("light", { getInitialValueInEffect: true });
  const rfNodes: Node<CardData>[] = nodes.map((n) => ({
    id: n.id, type: "card", position: { x: n.x, y: n.y },
    data: { icon: n.icon, label: n.label, tone: step.tones[n.id] ?? n.tone, active: n.id in step.tones, tag: step.tags[n.id] ?? "" }
  }));
  const edges: Edge[] = step.edges.flatMap((e) => {
    const a = nodes.find((n) => n.id === e.from), b = nodes.find((n) => n.id === e.to);
    if (!a || !b) return [];
    const [from, to] = sides(a, b);
    const color = `var(--mantine-color-${e.tone}-6)`;
    return [{ id: `${e.from}-${e.to}`, source: e.from, target: e.to, sourceHandle: `s-${from}`, targetHandle: `t-${to}`, animated: playing, ...(e.label ? { label: e.label } : {}), style: { stroke: color, strokeWidth: 3 }, markerEnd: { type: MarkerType.ArrowClosed, color } }];
  });
  return (
    <Box h="100%">
      <ReactFlow nodes={rfNodes} edges={edges} nodeTypes={NODE_TYPES} className={scheme} onNodeClick={(_, clicked) => { const node = nodes.find((n) => n.id === clicked.id); if (node) onSelect(node); }} fitView fitViewOptions={{ padding: 0.08, maxZoom: 1.1 }} nodesDraggable={false} nodesConnectable={false} zoomOnScroll={false} panOnDrag={pannable} preventScrolling={false} minZoom={0.2}>
        <Background gap={20} />
        {pannable && <Controls showInteractive={false} position="bottom-right" />}
      </ReactFlow>
    </Box>
  );
}
