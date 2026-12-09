# Internal Developer Platform (IDP)

> **Status**: `deployment-orchestrator` (`POST /api/v1/deployments`, `GET /api/v1/deployments/{id}`), live `k8s.io/client-go` rollout, `examples/demo-service`, the Next.js portal UI (`typescript-modules/`), and all **14 active Go modules** in `src/main.go` are wired and verified. **11** additional feature directories remain pending wiring into `src/main.go` and the orchestrator.

## Quick Start (End User — Zero Repo Clone)

Download the standalone `idp` binary and install:

```bash
curl -fsSL -o ~/.local/bin/idp https://github.com/Chief-Strategist-J/internal-developer-platform/releases/latest/download/idp-linux-amd64 && chmod +x ~/.local/bin/idp
idp install
```

Or via Go:

```bash
go install github.com/Chief-Strategist-J/internal-developer-platform/src/cmd/idp@latest
idp install
```

Commands: `idp install` · `idp start` · `idp stop` · `idp deploy <dir-or-image>` · `idp view` · `idp ai`

### Local URLs & Credentials (after `idp install` / `idp start`)
- **Grafana:** `http://127.0.0.1:3000` (`admin` / `admin`)
- **ArgoCD:** `https://127.0.0.1:8085` (`admin` / password from `kubectl -n argocd get secret argocd-initial-admin-secret -o jsonpath="{.data.password}" | base64 -d`)
- **Platform API:** `http://127.0.0.1:8080` · **Developer Portal:** `http://127.0.0.1:7007`

---

## Target Goal

Enable any developer to go from **application code + `Dockerfile`** (see `examples/demo-service/`) to a **scanned, policy-compliant, observable production workload** in **2–10 minutes** using a single command or API call—without writing Kubernetes YAML, Terraform, OPA rules, or rollback scripts.

---

## Architecture & End-to-End Flow

> **Legend**: Green (`[DONE]`) = wired in `src/main.go` & `deployment-orchestrator` | Amber (`[PENDING]`) = folder exists in `src/features/`, not yet wired.

```mermaid
flowchart TB
    Dev["Developer<br/>(examples/demo-service + Dockerfile)"] -->|"UI / REST"| Portal["developer-portal & service-catalog [DONE]"]
    Portal -->|"POST /api/v1/deployments"| Orch["deployment-orchestrator [DONE]"]

    subgraph L0["Layer 0: Auth & Context (Sync)"]
        direction LR
        rbac["role-based-access-control [DONE]"]
        regime["platform-regime [DONE]"]
        id_int["identity-integration [DONE]"]
    end

    subgraph L1["Layer 1: Pre-Deploy Gates (Sync Parallel)"]
        direction LR
        imgsec["image-security [DONE]"]
        pac["policy-as-code [DONE]"]
        dr["disaster-recovery [DONE]"]
        hc["health-checks [DONE]"]
        tmpl["service-templates [PENDING]"]
        sec["secrets-management [PENDING]"]
    end

    subgraph L2["Layer 2: Provision & Rollout (Sync)"]
        direction LR
        k8s["LiveKubernetesRolloutAdapter (client-go) [DONE]"]
        envm["environment-management [DONE]"]
        ssp["self-service-provisioning [DONE]"]
        kwp["kubernetes-workload-provisioning [DONE]"]
        gitops["gitops-reconciliation [DONE]"]
        depstrat["deployment-strategies [DONE]"]
        iac["infrastructure-as-code [PENDING]"]
    end

    subgraph L3["Layer 3: Recovery (Pending Auto-Trigger)"]
        direction LR
        arb["automated-rollback [PENDING]"]
    end

    subgraph L4["Layer 4: Day-2, Observability & Governance"]
        direction LR
        auto["autoscaling [DONE]"]
        cost["cost-allocation [DONE]"]
        logs["centralized-logs [PENDING]"]
        metrics["centralized-metrics [PENDING]"]
        trace["distributed-tracing [PENDING]"]
        slo["slo-management [PENDING]"]
        inc["incident-management [PENDING]"]
        audit["platform-audit-trail [PENDING]"]
    end

    Orch --> L0 --> L1
    L1 -->|"Fail"| Reject["Block + Actionable Error (403/503)"]
    L1 -->|"Pass"| k8s --> L2
    L2 -->|"Unhealthy"| arb
    L2 -->|"Healthy (Live Service URL)"| Ready["READY + run_id"]
    Ready --> L4
    L4 -.->|"Status & Stage Telemetry"| Portal

    classDef done fill:#14532d,stroke:#22c55e,color:#f0fdf4
    classDef pending fill:#78350f,stroke:#f59e0b,color:#fffbeb
    class Portal,Orch,rbac,regime,imgsec,pac,dr,hc,k8s,envm,ssp,kwp,gitops,depstrat,auto,cost done
    class id_int,tmpl,sec,iac,arb,logs,metrics,trace,slo,inc,audit pending
```

