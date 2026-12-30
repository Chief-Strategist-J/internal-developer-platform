import { FIELD_RULES } from "../../../shared/field-rules";
import type { IaCFieldError, IaCInputSpec } from "../adapter/infrastructure-as-code.adapter";
export type CloudProvider = "AWS" | "GCP" | "AZURE" | "HTTP";

export interface CloudIdentityModel {
  readonly principal: string;
  readonly accountOrProjectId: string;
  readonly verifiedAt: string;
}

export interface ConnectionDetailsModel {
  readonly connectionId: string;
  readonly identity?: CloudIdentityModel;
  readonly regions: readonly { readonly region: string; readonly status: string }[];
  readonly quotas: readonly { readonly service: string; readonly metric: string; readonly used: number; readonly limit: number; readonly region: string }[];
  readonly services: readonly { readonly name: string; readonly enabled: boolean }[];
  readonly errors: readonly string[];
}

export interface CloudConnectionModel {
  readonly connectionId: string;
  readonly name: string;
  readonly provider: CloudProvider;
  readonly authType: string;
  readonly status: string;
  readonly defaultRegion: string;
  readonly allowedRegions: readonly string[] | null;
  readonly identity?: CloudIdentityModel;
  readonly version: number;
  readonly accountId?: string;
  readonly roleArn?: string;
  readonly projectId?: string;
  readonly serviceAccount?: string;
  readonly credentialReference?: string;
  readonly azureTenantId?: string;
  readonly clientId?: string;
  readonly subscriptionId?: string;
  readonly baseUrl?: string;
  readonly healthPath?: string;
  readonly allowedPrivateCidr?: string;
  readonly tenantId: string;
  readonly createdBy?: string;
  readonly approvedBy?: string;
}

export interface AllowedHostModel {
  readonly host: string;
  readonly createdBy: string;
}

export interface StoredTokenModel {
  readonly path: string;
  readonly publicId: string;
}

export interface TrustSetupModel {
  readonly provider: CloudProvider;
  readonly issuer: string;
  readonly subject: string;
  readonly audience: string;
}

export interface ConnectionDraft {
  readonly provider: CloudProvider;
  readonly name: string;
  readonly defaultRegion: string;
  readonly allowedRegions: string;
  readonly token: string;
  readonly keyAddress: string;
  readonly fields: Readonly<Record<string, string>>;
}

export interface ConnectionField {
  readonly pattern?: string;
  readonly title?: string;
  readonly key: keyof CloudConnectionModel & string;
  readonly label: string;
  readonly help: string;
}

export interface ProviderModel {
  readonly provider: CloudProvider;
  readonly label: string;
  readonly authType: string;
  readonly usesRegions: boolean;
  readonly usesToken: boolean;
  readonly grant: string;
  readonly fields: readonly ConnectionField[];
}

export const CONNECTOR_PROVIDERS: readonly ProviderModel[] = [
  {
    provider: "AWS", label: "Amazon Web Services", authType: "WEB_IDENTITY_FEDERATION", usesRegions: true, usesToken: false,
    grant: "In IAM, add the issuer as an OpenID Connect provider and create a role that trusts this audience and subject. Grant only the permissions you need, never AdministratorAccess or wildcards.",
    fields: [{ key: "accountId", ...FIELD_RULES.awsAccountId, label: "Account ID (12 digits)", help: "The AWS account the role belongs to. Cannot be changed later." }, { key: "roleArn", ...FIELD_RULES.awsRoleArn, label: "Role ARN", help: "The IAM role you created to trust the values above." }]
  },
  {
    provider: "GCP", label: "Google Cloud", authType: "WORKLOAD_IDENTITY_FEDERATION", usesRegions: true, usesToken: false,
    grant: "Create a workload identity pool provider for the issuer, allow this audience, and let this subject impersonate the service account. Do not grant Owner or Editor.",
    fields: [
      { key: "projectId", ...FIELD_RULES.gcpProjectId, label: "Project ID", help: "The Google Cloud project to connect. Cannot be changed later." },
      { key: "serviceAccount", ...FIELD_RULES.gcpServiceAccount, label: "Service account email", help: "The service account the platform impersonates." },
      { key: "credentialReference", label: "Provider resource name (projects/NUMBER/locations/global/workloadIdentityPools/POOL/providers/PROVIDER)", help: "The workload identity provider you created. In it, add the audience shown above as an allowed audience." }
    ]
  },
  {
    provider: "AZURE", label: "Microsoft Azure", authType: "WORKLOAD_IDENTITY_FEDERATION", usesRegions: true, usesToken: false,
    grant: "On the app registration, add a federated credential with this issuer, subject and audience, then assign it a narrow role on the subscription, never Owner.",
    fields: [{ key: "azureTenantId", label: "Directory (tenant) ID", help: "From the Entra ID overview page." }, { key: "clientId", label: "Application (client) ID", help: "The app registration that holds the federated credential." }, { key: "subscriptionId", label: "Subscription ID", help: "The subscription the app has a role on." }]
  },
  {
    provider: "HTTP", label: "HTTP service", authType: "BEARER_TOKEN", usesRegions: false, usesToken: true,
    grant: "The token is stored in secrets management and is never shown again.",
    fields: [{ key: "baseUrl", label: "Base URL (https)", help: "Address of the service, without query or credentials." }, { key: "healthPath", label: "Health check path (starts with /)", help: "Called with the token; a 2xx answer means connected." }]
  }
];

export const providerModel = (provider: CloudProvider): ProviderModel =>
  CONNECTOR_PROVIDERS.find((p) => p.provider === provider) ?? CONNECTOR_PROVIDERS[0]!;

export const needsApproval = (c: CloudConnectionModel): boolean => c.provider !== "HTTP" && !c.approvedBy && c.status !== "DISCONNECTED";

export const identityOf = (c: CloudConnectionModel): string =>
  providerModel(c.provider).fields.map((f) => `${f.label}: ${String(c[f.key] ?? "")}`).join("; ");

export const emptyDraft = (provider: CloudProvider): ConnectionDraft => ({
  provider, name: "", defaultRegion: "", allowedRegions: "", token: "", keyAddress: "", fields: {}
});

/** Sends only the inputs the module declares and the user filled, in their declared types. */
export function moduleInputs(specs: readonly IaCInputSpec[], values: Readonly<Record<string, string>>): Record<string, string | number | boolean> {
  return Object.fromEntries(specs.flatMap((spec) => {
    const value = values[spec.Name]?.trim();
    if (!value) return [];
    return [[spec.Name, spec.Type === "bool" ? value === "true" : spec.Type === "int" ? Number(value) : value]];
  }));
}

/** Splits server field errors into those next to a shown field and the rest. */
export function placeFieldErrors(errors: readonly IaCFieldError[], pointers: readonly string[]) {
  return {
    byPointer: Object.fromEntries(errors.filter((e) => pointers.includes(e.pointer)).map((e) => [e.pointer, e.detail])) as Record<string, string | undefined>,
    unmatched: errors.filter((e) => !pointers.includes(e.pointer))
  };
}
