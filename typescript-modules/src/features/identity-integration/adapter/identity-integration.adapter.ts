import { httpError } from "../../../shared/errors/problem";
import { Result, ok, err } from "../../../shared/client-kernel/index";
import { newIdempotencyKey } from "../../../shared/utils.keys";
import { fetchAllPages } from "../../../shared/utils.pages";

const BASE = "/api/v1/identity";

export type UserStatus = "PENDING_APPROVAL" | "ACTIVE" | "SUSPENDED";

export interface IdentityIssuer {
  id: string;
  publicId: string;
  tenantId: string;
  issuerUrl: string;
  clientId: string;
  jwksUri?: string;
  allowedAlgs: readonly string[];
  mfaRequiredProd: boolean;
  externalParty: boolean;
  version: number;
}

export interface RegisterIssuerInput {
  id?: string;
  publicId?: string;
  tenantId?: string;
  issuerUrl: string;
  clientId: string;
  jwksUri?: string;
  allowedAlgs: readonly string[];
  mfaRequiredProd: boolean;
  externalParty: boolean;
}

export interface IdentityUser {
  id: string;
  publicId: string;
  tenantId: string;
  issuer: string;
  subject: string;
  email: string;
  displayName: string;
  status: UserStatus;
  groups: readonly string[];
  roles: readonly string[];
  approvedBy?: string;
  version: number;
}

export interface Member {
  id: string;
  subject: string;
  email: string;
  displayName: string;
  status: UserStatus;
  roles: readonly string[];
  version: number;
  lastActiveAt?: string;
  photoUpdatedAt?: string;
  self: boolean;
}

export interface MemberSettings {
  seatLimit: number | null;
  maxPhotoBytes: number | null;
  version: number;
}

export interface MemberSummary {
  total: number;
  active: number;
  pending: number;
  suspended: number;
  invited: number;
  roles: ReadonlyArray<{ role: string; count: number }>;
  settings: MemberSettings;
}

export interface MemberFilter {
  q?: string;
  role?: string;
  status?: UserStatus;
}

export interface AdminConnection {
  baseUrl: string;
  realm: string;
  clientId: string;
  inviteLifetimeHours: number | null;
  configured: boolean;
  version: number;
}

export type AdminConnectionInput = Omit<AdminConnection, "configured"> & { clientSecret: string };

export interface Invite {
  id: string;
  email: string;
  role: string;
  invitedByName: string;
  invitedAt: string;
  expiresAt?: string;
  version: number;
}

export interface MemberProfile {
  title: string;
  team: string;
  managerId: string;
  location: string;
  timezone: string;
  joinedOn: string;
  version: number;
}

export interface OrgPerson {
  id: string;
  email: string;
  displayName: string;
  roles: readonly string[];
  photoUpdatedAt?: string;
  self: boolean;
  profile: MemberProfile;
}

export interface OffboardingTransfer {
  category: string;
  assetId: string;
  receiverId: string;
}

export interface Offboarding {
  status: "SCHEDULED" | "RUNNING" | "COMPLETED" | "PARTIAL_FAILED" | "CANCELLED";
  executeAt: string;
  transfers: readonly OffboardingTransfer[] | null;
  failedStep?: string;
  failure?: string;
  version: number;
}

export interface OwnershipCategory {
  key: string;
  recorded: boolean;
  items: readonly { id: string; name: string }[];
}

export interface OffboardingPreview {
  userId: string;
  displayName: string;
  email: string;
  title: string;
  managerId: string;
  groups: readonly string[];
  roles: readonly string[];
  activeSessions: number;
  identityProviderConnected: boolean;
  categories: readonly OwnershipCategory[];
  offboarding?: Offboarding;
}

export interface OffboardingRequest {
  mode: "NOW" | "SCHEDULED";
  executeAt?: string;
  transfers: readonly OffboardingTransfer[];
}

export interface IdentitySession {
  id: string;
  publicId: string;
  tenantId: string;
  userId: string;
  issuer: string;
  subject: string;
  acr: string;
  amr: readonly string[];
  groupsSnapshot: readonly string[];
  stepUpAt?: string;
  revokedAt?: string;
  revokeReason?: string;
  expiresAt: string;
  version: number;
}

