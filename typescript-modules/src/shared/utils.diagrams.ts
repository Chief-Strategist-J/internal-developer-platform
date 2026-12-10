// Turns the mermaid diagrams in a feature's docs into the same nodes and steps the overview flow uses.
import dagre from "@dagrejs/dagre";
import { FlowNode, FlowStep, NodeIcon } from "./types/flow.types";

export interface DocDiagram { title: string; nodes: FlowNode[]; steps: FlowStep[] }
interface Link { from: string; to: string; label: string; when: string }
interface Graph { labels: Map<string, string>; notes: Map<string, string[]>; links: Link[]; sequence: boolean }

const clean = (text: string) => text.replace(/<br\s*\/?>/gi, " ").replace(/^["'\s]+|["'\s]+$/g, "");

function iconFor(label: string): NodeIcon {
  const rules: ReadonlyArray<[RegExp, NodeIcon]> = [
    [/postgres|database|\bdb\b|redis|repo(sitory)?port|ledger|store|outbox|s3|gcs/i, "store"], [/git/i, "git"], [/rbac|auth|policy|admission|security|gate/i, "shield"],
    [/user|caller|operator|developer|client|tenant/i, "person"], [/router|handler|api|middleware/i, "router"], [/prometheus|metric|signal|monitor|trace/i, "monitor"],
    [/pod|rollout|kubernetes|cluster|gke/i, "pods"], [/page|notif|alert/i, "pager"], [/cloud|gcp|aws/i, "cloud"], [/key|token|secret|cert/i, "key"], [/rule|machine|doc|config/i, "doc"]
  ];
  return rules.find(([re]) => re.test(label))?.[1] ?? "box";
}

function parseSequence(lines: string[], g: Graph): void {
  const when: string[] = [];
  for (const line of lines) {
    const who = line.match(/^(?:participant|actor)\s+(\S+)(?:\s+as\s+(.+))?$/);
    if (who) { g.labels.set(who[1]!, clean(who[2] ?? who[1]!)); continue; }
    const block = line.match(/^(alt|opt|loop|else|par|critical|rect)\b\s*(.*)$/);
    if (block) { if (block[1] === "else") when.pop(); when.push(clean(`${block[1] === "else" ? "otherwise" : block[1] === "alt" ? "if" : block[1]} ${clean(block[2] ?? "")}`)); continue; }
    if (line === "end") { when.pop(); continue; }
    const msg = line.match(/^([\w-]+?)\s*-{1,2}(?:>>|>|x|\))\s*[+-]?([\w-]+)\s*:\s*(.+)$/);
    if (msg) g.links.push({ from: msg[1]!, to: msg[2]!, label: clean(msg[3]!), when: when.join(" · ") });
  }
}

function parseState(lines: string[], g: Graph): void {
  for (const line of lines) {
    const m = line.match(/^(\[\*\]|\w+)\s*-->\s*(\[\*\]|\w+)(?:\s*:\s*(.+))?$/);
    if (!m) continue;
    const from = m[1] === "[*]" ? "start" : m[1]!, to = m[2] === "[*]" ? "end" : m[2]!;
    g.links.push({ from, to, label: clean(m[3] ?? ""), when: "" });
  }
}

function parseEntities(lines: string[], g: Graph): void {
  let open = "";
  for (const line of lines) {
    const rel = line.match(/^(\w+)\s+[|}o][|o{]?(?:--|\.\.)[|o{}]{1,2}\s+(\w+)\s*:\s*(.+)$/);
    if (rel) { g.links.push({ from: rel[1]!, to: rel[2]!, label: clean(rel[3]!), when: "" }); continue; }
    const start = line.match(/^(\w+)\s*\{$/);
    if (start) { open = start[1]!; g.labels.set(open, open); g.notes.set(open, []); continue; }
    if (line === "}") { open = ""; continue; }
    if (open) g.notes.get(open)!.push(line.replaceAll('"', ""));
  }
}

function parseFlowchart(lines: string[], g: Graph): void {
  const shape = /([A-Za-z0-9_]+)\s*(?:\[\(|\(\[|\[\[|\(\(|\{\{|\[|\(|\{)\s*("[^"]*"|[^\])}]*?)\s*(?:\)\]|\]\)|\]\]|\)\)|\}\}|\]|\)|\})/g;
  for (const raw of lines) {
    if (/^(subgraph|end|classDef|class|style|linkStyle|direction|click)\b/.test(raw)) continue;
    const line = raw.replace(shape, (_, id: string, label: string) => { g.labels.set(id, clean(label)); return id; });
    const parts = line.split(/\s*((?:-\.->|-\.-|==>|-->|---)(?:\s*\|[^|]*\|)?|--\s*"[^"]*"\s*-->|-\.\s*"[^"]*"\s*\.->)\s*/);
    for (let i = 0; i + 2 < parts.length; i += 2) {
      const label = clean(parts[i + 1]!.match(/\|([^|]*)\||"([^"]*)"/)?.slice(1).find(Boolean) ?? "");
      for (const from of parts[i]!.split("&")) {
        for (const to of parts[i + 2]!.split("&")) {
          if (/^\w+$/.test(from.trim()) && /^\w+$/.test(to.trim())) g.links.push({ from: from.trim(), to: to.trim(), label, when: "" });
        }
      }
    }
  }
}

function place(ids: string[], g: Graph): Map<string, { x: number; y: number }> {
  // Components of a sequence read best as a grid; graphs get a ranked layout.
  if (g.sequence) {
    const perRow = Math.max(2, Math.ceil(Math.sqrt(ids.length)));
    return new Map(ids.map((id, i) => [id, { x: (i % perRow) * 220 + (Math.floor(i / perRow) % 2) * 60, y: Math.floor(i / perRow) * 130 }]));
  }
  const layout = new dagre.graphlib.Graph();
  layout.setGraph({ rankdir: ids.length > 7 ? "LR" : "TB", nodesep: 30, ranksep: 80 });
  layout.setDefaultEdgeLabel(() => ({}));
  ids.forEach((id) => layout.setNode(id, { width: 170, height: 60 }));
  g.links.forEach((l) => layout.setEdge(l.from, l.to));
  dagre.layout(layout);
  return new Map(ids.map((id) => [id, { x: layout.node(id).x, y: layout.node(id).y }]));
}

export function toDiagram(title: string, source: string): DocDiagram | null {
  const lines = source.split("\n").map((l) => l.trim()).filter((l) => l && !l.startsWith("%%"));
  const kind = lines.shift() ?? "";
  const g: Graph = { labels: new Map(), notes: new Map(), links: [], sequence: kind.startsWith("sequenceDiagram") };
  if (g.sequence) parseSequence(lines, g);
  else if (kind.startsWith("stateDiagram")) parseState(lines, g);
  else if (kind.startsWith("erDiagram")) parseEntities(lines, g);
  else if (/^(flowchart|graph)\b/.test(kind)) parseFlowchart(lines, g);
  if (g.links.length === 0) return null;

  const ids = [...new Set([...(g.sequence ? g.labels.keys() : []), ...g.links.flatMap((l) => [l.from, l.to]), ...g.notes.keys()])];
  const name = (id: string) => g.labels.get(id) ?? id;
  const at = place(ids, g);
  const nodes: FlowNode[] = ids.map((id) => ({ id, icon: iconFor(name(id)), label: name(id), tone: "gray", ...at.get(id)! }));

  const steps: FlowStep[] = g.links.map((link, i) => {
    const seen = new Map<string, Link>();
    for (const l of g.sequence ? g.links.slice(0, i) : g.links) seen.set(`${l.from}>${l.to}`, l);
    seen.delete(`${link.from}>${link.to}`);
    const route = `${name(link.from)} → ${name(link.to)}`;
    return {
      name: String(i + 1),
      title: link.label || route,
      body: link.from === link.to ? `${name(link.from)} does this itself.` : route,
      ...(link.when ? { keyIdea: `Only ${link.when}` } : {}),
      details: [link.from, link.to].flatMap((id) => (g.notes.get(id)?.length ? [`${name(id)}: ${g.notes.get(id)!.join(", ")}`] : [])),
      settings: [],
      tones: { [link.from]: "grape", [link.to]: "orange" },
      tags: { [link.from]: "from", [link.to]: "to" },
      edges: [...[...seen.values()].map((l) => ({ from: l.from, to: l.to, tone: "gray" as const })), ...(link.from === link.to ? [] : [{ from: link.from, to: link.to, tone: "grape" as const }])]
    };
  });
  return { title, nodes, steps };
}

export function diagramsIn(markdown: string): DocDiagram[] {
  const out: DocDiagram[] = [];
  let heading = "Diagram";
  for (const part of markdown.split(/(```mermaid\n[\s\S]*?```)/)) {
    if (part.startsWith("```mermaid")) {
      const diagram = toDiagram(heading, part.slice("```mermaid\n".length, -3));
      if (diagram) out.push(diagram);
    } else {
      const found = [...part.matchAll(/^#{1,4}\s+(.+)$/gm)].pop();
      if (found) heading = found[1]!.replace(/[`*]/g, "").replace(/^\d+\.\s*/, "");
    }
  }
  return out;
}
