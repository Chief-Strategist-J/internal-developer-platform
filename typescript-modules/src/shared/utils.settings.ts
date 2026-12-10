import { SettingSpec } from "./types/flow.types";

// Only edited fields are sent, converted to the types the API expects.
export function changedSettings(specs: readonly SettingSpec[], draft: Readonly<Record<string, string>>): Record<string, unknown> {
  const out: Record<string, unknown> = {};
  for (const spec of specs) {
    const raw = draft[spec.key]?.trim();
    if (!raw) continue;
    out[spec.key] = spec.kind === "number" ? Number(raw) : spec.kind === "list" ? raw.split(",").map((v) => v.trim()).filter(Boolean) : raw;
  }
  return out;
}

export function humanDuration(seconds: number): string {
  if (!Number.isFinite(seconds) || seconds < 60) return "";
  const [size, unit] = seconds >= 86400 ? [86400, "day"] : seconds >= 3600 ? [3600, "hour"] : [60, "minute"];
  const n = Math.round((seconds / size) * 10) / 10;
  return `${n} ${unit}${n === 1 ? "" : "s"}`;
}
