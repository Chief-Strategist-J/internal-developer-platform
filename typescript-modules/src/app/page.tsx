"use client";

import React, { useState, useMemo } from "react";
import {
  ServiceCatalogState,
  ServiceCatalogController,
  ServiceCatalogHttpAdapter,
  ServiceCatalogViewComponent
} from "../features/service-catalog/index";
import {
  RoleBasedAccessControlState,
  RoleBasedAccessControlController,
  RoleBasedAccessControlHttpAdapter,
  RoleBasedAccessControlViewComponent
} from "../features/role-based-access-control/index";
import {
  DeploymentOrchestratorState,
  DeploymentOrchestratorController,
  DeploymentOrchestratorHttpAdapter,
  DeploymentOrchestratorViewComponent
} from "../features/deployment-orchestrator/index";

const PLATFORM_FEATURES: Array<{ name: string; status: "active" | "pending"; category: string }> = [
  { name: "autoscaling", status: "active", category: "Compute & Scaling" },
  { name: "cost-allocation", status: "active", category: "FinOps" },
  { name: "deployment-strategies", status: "active", category: "Delivery" },
  { name: "disaster-recovery", status: "active", category: "Resilience" },
  { name: "environment-management", status: "active", category: "Environments" },
  { name: "gitops-reconciliation", status: "active", category: "Delivery" },
  { name: "health-checks", status: "active", category: "Observability" },
  { name: "image-security", status: "active", category: "Security" },
  { name: "kubernetes-workload-provisioning", status: "active", category: "Compute & Scaling" },
  { name: "platform-regime", status: "active", category: "Governance" },
  { name: "policy-as-code", status: "active", category: "Security" },
  { name: "role-based-access-control", status: "active", category: "Security" },
  { name: "self-service-provisioning", status: "active", category: "Developer Experience" },
  { name: "service-catalog", status: "active", category: "Developer Experience" },
  { name: "automated-rollback", status: "pending", category: "Delivery" },
  { name: "centralized-logs", status: "pending", category: "Observability" },
  { name: "centralized-metrics", status: "pending", category: "Observability" },
  { name: "developer-portal", status: "pending", category: "Developer Experience" },
  { name: "distributed-tracing", status: "pending", category: "Observability" },
  { name: "identity-integration", status: "pending", category: "Security" },
  { name: "incident-management", status: "pending", category: "SRE" },
  { name: "infrastructure-as-code", status: "pending", category: "Infrastructure" },
  { name: "platform-audit-trail", status: "pending", category: "Governance" },
  { name: "secrets-management", status: "pending", category: "Security" },
  { name: "service-templates", status: "pending", category: "Developer Experience" },
  { name: "slo-management", status: "pending", category: "SRE" }
];

