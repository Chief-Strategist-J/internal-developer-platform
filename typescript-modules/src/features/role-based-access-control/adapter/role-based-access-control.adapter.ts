import { httpError } from "../../../shared/errors/problem";
import { Result, ok, err } from "../../../shared/client-kernel/index";
import { newIdempotencyKey } from "../../../shared/utils.keys";
import {
  AccessGrantRecordModel,
  AccessGrantRequestModel,
  AuthTokenModel,
  CallerIdentityModel,
  IssueTokenInputModel,
  LeastPrivilegeAnalyzeInputModel,
  LeastPrivilegeReportModel,
  PolicyEvaluationModel,
  RoleMatrixModel,
  RoleModel,
  SaveRoleInputModel,
  UserBindingInputModel
} from "../models/role-based-access-control.model";
import {
  AccessRequestModel,
  AccessSettingsModel,
  AccessSummaryModel,
  ExtensionResultModel,
  FileAccessRequestModel,
  GuestGrantModel,
  RequestStatus,
  SeatModel
} from "../models/access-request.model";
import { fetchAllPages } from "../../../shared/utils.pages";

export interface RoleBasedAccessControlApiPort {
  issueToken(input: IssueTokenInputModel, traceId?: string): Promise<Result<AuthTokenModel, Error>>;
  getCallerIdentity(token: string, traceId?: string): Promise<Result<CallerIdentityModel, Error>>;
  evaluatePolicy(resource: string, action: string, token: string, traceId?: string): Promise<Result<PolicyEvaluationModel, Error>>;
  revokeSession(subjectId: string, adminToken: string, traceId?: string): Promise<Result<boolean, Error>>;
  requestJITAccess(input: AccessGrantRequestModel, token: string, traceId?: string): Promise<Result<AccessGrantRecordModel, Error>>;
  revokeJITAccess(grantId: string, token: string, traceId?: string): Promise<Result<boolean, Error>>;
  listActiveGrants(tenantId: string, subjectId: string, token: string, traceId?: string): Promise<Result<readonly AccessGrantRecordModel[], Error>>;
  bindUserRole(input: UserBindingInputModel, token: string, traceId?: string): Promise<Result<boolean, Error>>;
  claimExclusiveRole(input: UserBindingInputModel, token: string, traceId?: string): Promise<Result<boolean, Error>>;
  validateRoleHierarchy(edges: Readonly<Record<string, readonly string[]>>, token: string, traceId?: string): Promise<Result<boolean, Error>>;
  analyzeLeastPrivilege(input: LeastPrivilegeAnalyzeInputModel, token: string, traceId?: string): Promise<Result<LeastPrivilegeReportModel, Error>>;
  getRoleMatrix(token: string): Promise<Result<RoleMatrixModel, Error>>;
  saveRole(role: RoleModel | null, input: SaveRoleInputModel, token: string): Promise<Result<RoleModel, Error>>;
  deleteRole(role: RoleModel, token: string): Promise<Result<unknown, Error>>;
  unbindUserRole(input: UserBindingInputModel, token: string): Promise<Result<unknown, Error>>;
  getAccessSummary(token: string): Promise<Result<AccessSummaryModel, Error>>;
  getSeats(token: string): Promise<Result<SeatModel | null, Error>>;
  listAccessRequests(status: RequestStatus, token: string): Promise<Result<readonly AccessRequestModel[], Error>>;
  fileAccessRequest(input: FileAccessRequestModel, token: string): Promise<Result<unknown, Error>>;
  decideAccessRequest(request: AccessRequestModel, verb: "approve" | "decline" | "cancel", reason: string, token: string): Promise<Result<unknown, Error>>;
  saveAccessSettings(settings: AccessSettingsModel, token: string): Promise<Result<unknown, Error>>;
  listGuests(token: string): Promise<Result<readonly GuestGrantModel[], Error>>;
  changeGuests(verb: "preview" | "bulk-extend" | "bulk-revoke", grantIds: readonly string[], days: number, token: string): Promise<Result<ExtensionResultModel, Error>>;
  undoExtension(batchId: string, token: string): Promise<Result<unknown, Error>>;
}

export class RoleBasedAccessControlHttpAdapter implements RoleBasedAccessControlApiPort {
  private readonly baseUrl: string;

  constructor(baseUrl: string) {
    this.baseUrl = baseUrl;
  }

  public getRoleMatrix(token: string): Promise<Result<RoleMatrixModel, Error>> {
    return this.send<RoleMatrixModel>("GET", "/api/v1/auth/roles", token);
  }

