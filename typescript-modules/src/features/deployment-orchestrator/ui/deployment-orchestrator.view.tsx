"use client";

import React, { useState } from "react";
import { DeploymentOrchestratorController } from "../controller/deployment-orchestrator.controller";
import { DeploymentOrchestratorState } from "../state/deployment-orchestrator.state";

interface DeploymentOrchestratorViewProps {
  state: DeploymentOrchestratorState;
  controller: DeploymentOrchestratorController;
  token: string;
}

export function DeploymentOrchestratorViewComponent({ state, controller, token }: DeploymentOrchestratorViewProps) {
  const [serviceName, setServiceName] = useState("demo-orders-service");
  const [environment, setEnvironment] = useState("staging");
  const [imageRepo, setImageRepo] = useState("ghcr.io/org/demo-orders-service");
  const [imageDigest, setImageDigest] = useState("sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa");
  const [port, setPort] = useState(8080);

  const handleDeploy = async (e: React.FormEvent) => {
    e.preventDefault();
    await controller.triggerDeployment({
      tenant_id: "default",
      service_name: serviceName,
      namespace: environment,
      environment,
      image_repository: imageRepo,
      image_digest: imageDigest,
      port,
      replicas: 2,
      strategy: "rolling",
      wait: true
    }, token);
  };

  return (
    <section style={{ border: "1px solid #334155", borderRadius: 8, padding: 16, marginTop: 16 }}>
      <h2>Single-Command Deployment Orchestrator</h2>
      <form onSubmit={handleDeploy} style={{ display: "grid", gap: 8, maxWidth: 520 }}>
        <input value={serviceName} onChange={e => setServiceName(e.target.value)} placeholder="Service Name" />
        <input value={environment} onChange={e => setEnvironment(e.target.value)} placeholder="Environment" />
        <input value={imageRepo} onChange={e => setImageRepo(e.target.value)} placeholder="Image Repository" />
        <input value={imageDigest} onChange={e => setImageDigest(e.target.value)} placeholder="sha256:..." />
        <input type="number" value={port} onChange={e => setPort(Number(e.target.value))} placeholder="Port" />
        <div style={{ display: "flex", gap: 8 }}>
          <button type="submit" disabled={state.isLoading}>
            {state.isLoading ? "Deploying..." : "Deploy Service"}
          </button>
          <button type="button" onClick={() => controller.fetchRuns("default", token)} disabled={state.isLoading}>
            Refresh Runs
          </button>
        </div>
      </form>

      {state.hasError && state.errorMessage && (
        <p style={{ color: "#ef4444", marginTop: 8 }}>{state.errorMessage}</p>
      )}

      {state.activeRun && (
        <div style={{ marginTop: 12 }}>
          <strong>Active Run: {state.activeRun.id} ({state.activeRun.status})</strong>
          {state.activeRun.endpoint_url && <p>Live URL: {state.activeRun.endpoint_url}</p>}
          <ul>
            {state.activeRun.stages.map((s, idx) => (
              <li key={idx}>
                {s.stage}: {s.status} ({s.duration_ms}ms){s.message ? ` — ${s.message}` : ""}
              </li>
            ))}
          </ul>
        </div>
      )}

      {state.runs.length > 0 && (
        <div style={{ marginTop: 12 }}>
          <strong>Recent Runs ({state.runs.length})</strong>
          <ul>
            {state.runs.map(run => (
              <li key={run.id}>
                {run.service_name} [{run.environment}] — {run.status} ({run.id})
              </li>
            ))}
          </ul>
        </div>
      )}
    </section>
  );
}
