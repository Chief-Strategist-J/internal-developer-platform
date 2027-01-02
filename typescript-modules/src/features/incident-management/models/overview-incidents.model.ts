/**
 * Blueprint: shapes and pure rules of the overview's active incidents card, as the OpenAPI publishes them.
 */
export interface OpenIncident {
  readonly incidentId: string;
  readonly title: string;
  readonly service: string;
  readonly severity: "sev1" | "sev2" | "sev3" | "sev4";
  readonly state: "declared" | "on_call_paged" | "acknowledged" | "monitoring" | "resolved";
  readonly openedAt: string;
  readonly commanderUserId: string | null;
}

export interface ResolvedIncident {
  readonly incidentId: string;
  readonly title: string;
  readonly severity: string;
  readonly resolvedAt: string;
  readonly durationSeconds: number;
}

export interface IncidentOverview {
  readonly asOf: string;
  readonly openCount: number;
  readonly open: readonly OpenIncident[];
  readonly resolvedToday: readonly ResolvedIncident[];
}

export interface TimelineItem {
  readonly kind: string;
  readonly detail: Readonly<Record<string, string>>;
  readonly occurredAt: string;
}

/** "4 h 20 min", "41 min". */
export function formatDuration(seconds: number): string {
  const minutes = Math.floor(seconds / 60);
  const hours = Math.floor(minutes / 60);
  return hours ? `${hours} h ${minutes % 60} min` : `${minutes} min`;
}

/** One timeline line. The detail keys are the ones the incident service records. */
export function timelineText(item: TimelineItem, name: (subject: string) => string): string {
  const { actor, note, severity, alertname, status } = item.detail;
  const by = actor ? ` by ${name(actor)}` : "";
  switch (item.kind) {
    case "operator_update":
    case "note":
      return note ?? "Note";
    case "created":
      return `Declared${by}`;
    case "acknowledged":
      return `Acknowledged${by}`;
    case "resolved":
      return `Resolved${by}`;
    case "severity_raised":
      return `Severity raised to ${(severity ?? "").toUpperCase()}`;
    case "alert":
      return `Alert ${alertname ?? ""} ${status ?? ""}`.trim();
    default: {
      const text = item.kind.replaceAll("_", " ");
      return text.charAt(0).toUpperCase() + text.slice(1);
    }
  }
}
