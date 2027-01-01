export type RequestStatus = "PENDING" | "APPROVED" | "DECLINED";

export interface AccessRequestModel {
  readonly id: string;
  readonly requesterId: string;
  readonly currentRoles: string;
  readonly roleName: string;
  readonly target: string;
  readonly reason: string;
  readonly durationSeconds: number | null;
  readonly status: string;
  readonly decidedBy: string;
  readonly decisionReason: string;
  readonly version: number;
  readonly createdAt: string;
}

export interface FileAccessRequestModel {
  readonly roleName: string;
  readonly target: string;
  readonly reason: string;
  readonly durationSeconds: number | null;
}

export interface AccessSettingsModel {
  readonly requestExpiryDays: number | null;
  readonly guestMaxLifetimeDays: number | null;
  readonly endingSoonDays: number | null;
  readonly undoWindowMinutes: number | null;
  readonly version: number;
}

export interface AccessSummaryModel {
  readonly pending: number;
  readonly approved: number;
  readonly declined: number;
  readonly canApprove: boolean;
  readonly settings: AccessSettingsModel;
}

export interface SeatModel {
  readonly used: number;
  readonly limit: number;
}

export interface GuestGrantModel {
  readonly id: string;
  readonly subjectId: string;
  readonly targetNamespace: string;
  readonly role: string;
  readonly status: string;
  readonly expiresAt: string;
  readonly revokedBy: string;
  readonly updatedAt: string;
}

export interface ExtensionResultModel {
  readonly items: ReadonlyArray<{ readonly grantId: string; readonly outcome: string; readonly newExpiresAt?: string }>;
  readonly renewed: number;
  readonly stillEnding: number;
  readonly revoked: number;
  readonly batchId?: string;
  readonly undoUntil?: string;
}

const HOUR_MS = 3_600_000;

export function requestHeadline(request: AccessRequestModel): string {
  if (!request.target) return "asks for a higher workspace role";
  return request.currentRoles ? `asks for more access in ${request.target}` : `asks to join ${request.target}`;
}

export function cutoffIn(expiresAt: string, now: number): string {
  const hours = Math.floor((Date.parse(expiresAt) - now) / HOUR_MS);
  if (hours < 1) return "cutoff in under an hour";
  const days = Math.floor(hours / 24);
  return days ? `cutoff in ${days} days ${hours % 24} hours` : `cutoff in ${hours} hours`;
}

/** The one date every listed value shares, otherwise nothing. */
export function sharedDate(values: readonly string[]): string {
  return values.length && values.every((v) => v === values[0]) ? values[0]! : "";
}
