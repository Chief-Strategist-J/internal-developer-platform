import { BaseController } from "../../../shared/client-kernel/index";
import { RoleBasedAccessControlState } from "../state/role-based-access-control.state";
import { RoleBasedAccessControlApiPort } from "../adapter/role-based-access-control.adapter";
import {
  AccessGrantRequestModel,
  IssueTokenInputModel,
  LeastPrivilegeAnalyzeInputModel,
  RoleModel,
  SaveRoleInputModel,
  UserBindingInputModel
} from "../models/role-based-access-control.model";
import { AccessRequestModel, AccessSettingsModel, FileAccessRequestModel, RequestStatus } from "../models/access-request.model";

export class RoleBasedAccessControlController extends BaseController<RoleBasedAccessControlState> {
  private readonly apiPort: RoleBasedAccessControlApiPort;

  constructor(state: RoleBasedAccessControlState, apiPort: RoleBasedAccessControlApiPort) {
    super(state);
    this.apiPort = apiPort;
  }

  public async login(input: IssueTokenInputModel, traceId?: string): Promise<boolean> {
    this.setPending(traceId);
    try {
      const tokenResult = await this.apiPort.issueToken(input, traceId);
      if (!tokenResult.success) {
        this.setFailure(tokenResult.error, traceId);
        return false;
      }
      this.state.token = tokenResult.data.accessToken;
      const identityResult = await this.apiPort.getCallerIdentity(tokenResult.data.accessToken, traceId);
      if (!identityResult.success) {
        this.setFailure(identityResult.error, traceId);
        return false;
      }
      this.state.identity = identityResult.data;
      this.setSuccess(traceId);
      return true;
    } catch (e) {
      this.setFailure(e instanceof Error ? e : new Error(String(e)), traceId);
      return false;
    }
  }

  public async evaluateAccess(resource: string, action: string, traceId?: string): Promise<boolean> {
    if (!this.state.token) {
      this.setFailure(new Error("No active session"), traceId);
      return false;
    }
    this.setPending(traceId);
    try {
      const result = await this.apiPort.evaluatePolicy(resource, action, this.state.token, traceId);
      if (result.success) {
        this.state.lastEvaluation = result.data;
        this.setSuccess(traceId);
        return result.data.granted;
      }
      this.setFailure(result.error, traceId);
      return false;
    } catch (e) {
      this.setFailure(e instanceof Error ? e : new Error(String(e)), traceId);
      return false;
    }
  }

  public async revokeCurrentSession(adminToken: string, traceId?: string): Promise<boolean> {
    if (!this.state.identity) {
      return false;
    }
    this.setPending(traceId);
    try {
      const result = await this.apiPort.revokeSession(this.state.identity.subjectId, adminToken, traceId);
      if (result.success) {
        this.state.isRevoked = true;
        this.setSuccess(traceId);
        return true;
      }
      this.setFailure(result.error, traceId);
      return false;
    } catch (e) {
      this.setFailure(e instanceof Error ? e : new Error(String(e)), traceId);
      return false;
    }
  }

  public async requestJITAccess(input: AccessGrantRequestModel, traceId?: string): Promise<boolean> {
    if (!this.state.token) {
      this.setFailure(new Error("No active session"), traceId);
      return false;
    }
    this.setPending(traceId);
    try {
      const result = await this.apiPort.requestJITAccess(input, this.state.token, traceId);
      if (result.success) {
        this.state.activeGrants = [...this.state.activeGrants, result.data];
        this.setSuccess(traceId);
        return true;
      }
      this.setFailure(result.error, traceId);
      return false;
    } catch (e) {
      this.setFailure(e instanceof Error ? e : new Error(String(e)), traceId);
      return false;
    }
  }

