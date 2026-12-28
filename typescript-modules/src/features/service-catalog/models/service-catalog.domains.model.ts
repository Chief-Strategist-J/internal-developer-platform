export type DnsProvider = "ROUTE53" | "CLOUD_DNS" | "TERRAFORM";

export interface NetworkDomainModel {
  readonly id: string;
  readonly appId?: string;
  readonly hostname: string;
  readonly environment: string;
  readonly targetPort: number;
  readonly status: string;
  readonly dnsProvider?: DnsProvider;
  readonly dnsZoneRef?: string;
  readonly cloudConnectionId?: string;
  readonly gatewayId?: string;
  readonly primary: boolean;
  readonly redirectToHttps: boolean;
  readonly verification?: { readonly recordName: string; readonly expectedValue: string; readonly status: string };
  readonly version: number;
}

export interface DnsSettingsModel {
  readonly requestsPerSecond: number;
  readonly route53SigningRegion: string;
  readonly reconcileAfterSeconds: number;
  readonly reconcileBatchSize: number;
  readonly version: number;
}

export interface DnsRecordModel {
  readonly id: string;
  readonly type: string;
  readonly name: string;
  readonly ttl: number;
  readonly values: string[];
  readonly ownership: string;
  readonly state: string;
  readonly version: number;
}

export interface DomainRequest {
  readonly method: "POST" | "PUT" | "PATCH" | "DELETE";
  readonly path: string;
  readonly body?: unknown;
  readonly version?: number;
}
