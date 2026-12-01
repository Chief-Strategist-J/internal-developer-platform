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

export default function DeveloperPortalPage() {
  const [, setTick] = useState(0);
  const [activeTab, setActiveTab] = useState<"all" | "rbac" | "deployments" | "catalog">("all");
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
    </div>
  );
}
