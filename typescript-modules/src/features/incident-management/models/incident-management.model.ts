export const INCIDENTS_BASE = "/api/v1/incidents";
export const APP_INCIDENTS_BASE = "/api/v1/apps";

export const INCIDENT_SEVERITIES = ["sev1", "sev2", "sev3", "sev4"] as const;
export type IncidentSeverity = (typeof INCIDENT_SEVERITIES)[number];

export const INCIDENT_STATES = ["declared", "on_call_paged", "acknowledged", "monitoring", "resolved"] as const;
export type IncidentState = (typeof INCIDENT_STATES)[number];

export const INCIDENT_PATCH_STATUSES = ["acknowledged", "monitoring", "resolved"] as const;
export type IncidentPatchStatus = (typeof INCIDENT_PATCH_STATUSES)[number];

export const APP_INCIDENT_STATUSES = ["OPEN", "ACKNOWLEDGED", "RESOLVED"] as const;
export type AppIncidentStatus = (typeof APP_INCIDENT_STATUSES)[number];

export const APP_INCIDENT_SEVERITIES = ["SEV1", "SEV2", "SEV3", "SEV4"] as const;
export type AppIncidentSeverity = (typeof APP_INCIDENT_SEVERITIES)[number];

export interface IncidentDTO {
  incidentId: string;
  title: string;
  service: string;
  cluster: string;
  environment: string;
  severity: IncidentSeverity;
  state: IncidentState;
  source?: string;
  version: number;
  openedAt: string;
  lastAlertAt: string;
  acknowledgedBy?: string;
  postMortemReviewDueAt?: string;
  postMortemActionsDueAt?: string;
  commanderUserId?: string | null;
}

export interface CreateIncidentRequest {
  title: string;
  severity: IncidentSeverity;
  service: string;
  cluster?: string;
  environment?: string;
  note?: string;
}

export interface PatchIncidentRequest {
  title?: string;
  severity?: IncidentSeverity;
  status?: IncidentPatchStatus;
  note?: string;
  commanderUserId?: string;
}

export interface IncidentTimelineEntryDTO {
  kind: string;
  alertKey?: string;
  detail: Record<string, string>;
  occurredAt: string;
}

export interface AppIncidentDTO {
  tenantId: string;
  id: string;
  appId: string;
  environment?: string;
  title: string;
  severity: AppIncidentSeverity;
  status: AppIncidentStatus;
  openedAt: string;
  acknowledgedAt?: string;
  resolvedAt?: string;
  href?: string;
}

export interface AppIncidentPageWire {
  items: readonly AppIncidentDTO[];
  truncated: boolean;
  partial: boolean;
}

export interface IncidentPage {
  items: readonly IncidentDTO[];
  nextCursor: string;
  hasMore: boolean;
}

export interface IncidentTimelinePage {
  items: readonly IncidentTimelineEntryDTO[];
  nextCursor: string;
  hasMore: boolean;
}

export interface AppIncidentPage {
  items: readonly AppIncidentDTO[];
  truncated: boolean;
  partial: boolean;
  nextCursor: string;
  hasMore: boolean;
}

export interface VersionedIncident {
  incident: IncidentDTO;
  etag: string;
}

export interface IncidentListQuery {
  limit?: number;
  cursor?: string;
}

export interface AppIncidentListQuery {
  status?: AppIncidentStatus;
  limit?: number;
  cursor?: string;
}

export function formatIfMatch(versionOrEtag: number | string): string {
  if (typeof versionOrEtag === "number") return `"${versionOrEtag}"`;
  const trimmed = versionOrEtag.trim();
  if (!trimmed) return "";
  if (trimmed.startsWith('"') && trimmed.endsWith('"')) return trimmed;
  return `"${trimmed}"`;
}

export const HANDOFFS_BASE = "/api/v1/oncall-handoffs";
export const HANDOFF_SETTINGS = "/api/v1/oncall-handoff-settings";

export interface HandoffSettingsDTO {
  graceMinutes: number | null;
  notifyTarget: string;
  version: number;
  targets: readonly string[];
}

export interface HandoffNoteDTO {
  position: number;
  incidentId?: string;
  text: string;
  severity?: string;
  stateAtSnapshot?: string;
  currentState?: string;
  needsConfirmation: boolean;
  dueAt?: string;
  readBackAt?: string;
  ownerUserId?: string;
  confirmedAt?: string;
}

export interface HandoffDTO {
  handoffId: string;
  fromUserId: string;
  toUserId: string;
  state: "submitted" | "accepted";
  version: number;
  createdAt: string;
  acceptedAt?: string;
  escalatedAt?: string;
  notes?: readonly HandoffNoteDTO[];
}

export interface CreateHandoffRequest {
  toUserId: string;
  notes: readonly { text: string; needsConfirmation: boolean; dueAt?: string }[];
}

export interface HandoffPage {
  items: readonly HandoffDTO[];
  nextCursor: string;
  hasMore: boolean;
}