  public async validateRoleHierarchy(edges: Readonly<Record<string, readonly string[]>>, traceId?: string): Promise<boolean> {
    if (!this.state.token) {
      this.setFailure(new Error("No active session"), traceId);
      return false;
    }
    this.setPending(traceId);
    try {
      const result = await this.apiPort.validateRoleHierarchy(edges, this.state.token, traceId);
      if (result.success) {
        this.state.hierarchyValid = true;
        this.setSuccess(traceId);
        return true;
      }
      this.state.hierarchyValid = false;
      this.setFailure(result.error, traceId);
      return false;
    } catch (e) {
      this.state.hierarchyValid = false;
      this.setFailure(e instanceof Error ? e : new Error(String(e)), traceId);
      return false;
    }
  }

  public async analyzeLeastPrivilege(input: LeastPrivilegeAnalyzeInputModel, traceId?: string): Promise<boolean> {
    if (!this.state.token) {
      this.setFailure(new Error("No active session"), traceId);
      return false;
    }
    this.setPending(traceId);
    try {
      const result = await this.apiPort.analyzeLeastPrivilege(input, this.state.token, traceId);
      if (result.success) {
        this.state.leastPrivilegeReport = result.data;
        this.setSuccess(traceId);
        return true;
      }
      this.setFailure(result.error, traceId);
      return false;
    } catch (e) {
      this.setFailure(e instanceof Error ? e : new Error(String(e)), traceId);
      return false;
    }
  }

  public async bindUserRole(input: UserBindingInputModel, traceId?: string): Promise<boolean> {
    if (!this.state.token) {
      this.setFailure(new Error("No active session"), traceId);
      return false;
    }
    this.setPending(traceId);
    try {
      const result = await this.apiPort.bindUserRole(input, this.state.token, traceId);
      if (result.success) {
        this.setSuccess(traceId);
        return true;
      }
      this.setFailure(result.error, traceId);
      return false;
    } catch (e) {
      this.setFailure(e instanceof Error ? e : new Error(String(e)), traceId);
      return false;
    }
  }

  public async revokeJITAccess(grantId: string, traceId?: string): Promise<boolean> {
    if (!this.state.token) {
      this.setFailure(new Error("No active session"), traceId);
      return false;
    }
    this.setPending(traceId);
    try {
      const result = await this.apiPort.revokeJITAccess(grantId, this.state.token, traceId);
      if (result.success) {
        this.state.activeGrants = this.state.activeGrants.filter(g => g.id !== grantId);
        this.setSuccess(traceId);
        return true;
      }
      this.setFailure(result.error, traceId);
      return false;
    } catch (e) {
      this.setFailure(e instanceof Error ? e : new Error(String(e)), traceId);
      return false;
    }
  }

  public async claimExclusiveRole(input: UserBindingInputModel, traceId?: string): Promise<boolean> {
    if (!this.state.token) {
      this.setFailure(new Error("No active session"), traceId);
      return false;
    }
    this.setPending(traceId);
    try {
      const result = await this.apiPort.claimExclusiveRole(input, this.state.token, traceId);
      if (result.success) {
        this.setSuccess(traceId);
        return true;
      }
      this.setFailure(result.error, traceId);
      return false;
    } catch (e) {
      this.setFailure(e instanceof Error ? e : new Error(String(e)), traceId);
      return false;
    }
  }

  public loadRoleMatrix(): Promise<boolean> {
    return this.changeRoles(async () => ({ success: true }));
  }

  public saveRole(role: RoleModel | null, input: SaveRoleInputModel): Promise<boolean> {
    return this.changeRoles((token) => this.apiPort.saveRole(role, input, token));
  }

  public deleteRole(role: RoleModel): Promise<boolean> {
    return this.changeRoles((token) => this.apiPort.deleteRole(role, token));
  }

  public setRoleMember(input: UserBindingInputModel, member: boolean): Promise<boolean> {
    return this.changeRoles((token) => member ? this.apiPort.bindUserRole(input, token) : this.apiPort.unbindUserRole(input, token));
  }

  public async loadAccessRequests(status: RequestStatus): Promise<boolean> {
    const token = this.state.token;
    if (!token) return false;
    const [summary, requests, seats] = await Promise.all([
      this.apiPort.getAccessSummary(token),
      this.apiPort.listAccessRequests(status, token),
      this.apiPort.getSeats(token)
    ]);
    if (summary.success) this.state.accessSummary = summary.data;
    if (requests.success) this.state.accessRequests = requests.data;
    this.state.seats = seats.success ? seats.data : null;
    const failure = !summary.success ? summary.error : !requests.success ? requests.error : null;
    if (failure) this.setFailure(failure);
    return !failure;
  }

