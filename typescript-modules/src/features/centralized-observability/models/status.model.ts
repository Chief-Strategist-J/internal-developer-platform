/**
 * Blueprint: shapes and pure rules of probe regions and status pages, as the OpenAPI publishes them.
 */
export interface ProbeRegion {
  readonly id: string;
  readonly code: string;
  readonly label: string;
  readonly lat: number;
  readonly lon: number;
  readonly endpointUrl: string;
  readonly version: number;
}

export interface RegionInput {
  readonly code: string;
  readonly label: string;
  readonly lat: number | "";
  readonly lon: number | "";
  readonly endpointUrl: string;
  readonly secret: string;
}

export interface RegionStatus {
  readonly id: string;
  readonly label: string;
  readonly lat: number;
  readonly lon: number;
  readonly state: "OK" | "DEGRADED" | "OFFLINE" | "UNKNOWN";
  readonly medianMs: number | null;
  readonly deltaPercent: number | null;
}

export interface RegionReport {
  readonly asOf: string;
  readonly degradedPercent: number;
  readonly regions: readonly RegionStatus[];
}

export interface StatusComponent {
  readonly serviceName: string;
  readonly alias: string;
}

export interface StatusPage {
  readonly id: string;
  readonly name: string;
  readonly components: readonly StatusComponent[];
  readonly version: number;
}

export interface ShareLink {
  readonly id: string;
  readonly expiresAt: string;
  readonly revokedAt: string | null;
}

export interface StatusView {
  readonly asOf: string;
  readonly name: string;
  readonly components: readonly {
    readonly alias: string;
    readonly state: "DOWN" | "DEGRADED" | "UNKNOWN" | "OPERATIONAL";
    readonly uptimePercent: number | null;
    readonly days: readonly { readonly date: string; readonly status: "DOWN" | "SLOW" | "UP" | "NO_DATA" }[];
  }[];
}

/** Position of a place on an equirectangular map of the given size. */
export const mapPoint = (lat: number, lon: number, width: number, height: number) => ({ x: ((lon + 180) / 360) * width, y: ((90 - lat) / 180) * height });

/** 32 random bytes as unpadded base64url: the secret part of a private link. */
export function linkToken(): string {
  const bytes = crypto.getRandomValues(new Uint8Array(32));
  return btoa(String.fromCharCode(...bytes)).replaceAll("+", "-").replaceAll("/", "_").replaceAll("=", "");
}
