export interface CallerIdentityModel {
  readonly subjectId: string;
  readonly tenantId: string;
  readonly roles: readonly string[];
  readonly issuer: string;
  readonly expiresAt: string;
}

export interface AuthTokenModel {
  readonly accessToken: string;
  readonly tokenType: string;
  readonly expiresIn: number;
  readonly subjectId: string;
  readonly tenantId: string;
  readonly roles: readonly string[];
}

export interface PolicyEvaluationModel {
  readonly granted: boolean;
  readonly reason: string;
}

export interface IssueTokenInputModel {
  readonly subjectId: string;
  readonly tenantId: string;
  readonly roles: readonly string[];
}

export interface AccessGrantRequestModel {
  readonly id: string;
  readonly tenantId: string;
  readonly subjectId: string;
  readonly targetNamespace: string;
  readonly role: string;
  readonly reason: string;
  readonly durationSeconds: number;
  readonly approverRole: string;
  readonly idempotencyKey: string;
}

export interface AccessGrantRecordModel {
  readonly id: string;
  readonly tenantId: string;
  readonly subjectId: string;
  readonly targetNamespace: string;
  readonly role: string;
  readonly status: string;
  readonly expiresAt: string;
}

export interface UserBindingInputModel {
  readonly tenantId: string;
  readonly subjectId: string;
  readonly roleName: string;
}

export interface LeastPrivilegeAnalyzeInputModel {
  readonly roles: Readonly<Record<string, readonly { readonly resource: string; readonly action: string }[]>>;
  readonly usage: readonly { readonly role: string; readonly resource: string; readonly action: string; readonly hitCount: number }[];
  readonly staleHours: number;
}

export interface LeastPrivilegeReportModel {
  readonly findings: readonly { readonly role: string; readonly permission: { readonly resource: string; readonly action: string }; readonly reason: string }[];
}

export interface PermissionModel {
  readonly resource: string;
  readonly action: string;
}

export interface PermissionEntryModel extends PermissionModel {
  readonly area: string;
  readonly label: string;
  readonly sensitive?: boolean;
  readonly grantable: boolean;
}

export interface RoleModel {
  readonly name: string;
  readonly displayName: string;
  readonly description: string;
  readonly builtIn: boolean;
  readonly version: number;
  readonly permissions: readonly PermissionModel[];
  readonly holders: readonly string[];
}

export interface RoleMatrixModel {
  readonly roles: readonly RoleModel[];
  readonly permissions: readonly PermissionEntryModel[];
}

export interface SaveRoleInputModel {
  readonly displayName: string;
  readonly description: string;
  readonly permissions: readonly PermissionModel[];
}

export function roleAllows(role: RoleModel, wanted: PermissionModel): boolean {
  return (role.permissions ?? []).some((p) => (p.resource === "*" || p.resource === wanted.resource) && (p.action === "*" || p.action === wanted.action));
}

export function groupByArea(entries: readonly PermissionEntryModel[]): readonly (readonly [string, readonly PermissionEntryModel[]])[] {
  const areas = new Map<string, PermissionEntryModel[]>();
  for (const entry of entries) areas.set(entry.area, [...(areas.get(entry.area) ?? []), entry]);
  return [...areas];
}

export function togglePermission(role: RoleModel, wanted: PermissionModel): SaveRoleInputModel {
  const kept = (role.permissions ?? []).filter((p) => p.resource !== wanted.resource || p.action !== wanted.action);
  const permissions = kept.length < (role.permissions ?? []).length ? kept : [...kept, { resource: wanted.resource, action: wanted.action }];
  return { displayName: role.displayName, description: role.description, permissions };
}

export function matrixStats(matrix: RoleMatrixModel): { readonly people: number; readonly roles: number; readonly sensitive: number } {
  const sensitive = (matrix.permissions ?? []).filter((p) => p.sensitive);
  const holders = (roles: readonly RoleModel[]) => new Set(roles.flatMap((r) => r.holders)).size;
  return {
    people: holders(matrix.roles),
    roles: (matrix.roles ?? []).length,
    sensitive: holders((matrix.roles ?? []).filter((r) => sensitive.some((p) => roleAllows(r, p))))
  };
}