export default function DeveloperPortalPage() {
  const [, setTick] = useState(0);
  const [activeTab, setActiveTab] = useState<"all" | "rbac" | "deployments" | "catalog" | "features">("all");
  const rerender = () => setTick(t => t + 1);

  const backendUrl = process.env["NEXT_PUBLIC_BACKEND_URL"] || "";

  const { rbacState, rbacController } = useMemo(() => {
    const state = new RoleBasedAccessControlState();
    const adapter = new RoleBasedAccessControlHttpAdapter(backendUrl);
    const controller = new RoleBasedAccessControlController(state, adapter);
    const origLogin = controller.login.bind(controller);
    controller.login = async (...args) => {
      const res = await origLogin(...args);
      rerender();
      return res;
    };
    const origEval = controller.evaluateAccess.bind(controller);
    controller.evaluateAccess = async (...args) => {
      const res = await origEval(...args);
      rerender();
      return res;
    };
    return { rbacState: state, rbacController: controller };
  }, [backendUrl]);

  const { catalogState, catalogController } = useMemo(() => {
    const state = new ServiceCatalogState();
    const adapter = new ServiceCatalogHttpAdapter(backendUrl);
    const controller = new ServiceCatalogController(state, adapter);
    const origFetch = controller.fetchCatalog.bind(controller);
    controller.fetchCatalog = async (...args) => {
      const res = await origFetch(...args);
      rerender();
      return res;
    };
    const origReg = controller.registerNewService.bind(controller);
    controller.registerNewService = async (...args) => {
      const res = await origReg(...args);
      rerender();
      return res;
    };
    return { catalogState: state, catalogController: controller };
  }, [backendUrl]);

  const { orchestratorState, orchestratorController } = useMemo(() => {
    const state = new DeploymentOrchestratorState();
    const adapter = new DeploymentOrchestratorHttpAdapter(backendUrl);
    const controller = new DeploymentOrchestratorController(state, adapter);
    const origTrigger = controller.triggerDeployment.bind(controller);
    controller.triggerDeployment = async (...args) => {
      const res = await origTrigger(...args);
      rerender();
      return res;
    };
    const origFetch = controller.fetchRuns.bind(controller);
    controller.fetchRuns = async (...args) => {
      const res = await origFetch(...args);
      rerender();
      return res;
    };
    return { orchestratorState: state, orchestratorController: controller };
  }, [backendUrl]);

  return (
    <div>
      <div className="stats-grid">
        <div className="stat-card">
          <div className="stat-label">Session Status</div>
          <div className="stat-value" style={{ color: rbacState.token ? "var(--color-success)" : "var(--text-secondary)" }}>
            {rbacState.token ? "Authenticated" : "Unauthenticated"}
          </div>
        </div>
        <div className="stat-card">
          <div className="stat-label">Registered Services</div>
          <div className="stat-value">{catalogState.services.length}</div>
        </div>
        <div className="stat-card">
          <div className="stat-label">Deployment Runs</div>
          <div className="stat-value">{orchestratorState.runs.length}</div>
        </div>
        <div className="stat-card">
          <div className="stat-label">Platform Features</div>
          <div className="stat-value">14 / 26 Active</div>
        </div>
      </div>

      <div className="card" style={{ padding: "14px 20px", display: "flex", gap: "16px", alignItems: "center", flexWrap: "wrap", justifyContent: "space-between" }}>
        <div style={{ display: "flex", gap: "16px", alignItems: "center", flexWrap: "wrap", fontSize: "13px" }}>
          <span style={{ color: "var(--text-secondary)", fontWeight: 600 }}>QUICK LINKS:</span>
          <a href="http://localhost:3000" target="_blank" rel="noreferrer" style={{ color: "var(--color-primary)", textDecoration: "none" }}>Grafana (:3000)</a>
          <a href="https://127.0.0.1:8085" target="_blank" rel="noreferrer" style={{ color: "var(--color-primary)", textDecoration: "none" }}>ArgoCD (:8085)</a>
          <a href="http://localhost:8080/healthz" target="_blank" rel="noreferrer" style={{ color: "var(--color-primary)", textDecoration: "none" }}>API Health (:8080)</a>
        </div>
        {rbacState.token && (
          <button
            type="button"
            className="nav-tab"
            style={{ borderColor: "var(--border-subtle)", padding: "4px 12px", fontSize: "12px" }}
            onClick={() => {
              rbacState.token = null;
              rerender();
            }}
          >
            Clear Session
          </button>
        )}
      </div>

      <nav className="nav-tabs" aria-label="Portal sections">
        <button
          type="button"
          className={`nav-tab ${activeTab === "all" ? "nav-tab-active" : ""}`}
          onClick={() => setActiveTab("all")}
        >
          All Views
        </button>
        <button
          type="button"
          className={`nav-tab ${activeTab === "rbac" ? "nav-tab-active" : ""}`}
          onClick={() => setActiveTab("rbac")}
        >
          RBAC &amp; Access
        </button>
        <button
          type="button"
          className={`nav-tab ${activeTab === "deployments" ? "nav-tab-active" : ""}`}
          onClick={() => setActiveTab("deployments")}
        >
          Deployments
        </button>
        <button
          type="button"
          className={`nav-tab ${activeTab === "catalog" ? "nav-tab-active" : ""}`}
          onClick={() => setActiveTab("catalog")}
        >
          Service Catalog
        </button>
        <button
          type="button"
          className={`nav-tab ${activeTab === "features" ? "nav-tab-active" : ""}`}
          onClick={() => setActiveTab("features")}
        >
          Platform Capabilities
        </button>
      </nav>

      {(activeTab === "all" || activeTab === "rbac") && (
        <RoleBasedAccessControlViewComponent
          state={rbacState}
          controller={rbacController}
        />
      )}

      {(activeTab === "all" || activeTab === "deployments") && (
        <DeploymentOrchestratorViewComponent
          state={orchestratorState}
          controller={orchestratorController}
          token={rbacState.token || ""}
        />
      )}

      {(activeTab === "all" || activeTab === "catalog") && (
        <ServiceCatalogViewComponent
          state={catalogState}
          controller={catalogController}
          token={rbacState.token || ""}
        />
      )}

      {activeTab === "features" && (
        <section className="card">
          <h2 style={{ fontSize: "18px", fontWeight: 600, marginBottom: "6px" }}>Platform Capabilities</h2>
          <p style={{ fontSize: "13px", color: "var(--text-secondary)", marginBottom: "16px" }}>
            14 Go-implemented features active; 12 scaffolded features pending implementation.
          </p>
          <div className="table-responsive">
            <table>
              <thead>
                <tr>
                  <th>Feature</th>
                  <th>Category</th>
                  <th>Status</th>
                </tr>
              </thead>
              <tbody>
                {PLATFORM_FEATURES.map((f) => (
                  <tr key={f.name}>
                    <td className="font-mono">{f.name}</td>
                    <td>{f.category}</td>
                    <td>
                      <span className={`badge ${f.status === "active" ? "badge-production" : "badge-staging"}`}>
                        {f.status}
                      </span>
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        </section>
      )}
    </div>
  );
}