  public saveRole(role: RoleModel | null, input: SaveRoleInputModel, token: string): Promise<Result<RoleModel, Error>> {
    return role
      ? this.send<RoleModel>("PATCH", `/api/v1/auth/roles/${encodeURIComponent(role.name)}`, token, input, role.version)
      : this.send<RoleModel>("POST", "/api/v1/auth/roles", token, input);
  }

  public deleteRole(role: RoleModel, token: string): Promise<Result<unknown, Error>> {
    return this.send("DELETE", `/api/v1/auth/roles/${encodeURIComponent(role.name)}`, token, undefined, role.version);
  }

  public unbindUserRole(input: UserBindingInputModel, token: string): Promise<Result<unknown, Error>> {
    return this.send("DELETE", "/api/v1/auth/bindings", token, input);
  }

  public getAccessSummary(token: string): Promise<Result<AccessSummaryModel, Error>> {
    return this.send<AccessSummaryModel>("GET", "/api/v1/auth/access-summary", token);
  }

  // Seats belong to the member directory; people who may not read it get no seat line.
  public async getSeats(token: string): Promise<Result<SeatModel | null, Error>> {
    const res = await this.send<{ active: number; settings: { seatLimit: number | null } }>("GET", "/api/v1/identity/member-summary", token);
    if (!res.success) return res;
    const limit = res.data.settings.seatLimit;
    return ok(limit ? { used: res.data.active, limit } : null);
  }

  public listAccessRequests(status: RequestStatus, token: string): Promise<Result<readonly AccessRequestModel[], Error>> {
    return this.list<AccessRequestModel>(`/api/v1/auth/access-requests?status=${status}`, token);
  }

  public fileAccessRequest(input: FileAccessRequestModel, token: string): Promise<Result<unknown, Error>> {
    return this.send("POST", "/api/v1/auth/access-requests", token, input);
  }

  public decideAccessRequest(request: AccessRequestModel, verb: "approve" | "decline" | "cancel", reason: string, token: string): Promise<Result<unknown, Error>> {
    return this.send("POST", `/api/v1/auth/access-requests/${encodeURIComponent(request.id)}/${verb}`, token, { reason }, request.version);
  }

  public saveAccessSettings(settings: AccessSettingsModel, token: string): Promise<Result<unknown, Error>> {
    const { version, ...body } = settings;
    return this.send("PUT", "/api/v1/auth/access-settings", token, body, version);
  }

  public listGuests(token: string): Promise<Result<readonly GuestGrantModel[], Error>> {
    return this.list<GuestGrantModel>("/api/v1/auth/jit/guests", token);
  }

  public changeGuests(verb: "preview" | "bulk-extend" | "bulk-revoke", grantIds: readonly string[], days: number, token: string): Promise<Result<ExtensionResultModel, Error>> {
    return this.send<ExtensionResultModel>("POST", `/api/v1/auth/jit/grants:${verb}`, token, { grantIds, days });
  }

  public undoExtension(batchId: string, token: string): Promise<Result<unknown, Error>> {
    return this.send("POST", "/api/v1/auth/jit/grants:undo-extend", token, { batchId });
  }

  private async list<T>(path: string, token: string): Promise<Result<readonly T[], Error>> {
    try {
      const { response, body } = await fetchAllPages(`${this.baseUrl}${path}`, { headers: { Authorization: `Bearer ${token}` } });
      if (!response.ok) return err(httpError(response.status, body, body?.detail ?? `Request failed: HTTP ${response.status}`));
      return ok((body?.data ?? []) as T[]);
    } catch (e) {
      return err(e instanceof Error ? e : new Error(String(e)));
    }
  }

  private async send<T>(method: string, path: string, token: string, body?: unknown, version?: number): Promise<Result<T, Error>> {
    try {
      const response = await fetch(`${this.baseUrl}${path}`, {
        method,
        headers: {
          "Authorization": `Bearer ${token}`,
          ...(body === undefined ? {} : { "Content-Type": "application/json" }),
          ...(method === "GET" ? {} : { "Idempotency-Key": newIdempotencyKey() }),
          ...(version === undefined ? {} : { "If-Match": `"${version}"` })
        },
        ...(body === undefined ? {} : { body: JSON.stringify(body) })
      });
      const envelope = await response.json().catch(() => ({})) as { data?: T; detail?: string };
      if (!response.ok) {
        return err(httpError(response.status, envelope, envelope.detail ?? `Request failed: HTTP ${response.status}`));
      }
      return ok(envelope.data as T);
    } catch (e) {
      return err(e instanceof Error ? e : new Error(String(e)));
    }
  }

