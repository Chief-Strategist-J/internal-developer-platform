import { BaseState } from "../../../shared/client-kernel/index";
import {
  AccessGrantRecordModel,
  CallerIdentityModel,
  LeastPrivilegeReportModel,
  PolicyEvaluationModel,
  RoleMatrixModel
} from "../models/role-based-access-control.model";
import { AccessRequestModel, AccessSummaryModel, ExtensionResultModel, GuestGrantModel, SeatModel } from "../models/access-request.model";

export class RoleBasedAccessControlState extends BaseState {
  public token: string | null = null;
  public identity: CallerIdentityModel | null = null;
  public lastEvaluation: PolicyEvaluationModel | null = null;
  public isRevoked = false;
  public activeGrants: readonly AccessGrantRecordModel[] = [];
  public leastPrivilegeReport: LeastPrivilegeReportModel | null = null;
  public hierarchyValid: boolean | null = null;
  public roleMatrix: RoleMatrixModel | null = null;

  public accessSummary: AccessSummaryModel | null = null;
  public accessRequests: readonly AccessRequestModel[] = [];
  public seats: SeatModel | null = null;
  public guests: readonly GuestGrantModel[] = [];
  public extensionPreview: ExtensionResultModel | null = null;
  public lastBatch: ExtensionResultModel | null = null;

  public reset(): void {
    this.accessSummary = null;
    this.accessRequests = [];
    this.seats = null;
    this.guests = [];
    this.extensionPreview = null;
    this.lastBatch = null;
    this.token = null;
    this.identity = null;
    this.lastEvaluation = null;
    this.isRevoked = false;
    this.activeGrants = [];
    this.leastPrivilegeReport = null;
    this.hierarchyValid = null;
    this.roleMatrix = null;
    this.isLoading = false;
    this.hasError = false;
    this.errorMessage = null;
    this.lastTraceId = null;
  }
}
