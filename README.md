# Internal Developer Platform (IDP)

> **Status**: Feature modules are implemented under `src/features/`; the unified single-command orchestrator (`POST /v1/deployments` / `idp up`) is the active target architecture described below.

## Target Goal

Enable any developer to go from **application code + `Dockerfile`** to a **scanned, policy-compliant, observable production workload** in **2–10 minutes** using a single command or API call—without writing Kubernetes YAML, Terraform, OPA rules, or rollback scripts.

---

## Architecture & End-to-End Flow

```mermaid
flowchart TB
    Dev["Developer<br/>(App Code + Dockerfile)"] -->|"idp up / UI"| Portal["developer-portal<br/>& service-catalog"]
    Portal -->|"POST /v1/deployments"| Orch["Single Orchestrator"]

    subgraph L0["Layer 0: Auth & Context (Sync)"]
        direction LR
        id_int["identity-integration"]
        rbac["role-based-access-control"]
        regime["platform-regime"]
    end

    subgraph L1["Layer 1: Pre-Deploy Gates (Sync Parallel)"]
        direction LR
        tmpl["service-templates"]
        imgsec["image-security"]
        pac["policy-as-code"]
        sec["secrets-management"]
    end

    subgraph L2["Layer 2: Provision & Rollout (Sync)"]
        direction LR
        envm["environment-management"]
        ssp["self-service-provisioning"]
        iac["infrastructure-as-code"]
        kwp["kubernetes-workload-provisioning"]
        gitops["gitops-reconciliation"]
        depstrat["deployment-strategies"]
    end

    subgraph L3["Layer 3: Health & Recovery (Sync Gate)"]
        direction LR
        hc["health-checks"]
        arb["automated-rollback"]
    end

    subgraph L4["Layer 4: Async Day-2, Observability & Governance"]
        direction LR
        auto["autoscaling"]
        dr["disaster-recovery"]
        cost["cost-allocation"]
        logs["centralized-logs"]
        metrics["centralized-metrics"]
        trace["distributed-tracing"]
        slo["slo-management"]
        inc["incident-management"]
        audit["platform-audit-trail"]
    end

    Orch --> L0 --> L1
    L1 -->|"Fail"| Reject["Block + Actionable Error"]
    L1 -->|"Pass"| L2 --> L3
    L3 -->|"Unhealthy"| arb
    L3 -->|"Healthy (2-10 min)"| Ready["Live URL + run_id"]
    Ready --> L4
    L4 -.->|"Status, Logs, Metrics, Cost, Audit"| Portal
```

---

## How It Works (Developer Experience)

### 1. What the Developer Brings
A standard repository containing:
- Application source code exposing a `/health` endpoint.
- A `Dockerfile` (or a pre-built container image digest).

No Kubernetes manifests, Helm charts, or Terraform files are required from the developer.

### 2. Single Entry Point (API / CLI)
The developer triggers one deployment request via CLI or `developer-portal`:

```http
POST /v1/deployments
{
  "service_name": "orders-api",
  "environment": "staging",
  "image_digest": "ghcr.io/org/orders-api@sha256:...",
  "port": 8080
}
```

The orchestrator immediately returns a `run_id` and executes the pipeline:

1. **Auth & Context (Sync)**: Validates identity (`identity-integration`), permissions (`role-based-access-control`), and tenant/regime rules (`platform-regime`).
2. **Pre-Deploy Gates (Sync Parallel)**:
   - `image-security`: Scans the image digest for CVEs/secrets and checks active waivers.
   - `policy-as-code`: Evaluates OPA/CEL admission policies.
   - `secrets-management`: Resolves and injects runtime secrets.
   - If any gate fails, the deployment is blocked immediately with an actionable error.
3. **Provision & Rollout (Sync)**:
   - `environment-management`, `self-service-provisioning`, `infrastructure-as-code`, and `kubernetes-workload-provisioning` prepare the namespace and runtime.
   - `gitops-reconciliation` and `deployment-strategies` roll out the workload.
4. **Health & Auto-Recovery (Sync Gate)**:
   - `health-checks` verifies the live `/health` endpoint.
   - If unhealthy, `automated-rollback` reverts the release and notifies `incident-management`.
   - If healthy, the service is marked **Ready** (target: 2–10 minutes).
5. **Day-2 & Observability (Async Post-Admit)**:
   - `autoscaling`, `disaster-recovery`, `cost-allocation`, `centralized-logs`, `centralized-metrics`, `distributed-tracing`, `slo-management`, and `platform-audit-trail` run asynchronously and stream live status back to `developer-portal` and `service-catalog`.

---

## Feature Modules (`src/features/`)

| Layer | Feature Modules |
|---|---|
| **Entry & UI** | `developer-portal`, `service-catalog` |
| **Auth & Context** | `identity-integration`, `role-based-access-control`, `platform-regime` |
| **Pre-Deploy Gates** | `service-templates`, `image-security`, `policy-as-code`, `secrets-management` |
| **Provision & Rollout** | `environment-management`, `self-service-provisioning`, `infrastructure-as-code`, `kubernetes-workload-provisioning`, `gitops-reconciliation`, `deployment-strategies` |
| **Health & Recovery** | `health-checks`, `automated-rollback` |
| **Async Day-2 & Observability** | `autoscaling`, `disaster-recovery`, `cost-allocation`, `centralized-logs`, `centralized-metrics`, `distributed-tracing`, `slo-management`, `incident-management`, `platform-audit-trail` |