  public async issueToken(input: IssueTokenInputModel, traceId?: string): Promise<Result<AuthTokenModel, Error>> {
    try {
      const response = await fetch(`${this.baseUrl}/api/v1/auth/token`, {
        method: "POST",
        headers: {
          "Content-Type": "application/json",
          ...(traceId ? { "X-Trace-Id": traceId } : {})
        },
        body: JSON.stringify(input)
      });
      if (!response.ok) {
        return err(httpError(response.status, null, `Token issuance failed: HTTP ${response.status}`));
      }
      const envelope = await response.json() as { data: AuthTokenModel };
      return ok(envelope.data);
    } catch (e) {
      return err(e instanceof Error ? e : new Error(String(e)));
    }
  }

  public async getCallerIdentity(token: string, traceId?: string): Promise<Result<CallerIdentityModel, Error>> {
    try {
      const response = await fetch(`${this.baseUrl}/api/v1/auth/me`, {
        method: "GET",
        headers: {
          "Authorization": `Bearer ${token}`,
          ...(traceId ? { "X-Trace-Id": traceId } : {})
        }
      });
      if (!response.ok) {
        return err(httpError(response.status, null, `Failed to retrieve identity: HTTP ${response.status}`));
      }
      const envelope = await response.json() as { data: CallerIdentityModel };
      return ok(envelope.data);
    } catch (e) {
      return err(e instanceof Error ? e : new Error(String(e)));
    }
  }

  public async evaluatePolicy(resource: string, action: string, token: string, traceId?: string): Promise<Result<PolicyEvaluationModel, Error>> {
    try {
      const response = await fetch(`${this.baseUrl}/api/v1/auth/evaluate`, {
        method: "POST",
        headers: {
          "Content-Type": "application/json",
          "Authorization": `Bearer ${token}`,
          ...(traceId ? { "X-Trace-Id": traceId } : {})
        },
        body: JSON.stringify({ resource, action })
      });
      if (!response.ok) {
        return err(httpError(response.status, null, `Policy evaluation failed: HTTP ${response.status}`));
      }
      const envelope = await response.json() as { data: PolicyEvaluationModel };
      return ok(envelope.data);
    } catch (e) {
      return err(e instanceof Error ? e : new Error(String(e)));
    }
  }

  public async revokeSession(subjectId: string, adminToken: string, traceId?: string): Promise<Result<boolean, Error>> {
    try {
      const response = await fetch(`${this.baseUrl}/api/v1/auth/revoke`, {
        method: "POST",
        headers: {
          "Content-Type": "application/json",
          "Authorization": `Bearer ${adminToken}`,
          ...(traceId ? { "X-Trace-Id": traceId } : {}),
          "Idempotency-Key": newIdempotencyKey()
        },
        body: JSON.stringify({ subjectId })
      });
      if (!response.ok) {
        return err(httpError(response.status, null, `Revocation failed: HTTP ${response.status}`));
      }
      return ok(true);
    } catch (e) {
      return err(e instanceof Error ? e : new Error(String(e)));
    }
  }

  public async requestJITAccess(input: AccessGrantRequestModel, token: string, traceId?: string): Promise<Result<AccessGrantRecordModel, Error>> {
    try {
      const response = await fetch(`${this.baseUrl}/api/v1/auth/jit/grants`, {
        method: "POST",
        headers: {
          "Content-Type": "application/json",
          "Authorization": `Bearer ${token}`,
          ...(traceId ? { "X-Trace-Id": traceId } : {}),
          "Idempotency-Key": newIdempotencyKey()
        },
        body: JSON.stringify(input)
      });
      if (!response.ok) {
        return err(httpError(response.status, null, `JIT access request failed: HTTP ${response.status}`));
      }
      const envelope = await response.json() as { data: AccessGrantRecordModel };
      return ok(envelope.data);
    } catch (e) {
      return err(e instanceof Error ? e : new Error(String(e)));
    }
  }