export interface GroupRoleMapping {
  id: string;
  publicId: string;
  tenantId: string;
  groupId: string;
  roleName: string;
  scope: string;
  status: string;
  approvedBy?: string;
  version: number;
}

export interface CreateGroupMappingInput {
  id?: string;
  publicId?: string;
  tenantId?: string;
  groupId: string;
  roleName: string;
  scope: string;
  status?: string;
}

export interface IdentityAuditEvent {
  id: string;
  publicId: string;
  tenantId: string;
  actorId: string;
  eventType: string;
  targetRef: string;
  detail: string;
  createdAt: string;
}

export interface TokenExchangeRequest {
  tenantId?: string;
  sessionId: string;
  agentId: string;
  delegatingSubject: string;
  targetAudience: string;
  requestedTtlSec: number;
}

export interface TokenExchangeResult {
  accessToken: string;
  tokenType: string;
  audience: string;
  agentId?: string;
  delegatingSubject?: string;
  expiresAt: string;
}

interface Envelope<T> {
  data?: T;
  code?: string;
  detail?: string;
  traceId?: string;
  errors?: ReadonlyArray<{ pointer?: string; detail?: string }>;
}

function decodeTenantFromJwt(token: string): string {
  try {
    const part = token.split(".")[1];
    if (!part) return "";
    const claims = JSON.parse(atob(part.replaceAll("-", "+").replaceAll("_", "/"))) as { tenantId?: string };
    return claims.tenantId ?? "";
  } catch {
    return "";
  }
}

export interface CiTrust {
  id: string;
  serviceName: string;
  environment: string;
  repositoryId: string;
  ownerIdCondition?: string;
  status: string;
  version: number;
}

export type CiTrustInput = Pick<CiTrust, "serviceName" | "environment" | "repositoryId"> & { ownerIdCondition: string; protectedRefs: readonly string[] };

export interface SourceRepository { repositoryId: string; owner: string; name: string; defaultBranch?: string; serviceRef?: string }

export class IdentityIntegrationHttpAdapter {
  constructor(private readonly baseUrl: string) {}

  public async listIssuers(token: string): Promise<Result<readonly IdentityIssuer[], Error>> {
    const res = await this.call<IdentityIssuer[]>("GET", `${BASE}/issuers`, token);
    if (!res.success) return res;
    return ok(res.data.data ?? []);
  }

  public async registerIssuer(token: string, input: RegisterIssuerInput): Promise<Result<IdentityIssuer, Error>> {
    const tenantId = input.tenantId || decodeTenantFromJwt(token);
    const id = input.id || `iss_${newIdempotencyKey()}`;
    const body = { ...input, id, publicId: input.publicId || id, tenantId, version: 1 };
    const res = await this.call<IdentityIssuer>("POST", `${BASE}/issuers`, token, body);
    if (!res.success) return res;
    return res.data.data ? ok(res.data.data) : err(new Error("Missing issuer in response"));
  }

  public async listUsers(token: string): Promise<Result<readonly IdentityUser[], Error>> {
    const res = await this.call<IdentityUser[]>("GET", `${BASE}/scim/v2/Users`, token);
    if (!res.success) return res;
    return ok(res.data.data ?? []);
  }

  public async approveUser(token: string, userId: string, expectedVersion: number): Promise<Result<IdentityUser, Error>> {
    const tenantId = decodeTenantFromJwt(token);
    const res = await this.call<IdentityUser>(
      "POST",
      `${BASE}/users:approve`,
      token,
      { tenantId, userId, expectedVersion },
      expectedVersion
    );
    if (!res.success) return res;
    return res.data.data ? ok(res.data.data) : err(new Error("Missing approved user in response"));
  }

  public async listMembers(token: string, filter: MemberFilter): Promise<Result<readonly Member[], Error>> {
    const query = new URLSearchParams(Object.entries(filter).filter(([, value]) => value)).toString();
    const res = await this.call<Member[]>("GET", `${BASE}/members${query ? `?${query}` : ""}`, token);
    return res.success ? ok(res.data.data ?? []) : res;
  }

