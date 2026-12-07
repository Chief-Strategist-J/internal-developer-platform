# Deployment Orchestrator: Architectural & Runtime Diagrams

> Documents the `deployment-orchestrator` runtime call stack, concurrent safety gate fan-out, and Kubernetes rollout execution (`2026-12-07`).

---

## 1. End-to-End Orchestration & Parallel Safety Gate Sequence

```mermaid
sequenceDiagram
    autonumber
    participant Client as "API Client / CI"
    participant Chain as "ContractChain + RBAC + Idempotency"
    participant Hdl as "DeploymentOrchestratorHandler"
    participant Svc as "DeploymentOrchestratorService"
    participant Eco as "EcosystemBridgeAdapter"
    participant Gates as "ParallelGateRunnerAdapter"
    participant K8s as "LiveKubernetesRolloutAdapter"

    Client->>Chain: "POST /api/v1/deployments (Idempotency-Key + JSON)"
    Chain->>Hdl: "HandleCreateDeployment"
    Hdl->>Svc: "StartDeployment(ctx, req)"
    Svc->>Eco: "PreDeployHook (orchestrator__governance)"
    Eco-->>Svc: "Pre-Hook Approved"

    par "Security Gate"
        Svc->>Gates: "SecurityGateBridgeAdapter (orchestrator__imagesecurity)"
    and "Policy Gate"
        Svc->>Gates: "PolicyGateBridgeAdapter (orchestrator__policy)"
    and "Identity Gate"
        Svc->>Gates: "IdentityGateBridgeAdapter (orchestrator__identity)"
    end

    alt "Any Gate Fails"
        Gates-->>Svc: "Gate Rejection"
        Svc->>Svc: "failRun(status=FAILED)"
        Svc-->>Client: "422 / 403 Gate Failure"
    else "All Gates Pass"
        Gates-->>Svc: "All Clear"
        Svc->>K8s: "executeRolloutAndFinalize (LiveKubernetesRolloutAdapter)"
        K8s-->>Svc: "Rollout Healthy (/health Probe Pass)"
        Svc->>Eco: "PostDeployHook"
        Svc-->>Client: "201 DeploymentRun (SUCCEEDED)"
    end
```

---

## 2. Deployment Pipeline State Machine

```mermaid
stateDiagram-v2
    [*] --> QUEUED: "StartDeployment"
    QUEUED --> GATING: "PreDeployHook + ParallelGateRunnerAdapter"
    GATING --> FAILED: "Security / Policy / Identity Gate Rejected"
    GATING --> ROLLING_OUT: "All Gates Passed"
    ROLLING_OUT --> FAILED: "Kubernetes Apply / Probe Timeout"
    ROLLING_OUT --> SUCCEEDED: "Rollout Finalized + PostDeployHook"
```