  public async revokeJITAccess(grantId: string, token: string, traceId?: string): Promise<Result<boolean, Error>> {
    try {
      const response = await fetch(`${this.baseUrl}/api/v1/auth/jit/grants/${encodeURIComponent(grantId)}/revoke`, {
        method: "POST",
        headers: {
          "Authorization": `Bearer ${token}`,
          ...(traceId ? { "X-Trace-Id": traceId } : {}),
          "Idempotency-Key": newIdempotencyKey()
        }
      });
      if (!response.ok) {
        return err(httpError(response.status, null, `JIT revoke failed: HTTP ${response.status}`));
      }
      return ok(true);
    } catch (e) {
      return err(e instanceof Error ? e : new Error(String(e)));
    }
  }

  public async listActiveGrants(tenantId: string, subjectId: string, token: string, traceId?: string): Promise<Result<readonly AccessGrantRecordModel[], Error>> {
    try {
      const query = new URLSearchParams({ tenantId, subjectId }).toString();
      const { response, body } = await fetchAllPages(`${this.baseUrl}/api/v1/auth/jit/grants?${query}`, {
        method: "GET",
        headers: {
          "Authorization": `Bearer ${token}`,
          ...(traceId ? { "X-Trace-Id": traceId } : {})
        }
      });
      if (!response.ok) {
        return err(httpError(response.status, null, `List grants failed: HTTP ${response.status}`));
      }
      const envelope = body as { data: readonly AccessGrantRecordModel[] };
      return ok(envelope.data);
    } catch (e) {
      return err(e instanceof Error ? e : new Error(String(e)));
    }
  }

  public async bindUserRole(input: UserBindingInputModel, token: string, traceId?: string): Promise<Result<boolean, Error>> {
    try {
      const response = await fetch(`${this.baseUrl}/api/v1/auth/bindings`, {
        method: "POST",
        headers: {
          "Content-Type": "application/json",
          "Authorization": `Bearer ${token}`,
          ...(traceId ? { "X-Trace-Id": traceId } : {}),
          "Idempotency-Key": newIdempotencyKey()
        },
        body: JSON.stringify(input)
      });
      if (!response.ok) {
        return err(httpError(response.status, null, `Bind user role failed: HTTP ${response.status}`));
      }
      return ok(true);
    } catch (e) {
      return err(e instanceof Error ? e : new Error(String(e)));
    }
  }

  public async claimExclusiveRole(input: UserBindingInputModel, token: string, traceId?: string): Promise<Result<boolean, Error>> {
    try {
      const response = await fetch(`${this.baseUrl}/api/v1/auth/bindings/claim`, {
        method: "POST",
        headers: {
          "Content-Type": "application/json",
          "Authorization": `Bearer ${token}`,
          ...(traceId ? { "X-Trace-Id": traceId } : {}),
          "Idempotency-Key": newIdempotencyKey()
        },
        body: JSON.stringify(input)
      });
      if (!response.ok) {
        return err(httpError(response.status, null, `Claim exclusive role failed: HTTP ${response.status}`));
      }
      return ok(true);
    } catch (e) {
      return err(e instanceof Error ? e : new Error(String(e)));
    }
  }

  public async validateRoleHierarchy(edges: Readonly<Record<string, readonly string[]>>, token: string, traceId?: string): Promise<Result<boolean, Error>> {
    try {
      const response = await fetch(`${this.baseUrl}/api/v1/rbac/roles/validate-hierarchy`, {
        method: "POST",
        headers: {
          "Content-Type": "application/json",
          "Authorization": `Bearer ${token}`,
          ...(traceId ? { "X-Trace-Id": traceId } : {})
        },
        body: JSON.stringify({ edges })
      });
      if (!response.ok) {
        return err(httpError(response.status, null, `Hierarchy validation failed: HTTP ${response.status}`));
      }
      return ok(true);
    } catch (e) {
      return err(e instanceof Error ? e : new Error(String(e)));
    }
  }

  public async analyzeLeastPrivilege(input: LeastPrivilegeAnalyzeInputModel, token: string, traceId?: string): Promise<Result<LeastPrivilegeReportModel, Error>> {
    try {
      const response = await fetch(`${this.baseUrl}/api/v1/rbac/least-privilege/analyze`, {
        method: "POST",
        headers: {
          "Content-Type": "application/json",
          "Authorization": `Bearer ${token}`,
          ...(traceId ? { "X-Trace-Id": traceId } : {})
        },
        body: JSON.stringify(input)
      });
      if (!response.ok) {
        return err(httpError(response.status, null, `Least privilege analysis failed: HTTP ${response.status}`));
      }
      const envelope = await response.json() as { data: LeastPrivilegeReportModel };
      return ok(envelope.data);
    } catch (e) {
      return err(e instanceof Error ? e : new Error(String(e)));
    }
  }
}
