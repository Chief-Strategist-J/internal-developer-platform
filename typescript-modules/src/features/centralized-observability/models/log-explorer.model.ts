export interface LogLine {
  readonly timestamp: string;
  readonly service: string;
  readonly level: string;
  readonly traceId?: string;
  readonly line: string;
}

export interface Run {
  readonly service_name: string;
  readonly environment: string;
  readonly image_digest: string;
  readonly status: string;
  readonly updated_at: string;
}

/** Something to compare: a service, or one version of it over the time that version was live. */
export interface Subject {
  readonly id: string;
  readonly service: string;
  readonly detail: string;
  readonly from: string;
  readonly to: string;
}

export const LEVELS = ["ERROR", "WARN", "INFO", "DEBUG", "UNKNOWN"] as const;
export const TIME_RANGES = [
  { value: "3600", label: "Last hour" },
  { value: "86400", label: "Last 24 hours" },
  { value: "604800", label: "Last 7 days" }
];
/** Most lines one search returns. */
export const LOG_LIMIT = 100;
export const PAGE_SIZE = 10;
export const MAX_COMPARED = 4;

export const levelOf = (line: LogLine) => (line.level === "FATAL" ? "ERROR" : line.level);

export function filterLines(lines: readonly LogLine[], services: readonly string[], levels: readonly string[]): LogLine[] {
  return lines.filter((l) => (services.length === 0 || services.includes(l.service)) && (levels.length === 0 || levels.includes(levelOf(l))));
}

/** One subject per service, then one per deployed version, live from its rollout until the next one in that environment. */
export function subjects(services: readonly string[], runs: readonly Run[], from: string, to: string): Subject[] {
  const ready = runs.filter((r) => r.status === "READY" && r.image_digest).sort((a, b) => Date.parse(a.updated_at) - Date.parse(b.updated_at));
  const versions = ready.flatMap((run, i) => {
    const next = ready.slice(i + 1).find((r) => r.service_name === run.service_name && r.environment === run.environment);
    const start = Math.max(Date.parse(run.updated_at), Date.parse(from));
    const end = Math.min(next ? Date.parse(next.updated_at) : Date.parse(to), Date.parse(to));
    if (end <= start) return [];
    const digest = run.image_digest.replace("sha256:", "").slice(0, 7);
    return [{ id: `${run.service_name}@${digest}@${run.updated_at}`, service: run.service_name, detail: `version ${digest}, ${run.environment}`, from: new Date(start).toISOString(), to: new Date(end).toISOString() }];
  }).reverse();
  const all = [...new Set([...services, ...versions.map((v) => v.service)])].sort();
  return [...all.map((service) => ({ id: service, service, detail: "all versions", from, to })), ...versions];
}

export interface Row {
  readonly label: string;
  readonly values: readonly { readonly text: string; readonly note: string; readonly lines: readonly LogLine[] }[];
}

const errorsOf = (lines: readonly LogLine[]) => lines.filter((l) => levelOf(l) === "ERROR");

const MEASURES = [
  { label: "Log lines", pick: (lines: readonly LogLine[]) => lines, fewerIsBetter: false },
  { label: "Errors", pick: errorsOf, fewerIsBetter: true },
  { label: "Warnings", pick: (lines: readonly LogLine[]) => lines.filter((l) => l.level === "WARN"), fewerIsBetter: true },
  { label: "Different error messages", pick: (lines: readonly LogLine[]) => [...new Map(errorsOf(lines).map((l) => [l.line, l])).values()], fewerIsBetter: true }
];

/** A row per measure; where fewer is better, the best column says how far it is ahead of the next one. */
export function compare(columns: readonly (readonly LogLine[])[]): Row[] {
  return MEASURES.map(({ label, pick, fewerIsBetter }) => {
    const picked = columns.map(pick);
    const [best, second] = picked.map((p) => p.length).sort((a, b) => a - b);
    return { label, values: picked.map((lines) => ({ text: String(lines.length), lines, note: fewerIsBetter && lines.length === best && second !== undefined && second > lines.length ? `${second - lines.length} fewer` : "" })) };
  });
}

export const differing = (rows: readonly Row[]) => rows.filter((r) => new Set((r.values ?? []).map((v) => v.text)).size > 1).length;
