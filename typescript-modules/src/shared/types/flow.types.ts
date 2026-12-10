export type Tone = "olive" | "red" | "orange" | "grape" | "blue" | "gray";
export type NodeIcon = "users" | "router" | "pods" | "monitor" | "git" | "store" | "pager" | "shield" | "key" | "cloud" | "check" | "doc" | "chart" | "box" | "server" | "person";

export interface FlowNode { id: string; icon: NodeIcon; label: string; x: number; y: number; tone: Tone }
export interface FlowEdge { from: string; to: string; tone: Tone; label?: string }
export interface FlowStep {
  name: string;
  title: string;
  body: string;
  keyIdea?: string;
  details?: readonly string[];
  settings: readonly string[];
  api?: string;
  metrics?: ReadonlyArray<{ label: string; value: string; tone?: Tone }>;
  tones: Readonly<Record<string, Tone>>;
  tags: Readonly<Record<string, string>>;
  edges: readonly FlowEdge[];
}

export interface SettingSpec {
  readonly key: string;
  readonly label: string;
  readonly help: string;
  readonly group: string;
  readonly kind: "number" | "text" | "list";
  readonly fallback: string;
  readonly limit?: string;
}

export interface LiveSettings {
  readonly settings: Readonly<Record<string, { readonly value: number | string | readonly string[]; readonly source: "platform" | "tenant" }>>;
  readonly version: number;
}
