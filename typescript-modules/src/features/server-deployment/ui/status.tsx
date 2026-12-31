import { Code, ScrollArea } from "@mantine/core";
import { THEME_STATUS_COLOR } from "../../../shared/theme/theme";

const TONES: Record<string, string> = {
  LIVE: THEME_STATUS_COLOR.ok, SUCCEEDED: THEME_STATUS_COLOR.ok, ACTIVE: THEME_STATUS_COLOR.ok,
  EXECUTED: THEME_STATUS_COLOR.ok, DONE: THEME_STATUS_COLOR.ok, READ: THEME_STATUS_COLOR.ok,
  APPROVED: THEME_STATUS_COLOR.info,
  FAILED: THEME_STATUS_COLOR.danger, EXPIRED: THEME_STATUS_COLOR.danger, CONFLICT: THEME_STATUS_COLOR.danger,
  REJECTED: THEME_STATUS_COLOR.danger, PERMISSION_DENIED: THEME_STATUS_COLOR.danger,
  DEPLOYING: THEME_STATUS_COLOR.pending, RUNNING: THEME_STATUS_COLOR.pending, PENDING: THEME_STATUS_COLOR.pending,
  EXECUTING: THEME_STATUS_COLOR.pending, ROLLING_BACK: THEME_STATUS_COLOR.pending, DRAFT: THEME_STATUS_COLOR.pending,
  EXPIRING: THEME_STATUS_COLOR.warn, MISSING: THEME_STATUS_COLOR.warn, CANCELLED: THEME_STATUS_COLOR.warn,
  NOT_RUNNING: THEME_STATUS_COLOR.warn, ROLLED_BACK: THEME_STATUS_COLOR.warn,
  NOT_INSTALLED: THEME_STATUS_COLOR.neutral
};

export const statusColor = (status: string) => TONES[status] ?? THEME_STATUS_COLOR.neutral;

export function LogBox({ text }: Readonly<{ text: string }>) {
  return <ScrollArea.Autosize mah={320}><Code block aria-live="polite">{text || "No output yet."}</Code></ScrollArea.Autosize>;
}
