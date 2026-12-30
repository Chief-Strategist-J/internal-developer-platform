import { Code, ScrollArea } from "@mantine/core";
import { THEME_STATUS_COLOR } from "../../../shared/theme/theme";

const TONES: Record<string, string> = {
  LIVE: THEME_STATUS_COLOR.ok, SUCCEEDED: THEME_STATUS_COLOR.ok, ACTIVE: THEME_STATUS_COLOR.ok,
  FAILED: THEME_STATUS_COLOR.danger, EXPIRED: THEME_STATUS_COLOR.danger, CONFLICT: THEME_STATUS_COLOR.danger,
  DEPLOYING: THEME_STATUS_COLOR.pending, RUNNING: THEME_STATUS_COLOR.pending, PENDING: THEME_STATUS_COLOR.pending,
  EXPIRING: THEME_STATUS_COLOR.warn, MISSING: THEME_STATUS_COLOR.warn
};

export const statusColor = (status: string) => TONES[status] ?? THEME_STATUS_COLOR.neutral;

export function LogBox({ text }: Readonly<{ text: string }>) {
  return <ScrollArea.Autosize mah={320}><Code block aria-live="polite">{text || "No output yet."}</Code></ScrollArea.Autosize>;
}