---

## How It Works (Developer Experience)

### 1. What the Developer Brings
A standard repository containing (see `examples/demo-service/`):
- Application source code exposing `/health` and `/ready` endpoints.
- A `Dockerfile` (or a pre-built container image digest).

No Kubernetes manifests, Helm charts, or Terraform files are required from the developer.

### 2. Single Entry Point (API / Portal UI)
The developer triggers one deployment request via the Next.js portal (`typescript-modules/`) or REST API:

```http
POST /api/v1/deployments
{
  "tenant_id": "default",
  "service_name": "demo-orders-service",
  "namespace": "staging",
  "environment": "staging",
  "image_repository": "ghcr.io/org/demo-orders-service",
  "image_digest": "sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa",
  "port": 8080,
  "replicas": 2,
  "strategy": "rolling",
  "wait": true
}
```

The orchestrator persists a `drun_*` record in `deployment_orchestrator.deployment_runs` and executes:

1. **Auth & Context (Sync)**: Enforces `role-based-access-control` via `RBACMiddleware`, evaluates `platform-regime` compliance, and resolves `identity-integration` context.
2. **Pre-Deploy Gates (Sync Parallel)**:
   - `image-security`: Scans/evaluates the image digest and active waivers.
   - `policy-as-code`: Evaluates workload admission policies/exceptions.
   - `disaster-recovery`: Verifies workload fencing is not active.
   - `health-checks`: Verifies control-plane readiness.
   - (`service-templates` and `secrets-management` pending).
3. **Provision & Rollout (Sync)**:
   - Reconciles the Kubernetes `Namespace`, `Deployment`, and `Service` via `LiveKubernetesRolloutAdapter` (`k8s.io/client-go`).
   - Runs governance hooks across `environment-management`, `self-service-provisioning`, `kubernetes-workload-provisioning`, `gitops-reconciliation`, and `deployment-strategies` (`infrastructure-as-code` and `automated-rollback` pending).
4. **Day-2 & Observability**:
   - Evaluates `autoscaling` and `cost-allocation` hooks and records all stage results back to `GET /api/v1/deployments/{id}` and the portal UI (`centralized-logs`, `centralized-metrics`, `distributed-tracing`, `slo-management`, `incident-management`, `platform-audit-trail` pending).

---

## Feature Module Status (`src/features/`)

| Layer | Complete (Wired) | Pending (Not Yet Wired in `main.go`) |
|---|---|---|
| **Entry & Orchestrator** | `deployment-orchestrator`, `developer-portal` (`typescript-modules/`), `service-catalog` | — |
| **Auth & Context** | `role-based-access-control`, `platform-regime`, `identity-integration` | — |
| **Pre-Deploy Gates** | `image-security`, `policy-as-code`, `disaster-recovery`, `health-checks` | `service-templates`, `secrets-management` |
| **Provision & Rollout** | `environment-management`, `self-service-provisioning`, `kubernetes-workload-provisioning`, `gitops-reconciliation`, `deployment-strategies` | `infrastructure-as-code`, `automated-rollback` |
| **Day-2 & Observability** | `autoscaling`, `cost-allocation` | `centralized-logs`, `centralized-metrics`, `distributed-tracing`, `slo-management`, `incident-management`, `platform-audit-trail` |

chiefJ
scaibu
