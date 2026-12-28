import { BaseState } from "../../../shared/client-kernel/index";
import { ServiceDescriptorModel } from "../models/service-catalog.model";
import { DnsRecordModel, DnsSettingsModel, NetworkDomainModel } from "../models/service-catalog.domains.model";

export class ServiceCatalogState extends BaseState {
  public services: ServiceDescriptorModel[] = [];
  public selectedService: ServiceDescriptorModel | null = null;
  public filterKeyword = "";
  public filterLifecycle = "all";
  public domains: NetworkDomainModel[] = [];
  public selectedDomainId = "";
  public domainRecords: DnsRecordModel[] = [];
  public certificateStatus = "";
  public cloudConnections: Array<{ value: string; label: string }> = [];
  public domainBusy = false;
  public dnsSettings: DnsSettingsModel | null = null;
  public domainError = "";

  public reset(): void {
    this.domains = [];
    this.selectedDomainId = "";
    this.domainRecords = [];
    this.certificateStatus = "";
    this.cloudConnections = [];
    this.domainBusy = false;
    this.dnsSettings = null;
    this.domainError = "";
    this.services = [];
    this.selectedService = null;
    this.filterKeyword = "";
    this.filterLifecycle = "all";
    this.isLoading = false;
    this.hasError = false;
    this.errorMessage = null;
    this.lastTraceId = null;
  }
}
