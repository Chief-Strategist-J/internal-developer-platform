/**
 * ================================================================================
 * JOURNEY CONTEXT & DUAL-VERIFICATION TEST PARAMETERS
 * ================================================================================
 * Enforces:
 * - TS-05: Collision-free synthetic identifiers per test run.
 * - TS-07: Deterministic bounded polling (zero hardcoded blind sleep).
 * - TS-08: Explicit test.* parameters (timeouts, viewport budgets, tolerances).
 * - TS-32: Synthetic test data only (never production credentials/PII).
 * ================================================================================
 */

import { expect, type APIRequestContext } from "@playwright/test";

export interface TestParameters {
  readonly portalBaseUrl: string;
  readonly pollTotalTimeoutMs: number;
  readonly pollIntervalMs: number;
  readonly maxHorizontalOverflowPx: number;
  readonly maxCrossPageHeightDeltaPx: number;
  readonly minTouchTargetPx: number;
}

export const TEST_PARAMS: TestParameters = {
  portalBaseUrl: process.env["PORTAL_BASE_URL"] ?? "http://localhost:7007",
  pollTotalTimeoutMs: Number(process.env["TEST_POLL_TOTAL_TIMEOUT_MS"] ?? "15000"),
  pollIntervalMs: Number(process.env["TEST_POLL_INTERVAL_MS"] ?? "250"),
  maxHorizontalOverflowPx: 0,
  maxCrossPageHeightDeltaPx: 0,
  minTouchTargetPx: 32
};

export interface PortalModuleDef {
  readonly id: string;
  readonly name: string;
  readonly navName?: string;
  readonly category: string;
  readonly planned: boolean;
  readonly hasConsole: boolean;
}

export const PORTAL_MODULES: readonly PortalModuleDef[] = [
  { id: "cluster-overview", name: "Cluster overview", category: "Delivery", planned: false, hasConsole: true },
  { id: "deployment-orchestrator", name: "Deployments", category: "Delivery", planned: false, hasConsole: true },
  { id: "automated-rollback", name: "Automated rollback", navName: "Rollback", category: "Delivery", planned: false, hasConsole: true },
  { id: "deployment-strategies", name: "Deployment strategies", category: "Delivery", planned: false, hasConsole: true },
  { id: "gitops-reconciliation", name: "GitOps Reconciliation", category: "Delivery", planned: false, hasConsole: true },
  { id: "source-control-integration", name: "Source control", category: "Delivery", planned: false, hasConsole: true },
  { id: "environment-management", name: "Environments", category: "Environments", planned: false, hasConsole: true },
  { id: "infrastructure-as-code", name: "Infrastructure as code", category: "Infrastructure", planned: false, hasConsole: true },
  { id: "kubernetes-workload-provisioning", name: "Workloads", category: "Compute & Scaling", planned: false, hasConsole: true },
  { id: "autoscaling", name: "Autoscaling", category: "Compute & Scaling", planned: false, hasConsole: true },
  { id: "disaster-recovery", name: "Disaster recovery", category: "Resilience", planned: false, hasConsole: true },
  { id: "policy-as-code", name: "Policies", category: "Security", planned: false, hasConsole: true },
  { id: "image-security", name: "Image security", category: "Security", planned: false, hasConsole: true },
  { id: "role-based-access-control", name: "Role-Based Access Control", category: "Security", planned: false, hasConsole: true },
  { id: "identity-integration", name: "Identity", category: "Security", planned: false, hasConsole: true },
  { id: "secrets-management", name: "Secrets", category: "Security", planned: false, hasConsole: true },
  { id: "self-service-provisioning", name: "Self-service", category: "Developer Experience", planned: false, hasConsole: true },
  { id: "service-templates", name: "Service templates", category: "Developer Experience", planned: false, hasConsole: false },
  { id: "service-catalog", name: "Service catalog", category: "Developer Experience", planned: false, hasConsole: true },
  { id: "developer-portal", name: "Developer portal", category: "Developer Experience", planned: true, hasConsole: false },
  { id: "cost-allocation", name: "Cost allocation", category: "Financial Operations", planned: false, hasConsole: true },
  { id: "platform-regime", name: "Regulatory regime", category: "Governance", planned: false, hasConsole: true },
  { id: "platform-audit-trail", name: "Audit trail", category: "Governance", planned: false, hasConsole: true },
  { id: "health-checks", name: "Health checks", category: "Observability", planned: false, hasConsole: false },
  { id: "centralized-observability", name: "Observability", category: "Observability", planned: true, hasConsole: false },
  { id: "slo-management", name: "Service Level Objectives", category: "Site Reliability Engineering", planned: false, hasConsole: true },
  { id: "incident-management", name: "Incidents", category: "Site Reliability Engineering", planned: true, hasConsole: false },
  { id: "master-data", name: "Master data", category: "Administration", planned: false, hasConsole: true }
];

export class JourneyContext {
  public readonly runTokenSuffix: string;
  public authToken = "";
  public createdServiceId = "";
  public createdMasterEntry = "";

  public constructor() {
    const stamp = Date.now().toString(36);
    const rand = Math.random().toString(36).slice(2, 7);
    this.runTokenSuffix = `${stamp}${rand}`;
  }

  public uniqueIdentifier(prefix: string): string {
    return `${prefix}-${this.runTokenSuffix}`;
  }

  public tenantIdFromToken(): string {
    try {
      const part = this.authToken.split(".")[1] ?? "";
      const payload = JSON.parse(Buffer.from(part.replaceAll("-", "+").replaceAll("_", "/"), "base64").toString("utf8")) as {
        tenantId?: string;
      };
      return payload.tenantId ?? "tenant-fintech";
    } catch {
      return "tenant-fintech";
    }
  }

  public async verifyServiceExistsInApi(request: APIRequestContext, serviceId: string): Promise<void> {
    const tenantId = this.tenantIdFromToken();
    await expect
      .poll(
        async () => {
          const response = await request.get("/api/v1/services", {
            headers: {
              Authorization: `Bearer ${this.authToken}`,
              "X-Tenant-ID": tenantId
            }
          });
          if (!response.ok()) return false;
          const body = (await response.json()) as { data?: Array<{ id?: string }> };
          const list = Array.isArray(body.data) ? body.data : [];
          return list.some((item) => item.id === serviceId);
        },
        {
          timeout: TEST_PARAMS.pollTotalTimeoutMs,
          intervals: [TEST_PARAMS.pollIntervalMs, TEST_PARAMS.pollIntervalMs * 2]
        }
      )
      .toBe(true);
  }
}