  public async memberSummary(token: string): Promise<Result<MemberSummary, Error>> {
    const res = await this.call<MemberSummary>("GET", `${BASE}/member-summary`, token);
    if (!res.success) return res;
    return res.data.data ? ok(res.data.data) : err(new Error("Missing member summary in response"));
  }

  public async saveMemberSettings(token: string, settings: MemberSettings): Promise<Result<unknown, Error>> {
    return this.call("PUT", `${BASE}/member-settings`, token, settings, settings.version);
  }

  public async removeMember(token: string, userId: string, version: number): Promise<Result<unknown, Error>> {
    return this.call("DELETE", `${BASE}/users/${encodeURIComponent(userId)}`, token, undefined, version);
  }

  public async adminConnection(token: string): Promise<Result<AdminConnection | null, Error>> {
    const res = await this.call<AdminConnection>("GET", `${BASE}/idp-admin`, token);
    return res.success ? ok(res.data.data ?? null) : res;
  }

  public async saveAdminConnection(token: string, input: AdminConnectionInput): Promise<Result<unknown, Error>> {
    return this.call("PUT", `${BASE}/idp-admin`, token, input, input.version);
  }

  public async listInvites(token: string): Promise<Result<readonly Invite[], Error>> {
    const res = await this.call<Invite[]>("GET", `${BASE}/invites`, token);
    return res.success ? ok(res.data.data ?? []) : res;
  }

  public async invite(token: string, email: string, role: string): Promise<Result<unknown, Error>> {
    return this.call("POST", `${BASE}/invites`, token, { email, role });
  }

  public async resendInvite(token: string, id: string): Promise<Result<unknown, Error>> {
    return this.call("POST", `${BASE}/invites/${encodeURIComponent(id)}:resend`, token);
  }

  public async revokeInvite(token: string, id: string): Promise<Result<unknown, Error>> {
    return this.call("DELETE", `${BASE}/invites/${encodeURIComponent(id)}`, token);
  }

  public async changeInviteRole(token: string, id: string, role: string): Promise<Result<unknown, Error>> {
    return this.call("PUT", `${BASE}/invites/${encodeURIComponent(id)}/role`, token, { role });
  }

  public async changeMemberRole(token: string, userId: string, role: string, version: number): Promise<Result<unknown, Error>> {
    return this.call("PUT", `${BASE}/members/${encodeURIComponent(userId)}/role`, token, { role }, version);
  }

  public async listOrg(token: string): Promise<Result<readonly OrgPerson[], Error>> {
    const res = await this.call<OrgPerson[]>("GET", `${BASE}/org`, token);
    return res.success ? ok(res.data.data ?? []) : res;
  }

  public async saveProfile(token: string, userId: string, profile: MemberProfile): Promise<Result<unknown, Error>> {
    return this.call("PUT", `${BASE}/org/${encodeURIComponent(userId)}`, token, profile, profile.version);
  }

  public async saveOwnPhoto(token: string, data: string): Promise<Result<unknown, Error>> {
    return this.call("PUT", `${BASE}/me/photo`, token, { data });
  }

  public async removeOwnPhoto(token: string): Promise<Result<unknown, Error>> {
    return this.call("DELETE", `${BASE}/me/photo`, token);
  }

  public ownPhotoUrl(updatedAt: string): string {
    return `${this.baseUrl}${BASE}/me/photo?v=${encodeURIComponent(updatedAt)}`;
  }

  public memberPhotoUrl(userId: string, updatedAt: string): string {
    return `${this.baseUrl}${BASE}/members/${encodeURIComponent(userId)}/photo?v=${encodeURIComponent(updatedAt)}`;
  }

  public async listSessions(token: string, userId = ""): Promise<Result<readonly IdentitySession[], Error>> {
    const query = userId ? `?userId=${encodeURIComponent(userId)}` : "";
    const res = await this.call<IdentitySession[]>("GET", `${BASE}/sessions${query}`, token);
    if (!res.success) return res;
    return ok(res.data.data ?? []);
  }

