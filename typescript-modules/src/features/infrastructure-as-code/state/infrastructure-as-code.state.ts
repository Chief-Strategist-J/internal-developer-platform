import { BaseState } from "../../../shared/client-kernel/index";
import { type AllowedHostModel, type CloudConnectionModel, type ConnectionDetailsModel, type ConnectionDraft, emptyDraft, type TrustSetupModel } from "../models/infrastructure-as-code.model";

export class CloudConnectionsState extends BaseState {
  public connections: readonly CloudConnectionModel[] = [];
  public trust: readonly TrustSetupModel[] = [];
  public privateRanges: readonly string[] = [];
  public secretPrefix = "";
  public hosts: readonly AllowedHostModel[] = [];
  public approvals: readonly CloudConnectionModel[] = [];
  public isAdmin = false;
  public hostDraft = "";
  public draft: ConnectionDraft = emptyDraft("AWS");
  public editing: CloudConnectionModel | null = null;
  public details: ConnectionDetailsModel | null = null;

  public loaded = false;

  public reset(): void {
    this.loaded = false;
    this.isLoading = false;
    this.hasError = false;
    this.errorMessage = null;
    this.connections = [];
    this.trust = [];
    this.privateRanges = [];
    this.secretPrefix = "";
    this.hosts = [];
    this.approvals = [];
    this.isAdmin = false;
    this.hostDraft = "";
    this.draft = emptyDraft("AWS");
    this.editing = null;
    this.details = null;
  }
}
