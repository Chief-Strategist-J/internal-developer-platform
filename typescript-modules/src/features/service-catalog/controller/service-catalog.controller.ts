import { BaseController } from "../../../shared/client-kernel/index";
import { ServiceCatalogState } from "../state/service-catalog.state";
import { ServiceCatalogApiPort } from "../adapter/service-catalog.adapter";
import { RegisterServiceInputModel, ServiceDescriptorModel } from "../models/service-catalog.model";
import { DnsRecordModel, DnsSettingsModel, DomainRequest, NetworkDomainModel } from "../models/service-catalog.domains.model";
import { rowsOf } from "../../../shared/utils.live";

export class ServiceCatalogController extends BaseController<ServiceCatalogState> {
  private readonly apiPort: ServiceCatalogApiPort;

  constructor(state: ServiceCatalogState, apiPort: ServiceCatalogApiPort) {
    super(state);
    this.apiPort = apiPort;
  }

  public setFilter(keyword: string, lifecycle: string): void {
    this.state.filterKeyword = keyword;
    this.state.filterLifecycle = lifecycle;
  }

  public selectService(service: ServiceDescriptorModel | null): void {
    this.state.selectedService = service;
  }

  public async fetchCatalog(token: string, traceId?: string): Promise<boolean> {
    this.setPending(traceId);
    try {
      const result = await this.apiPort.listServices(token, traceId);
      if (result.success) {
        this.state.services = result.data;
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

  public async registerNewService(input: RegisterServiceInputModel, token: string, traceId?: string): Promise<ServiceDescriptorModel | null> {
    this.setPending(traceId);
    try {
      const result = await this.apiPort.registerService(input, token, traceId);
      if (result.success) {
        this.state.services = [result.data, ...this.state.services];
        this.state.selectedService = result.data;
        this.setSuccess(traceId);
        return result.data;
      }
      this.setFailure(result.error, traceId);
      return null;
    } catch (e) {
      this.setFailure(e instanceof Error ? e : new Error(String(e)), traceId);
      return null;
    }
  }

  public async loadDomains(token: string): Promise<void> {
    const [domains, connections, settings] = await Promise.all([
      this.apiPort.read("/api/v1/domains", token),
      this.apiPort.read("/api/v1/cloud-connections", token),
      this.apiPort.read("/api/v1/dns-settings", token)
    ]);
    this.state.domainError = domains.success ? "" : domains.error.message;
    this.state.dnsSettings = settings.success ? (settings.data as DnsSettingsModel) : null;
    if (domains.success) this.state.domains = (domains.data ?? []) as NetworkDomainModel[];
    if (connections.success) {
      this.state.cloudConnections = rowsOf(connections.data).map((c) => ({ value: String(c["connectionId"]), label: `${String(c["name"] ?? c["connectionId"])} (${String(c["provider"])})` }));
    }
  }

  public async selectDomain(id: string, token: string): Promise<void> {
    this.state.selectedDomainId = id;
    this.state.domainRecords = [];
    this.state.certificateStatus = "";
    if (!id) return;
    const base = `/api/v1/domains/${encodeURIComponent(id)}`;
    const [records, certificate] = await Promise.all([
      this.apiPort.read(`${base}/records`, token),
      this.apiPort.read(`${base}/certificate-status`, token)
    ]);
    if (records.success) this.state.domainRecords = (records.data ?? []) as DnsRecordModel[];
    else this.state.domainError = records.error.message;
    if (certificate.success) this.state.certificateStatus = (certificate.data as { status: string }).status;
  }

  public async changeDomain(request: DomainRequest, token: string): Promise<boolean> {
    this.state.domainBusy = true;
    const result = await this.apiPort.send(request, token);
    await this.loadDomains(token);
    const selected = this.state.domains.some((d) => d.id === this.state.selectedDomainId) ? this.state.selectedDomainId : "";
    await this.selectDomain(selected, token);
    this.state.domainBusy = false;
    if (!result.success) this.state.domainError = result.error.message;
    return result.success;
  }
}