  public fileAccessRequest(input: FileAccessRequestModel, status: RequestStatus): Promise<boolean> {
    return this.changeAccess((token) => this.apiPort.fileAccessRequest(input, token), () => this.loadAccessRequests(status));
  }

  public decideAccessRequest(request: AccessRequestModel, verb: "approve" | "decline" | "cancel", reason: string): Promise<boolean> {
    return this.changeAccess((token) => this.apiPort.decideAccessRequest(request, verb, reason, token), () => this.loadAccessRequests("PENDING"));
  }

  public saveAccessSettings(settings: AccessSettingsModel, status: RequestStatus): Promise<boolean> {
    return this.changeAccess((token) => this.apiPort.saveAccessSettings(settings, token), () => this.loadAccessRequests(status));
  }

  public async loadGuests(): Promise<boolean> {
    const token = this.state.token;
    if (!token) return false;
    const guests = await this.apiPort.listGuests(token);
    if (guests.success) this.state.guests = guests.data;
    else this.setFailure(guests.error);
    return guests.success;
  }

  public async previewExtension(grantIds: readonly string[], days: number): Promise<boolean> {
    const token = this.state.token;
    this.state.extensionPreview = null;
    if (!token || !grantIds.length || days <= 0) return false;
    const preview = await this.apiPort.changeGuests("preview", grantIds, days, token);
    if (!preview.success) {
      this.setFailure(preview.error);
      return false;
    }
    this.setSuccess();
    this.state.extensionPreview = preview.data;
    return true;
  }

  public changeGuests(verb: "bulk-extend" | "bulk-revoke", grantIds: readonly string[], days: number): Promise<boolean> {
    return this.changeAccess(async (token) => {
      const result = await this.apiPort.changeGuests(verb, grantIds, days, token);
      if (result.success) {
        this.state.extensionPreview = null;
        this.state.lastBatch = verb === "bulk-extend" ? result.data : null;
      }
      return result;
    }, () => this.loadGuests());
  }

  public undoExtension(batchId: string): Promise<boolean> {
    return this.changeAccess(async (token) => {
      const result = await this.apiPort.undoExtension(batchId, token);
      if (result.success) this.state.lastBatch = null;
      return result;
    }, () => this.loadGuests());
  }

  private changing = false;

  private async changeAccess(change: (token: string) => Promise<{ success: true } | { success: false; error: Error }>, reload: () => Promise<boolean>): Promise<boolean> {
    const token = this.state.token;
    if (!token) {
      this.setFailure(new Error("No active session"));
      return false;
    }
    // A second click while the first change is still in flight must not send it again.
    if (this.changing) return false;
    this.changing = true;
    try {
      this.setPending();
      const changed = await change(token);
      this.setSuccess();
      await reload();
      if (!changed.success) this.setFailure(changed.error);
      return changed.success;
    } finally {
      this.changing = false;
    }
  }

  // Reads the matrix again after every change, also a refused one, so the screen shows what the server holds.
  private async changeRoles(change: (token: string) => Promise<{ success: true } | { success: false; error: Error }>): Promise<boolean> {
    const token = this.state.token;
    if (!token) {
      this.setFailure(new Error("No active session"));
      return false;
    }
    // A second click while the first change is still in flight must not send it again.
    if (this.changing) return false;
    this.changing = true;
    try {
      this.setPending();
      const changed = await change(token);
      const matrix = await this.apiPort.getRoleMatrix(token);
      if (matrix.success) {
        this.state.roleMatrix = matrix.data;
      }
      const failure = !changed.success ? changed.error : !matrix.success ? matrix.error : null;
      if (failure) {
        this.setFailure(failure);
        return false;
      }
      this.setSuccess();
      return true;
    } finally {
      this.changing = false;
    }
  }
}