  public async revokeSession(token: string, sessionId: string): Promise<Result<{ revoked: boolean; sessionId: string }, Error>> {
    const res = await this.call<{ revoked: boolean; sessionId: string }>("DELETE", `${BASE}/sessions/${encodeURIComponent(sessionId)}`, token);
    if (!res.success) return res;
    return res.data.data ? ok(res.data.data) : err(new Error("Missing revocation result in response"));
  }

  public async listGroupMappings(token: string): Promise<Result<readonly GroupRoleMapping[], Error>> {
    const res = await this.call<GroupRoleMapping[]>("GET", `${BASE}/group-mappings`, token);
    if (!res.success) return res;
    return ok(res.data.data ?? []);
  }

  public async createGroupMapping(token: string, input: CreateGroupMappingInput): Promise<Result<GroupRoleMapping, Error>> {
    const tenantId = input.tenantId || decodeTenantFromJwt(token);
    const id = input.id || `grp_${newIdempotencyKey()}`;
    const body = {
      ...input,
      id,
      publicId: input.publicId || id,
      tenantId,
      status: input.status ?? "PENDING",
      version: 1
    };
    const res = await this.call<GroupRoleMapping>("POST", `${BASE}/group-mappings`, token, body);
    if (!res.success) return res;
    return res.data.data ? ok(res.data.data) : err(new Error("Missing group mapping in response"));
  }

  public async approveGroupMapping(token: string, id: string, expectedVersion: number): Promise<Result<GroupRoleMapping, Error>> {
    const tenantId = decodeTenantFromJwt(token);
    const res = await this.call<GroupRoleMapping>(
      "POST",
      `${BASE}/group-mappings:approve`,
      token,
      { tenantId, id, expectedVersion },
      expectedVersion
    );
    if (!res.success) return res;
    return res.data.data ? ok(res.data.data) : err(new Error("Missing approved mapping in response"));
  }

  public async revokeGroupMapping(token: string, id: string, version: number): Promise<Result<{ revoked: boolean; id: string }, Error>> {
    const res = await this.call<{ revoked: boolean; id: string }>("DELETE", `${BASE}/group-mappings/${encodeURIComponent(id)}`, token, undefined, version);
    if (!res.success) return res;
    return res.data.data ? ok(res.data.data) : err(new Error("Missing revocation status in response"));
  }

  public async triggerReconciliation(token: string): Promise<Result<{ suspendedCount: number }, Error>> {
    const tenantId = decodeTenantFromJwt(token);
    const res = await this.call<{ suspendedCount: number }>("POST", `${BASE}/reconcile:trigger`, token, { tenantId });
    if (!res.success) return res;
    return res.data.data ? ok(res.data.data) : err(new Error("Missing reconciliation result in response"));
  }

  public async exchangeToken(token: string, req: TokenExchangeRequest): Promise<Result<TokenExchangeResult, Error>> {
    const tenantId = req.tenantId || decodeTenantFromJwt(token);
    const res = await this.call<TokenExchangeResult>("POST", `${BASE}/tokens:exchange`, token, { ...req, tenantId });
    if (!res.success) return res;
    return res.data.data ? ok(res.data.data) : err(new Error("Missing exchanged token in response"));
  }

  public async stepUpMfa(token: string, sessionId: string, amr: readonly string[]): Promise<Result<{ steppedUp: boolean; sessionId: string }, Error>> {
    const tenantId = decodeTenantFromJwt(token);
    const res = await this.call<{ steppedUp: boolean; sessionId: string }>("POST", `${BASE}/mfa:step-up`, token, { tenantId, sessionId, amr });
    if (!res.success) return res;
    return res.data.data ? ok(res.data.data) : err(new Error("Missing MFA step-up result in response"));
  }

  public async activateBreakglass(token: string, holderOne: string, holderTwo: string, reason: string): Promise<Result<{ activated: boolean }, Error>> {
    const tenantId = decodeTenantFromJwt(token);
    const res = await this.call<{ activated: boolean }>("POST", `${BASE}/break-glass:activate`, token, { tenantId, holderOne, holderTwo, reason });
    if (!res.success) return res;
    return res.data.data ? ok(res.data.data) : err(new Error("Missing break-glass status in response"));
  }

  public async listAuditLogs(token: string): Promise<Result<readonly IdentityAuditEvent[], Error>> {
    const res = await this.call<IdentityAuditEvent[]>("GET", `${BASE}/audit-logs`, token);
    if (!res.success) return res;
    return ok(res.data.data ?? []);
  }

  public async listCiTrusts(token: string): Promise<Result<readonly CiTrust[], Error>> {
    const res = await this.call<CiTrust[]>("GET", `${BASE}/ci-trust`, token);
    return res.success ? ok(res.data.data ?? []) : res;
  }

  public async listRepositories(token: string): Promise<Result<readonly SourceRepository[], Error>> {
    const res = await this.call<SourceRepository[]>("GET", "/api/v1/source-control/repositories", token);
    return res.success ? ok(res.data.data ?? []) : res;
  }

  public async addCiTrust(token: string, input: CiTrustInput): Promise<Result<unknown, Error>> {
    return this.call("POST", `${BASE}/ci-trust`, token, input);
  }

  public async approveCiTrust(token: string, id: string, version: number): Promise<Result<unknown, Error>> {
    return this.call("POST", `${BASE}/ci-trust/${encodeURIComponent(id)}:approve`, token, undefined, version);
  }

  public async removeCiTrust(token: string, id: string, version: number): Promise<Result<unknown, Error>> {
    return this.call("DELETE", `${BASE}/ci-trust/${encodeURIComponent(id)}`, token, undefined, version);
  }

  public async offboardingPreview(token: string, userId: string): Promise<Result<OffboardingPreview, Error>> {
    const res = await this.call<OffboardingPreview>("GET", `${BASE}/offboarding/${encodeURIComponent(userId)}/preview`, token);
    if (!res.success) return res;
    return res.data.data ? ok(res.data.data) : err(new Error("Missing offboarding preview in response"));
  }

  public async scheduleOffboarding(token: string, userId: string, input: OffboardingRequest): Promise<Result<Offboarding, Error>> {
    const res = await this.call<Offboarding>("POST", `${BASE}/offboarding/${encodeURIComponent(userId)}/schedule`, token, input);
    if (!res.success) return res;
    return res.data.data ? ok(res.data.data) : err(new Error("Missing offboarding in response"));
  }

  public async cancelOffboarding(token: string, userId: string, reason: string, version: number): Promise<Result<unknown, Error>> {
    return this.call("POST", `${BASE}/offboarding/${encodeURIComponent(userId)}/cancel`, token, { reason }, version);
  }

  private async call<T>(
    method: string,
    path: string,
    token: string,
    body?: unknown,
    version?: number
  ): Promise<Result<Envelope<T>, Error>> {
    try {
      const tenantId = decodeTenantFromJwt(token);
      const isMutation = method !== "GET";
      const { response, body: page } = await fetchAllPages(`${this.baseUrl}${path}`, {
        method,
        headers: {
          Authorization: `Bearer ${token}`,
          ...(tenantId ? { "X-Tenant-Id": tenantId } : {}),
          ...(isMutation ? { "Idempotency-Key": newIdempotencyKey() } : {}),
          ...(body !== undefined ? { "Content-Type": "application/json" } : {}),
          ...(version ? { "If-Match": `"${version}"` } : {})
        },
        ...(body !== undefined ? { body: JSON.stringify(body) } : {})
      });
      const payload = page as Envelope<T> | null;
      if (response.ok && payload) return ok(payload);
      const fieldText = payload?.errors?.map((item) => item.detail ?? item.pointer ?? "").filter(Boolean).join("; ");
      const baseMsg = fieldText || payload?.detail || `Request failed: HTTP ${response.status}`;
      return err(httpError(response.status, payload, payload?.traceId ? `${baseMsg} (trace ${payload.traceId})` : baseMsg));
    } catch (e) {
      return err(e instanceof Error ? e : new Error(String(e)));
    }
  }
}
