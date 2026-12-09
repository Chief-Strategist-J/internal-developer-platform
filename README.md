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

> **Legend**: Green (`[DONE]`) = wired in `src/main.go` & `deployment-orchestrator` | Blue (`[PARTIAL]`) = wired in `src/main.go` and serving routes, with known gaps listed in the feature `failure-cases.md` | Amber (`[PENDING]`) = folder exists in `src/features/`, not yet wired.
>
> **Correction (`2026-12-09`)**: `automated-rollback` and `environment-management` are both constructed in `src/main.go` (`buildRollbackCostAndEnvModules`). `automated-rollback` was previously shown as `[PENDING]` and `environment-management` as `[DONE]`; both are now `[PARTIAL]` (see the Feature Module Status section).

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
        envm["environment-management [PARTIAL]"]
        ssp["self-service-provisioning [DONE]"]
        kwp["kubernetes-workload-provisioning [DONE]"]
        gitops["gitops-reconciliation [DONE]"]
        depstrat["deployment-strategies [DONE]"]
        iac["infrastructure-as-code [PENDING]"]
    end

    subgraph L3["Layer 3: Recovery (Partial: API-triggered abort, freeze gate bridged)"]
        direction LR
        arb["automated-rollback [PARTIAL]"]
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
    classDef partial fill:#1e3a8a,stroke:#60a5fa,color:#eff6ff
    class Portal,Orch,rbac,regime,imgsec,pac,dr,hc,k8s,ssp,kwp,gitops,depstrat,auto,cost done
    class envm,arb partial
    class id_int,tmpl,sec,iac,logs,metrics,trace,slo,inc,audit pending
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
   - Runs governance hooks across `environment-management`, `self-service-provisioning`, `kubernetes-workload-provisioning`, `gitops-reconciliation`, and `deployment-strategies` (`infrastructure-as-code` pending). `automated-rollback` is wired and serves its own API; the orchestrator bridge consumes only its release freeze gate (`CheckReleaseAllowed`), not an automatic abort trigger.
4. **Day-2 & Observability**:
   - Evaluates `autoscaling` and `cost-allocation` hooks and records all stage results back to `GET /api/v1/deployments/{id}` and the portal UI (`centralized-logs`, `centralized-metrics`, `distributed-tracing`, `slo-management`, `incident-management`, `platform-audit-trail` pending).

---

## Feature Module Status (`src/features/`)

| Layer | Complete (Wired) | Pending (Not Yet Wired in `main.go`) |
|---|---|---|
| **Entry & Orchestrator** | `deployment-orchestrator`, `developer-portal` (`typescript-modules/`), `service-catalog` | — |
| **Auth & Context** | `role-based-access-control`, `platform-regime`, `identity-integration` | — |
| **Pre-Deploy Gates** | `image-security`, `policy-as-code`, `disaster-recovery`, `health-checks` | `service-templates`, `secrets-management` |
| **Provision & Rollout** | `environment-management` (PARTIAL), `self-service-provisioning`, `kubernetes-workload-provisioning`, `gitops-reconciliation`, `deployment-strategies`, `automated-rollback` (PARTIAL) | `infrastructure-as-code` |
| **Day-2 & Observability** | `autoscaling`, `cost-allocation` | `centralized-logs`, `centralized-metrics`, `distributed-tracing`, `slo-management`, `incident-management`, `platform-audit-trail` |

### Status of `automated-rollback` and `environment-management` (verified against code, `2026-12-09`)

| Feature | Status | One-line reason |
|---|---|---|
| `automated-rollback` | **PARTIAL** | Wired in `src/main.go`; 7 REST routes, Postgres ledger with RLS, async abort pipeline (traffic to stable, forensics, quarantine, revert PR) and quarantine reaper exist. Open gaps: the ConfigMap `rollback:` block omits forensics, feature-flag, peer-check, saturation and reaper settings, outbox has no relay, approver identity comes from the request body, revert-PR branch/commit is not created by the Git adapters, abort pipeline is not resumable after a crash, no OpenAPI/AsyncAPI/problem-type parity. |
| `environment-management` | **PARTIAL** | Wired in `src/main.go`; project onboarding, registry, plan/apply, previews, flows, promotions and access routes exist. Open gaps: id-only handlers lack a tenant check, empty tenant list, RLS empty-string bypass on 5 tables, `cidr_allocations` GUC mismatch, approver from request body, outbox relay marks events published when no publisher is configured. |

Full gap lists: [`docs/features/automated-rollback/failure-cases.md`](docs/features/automated-rollback/failure-cases.md) and [`docs/features/environment-management/failure-cases.md`](docs/features/environment-management/failure-cases.md).

### `automated-rollback`

Docs: [business-logic](docs/features/automated-rollback/business-logic.md) · [adr](docs/features/automated-rollback/adr.md) · [diagrams](docs/features/automated-rollback/diagrams.md) · [failure-cases](docs/features/automated-rollback/failure-cases.md) · OpenAPI `src/api/contracts/openapi/automated-rollback/v1/openapi.yaml`

| Method | Endpoint | RBAC (resource `infrastructure`) | Purpose |
|---|---|---|---|
| `POST` | `/api/v1/automated-rollback/preflight:evaluate` | read | Tier 2 release eligibility plus freeze/breaker check |
| `POST` | `/api/v1/automated-rollback/signals:evaluate` | read | Canary-vs-stable verdict (abort / pause / pass), peer check |
| `POST` | `/api/v1/automated-rollback/rollbacks` | write | Persist rollback and freeze, return `202`, run abort pipeline in the background |
| `GET` | `/api/v1/automated-rollback/rollbacks` | read | List rollbacks of the caller's tenant (paged) |
| `GET` | `/api/v1/automated-rollback/rollbacks/{publicId}` | read | Read one rollback |
| `POST` | `/api/v1/automated-rollback/rollbacks/{publicId}:reconcile-git` | write | Verify merged SHA equals Argo CD synced SHA and rollout health, then `ROLLED_BACK` |
| `POST` | `/api/v1/automated-rollback/freezes/{serviceName}/breaker:reset` | write | Close the repeat-rollback breaker (human reset) |

All `POST` routes require an `Idempotency-Key` header.

Configuration (`rollback:` in `config/default.yaml`, struct `RollbackConfig` in `src/infra/config/config.go`):

- Policy: `err_delta`, `lat_ratio`, `min_sample`, `consecutive_err_max`, `drain_seconds`, `quarantine_seconds`, `git_sync_seconds`, `breaker_window_seconds`, `max_per_window`, `rollback_window`, `inconclusive_max_seconds`, `peer_err_threshold`, `peer_min_degraded`, `peer_error_query`, `saturation_max`, `abort_scale_down_delay_seconds`, `soak_seconds`.
- Timeouts and runtime: `namespace`, `kubernetes_timeout_seconds`, `argocd_timeout_seconds`, `git_revert_timeout_seconds`, `prometheus_timeout_seconds`, `quarantine_reap_interval_seconds` (reaper starts only when set).
- Sub-sections: `forensics.*` (backend `s3|gcs`, endpoint, bucket, region, `tempo_url`, `pprof_port`, `profile_seconds`, `log_tail_lines`, `trace_lookback_seconds`, `timeout_seconds`), `feature_flags.*`, `slo.*`, `probe.*`, `first_deploy.*`, `notify.*`, `correlation.*`.
- Related top-level: `argocd.*`, `git_revert.*` (`provider` is `github` or `gitlab`), `observability.prometheus_url`, `gcp.oauth_access_token` (GCS backend), `feature_flags.enable_canary_rollouts` (live control plane switch).
- Secrets via environment: `ARGOCD_TOKEN`, `GIT_REVERT_TOKEN`, `ROLLBACK_FORENSICS_ACCESS_KEY`, `ROLLBACK_FORENSICS_SECRET_KEY`, `ROLLBACK_FEATURE_FLAGS_TOKEN`, `ROLLBACK_NOTIFY_ROUTING_KEY`.
- `deploy/k8s/base/config/configmap.yaml` embeds `default.yaml` and now carries the same `rollback:` block (policy, timeouts, `slo`, `probe`, `first_deploy`, `notify`, `correlation`). **Known gap:** neither file sets `forensics.*`, `feature_flags.*`, `peer_err_threshold`, `peer_min_degraded`, `peer_error_query`, `saturation_max`, `inconclusive_max_seconds` or `quarantine_reap_interval_seconds`, so forensic capture, flag disabling, the peer check and the quarantine reaper stay unconfigured (fail-closed or off) until they are set. The probe and notifier ports are built only when `probe.url` / `notify.routing_key` (plus `notify.url`) are set; otherwise they are skipped without an error.

Run the curl test (builds the API, starts it on `CLI_PORT` default `38083`, issues a JWT, probes every route, checks trace-to-log correlation and metrics):

```bash
bash scripts/test/test.automated-rollback.sh
```

Needs PostgreSQL and Redis reachable (`DATABASE_URL`, `REDIS_ADDR` have local defaults in the script). The route cases live in `scripts/test/features/automated-rollback.curl.sh`.

### `environment-management`

Docs: [business-logic](docs/features/environment-management/business-logic.md) · [adr](docs/features/environment-management/adr.md) · [diagrams](docs/features/environment-management/diagrams.md) · [failure-cases](docs/features/environment-management/failure-cases.md) · OpenAPI `src/api/contracts/openapi/environment-management/v1/openapi.yaml`

| Area | Endpoints |
|---|---|
| Projects | `POST /api/v1/projects:initialize`, `GET /api/v1/projects` |
| Registry | `GET/POST/PATCH /v1/env-classes`, `GET/POST/PATCH /v1/env-types` |
| Environments | `POST /v1/environments:plan`, `GET/POST /v1/environments`, `GET/PATCH /v1/environments/{env_uid}` (`If-Match` on `PATCH`), `POST /v1/environments/bootstrap:gcp` |
| Environment actions | `POST /v1/environments/{env_uid}` + `:retire`, `:re-audit`, `:terraform`, `:verify`, `:render-config`, `:drift`, `:plan-check`; `GET ...:download-config` (`?format=json\|zip`); `GET .../audit`, `GET .../access`; `POST .../promotions`, `POST .../access-requests`, `POST .../access/{id}:approve` |
| Previews | `POST /v1/previews`, `GET/DELETE /v1/previews/{id}`, `POST /v1/previews/{id}:extend` |
| Flows | `GET/POST /v1/flows`, `GET /v1/flows/{id}`, `POST /v1/flows/{id}:approve`, `POST /v1/flows/{id}:revoke` |
| Promotions | `GET /v1/promotions/{id}`, `POST /v1/promotions/{id}:approve`, `POST /v1/promotions/{id}:rollout` |

Configuration (`environment_management:` in `config/default.yaml`, and the same block plus `endpoints.external.environment_management` route templates in the ConfigMap `deploy/k8s/base/config/configmap.yaml`): `jit_max_seconds`, `promo_soak_seconds`, `emergency_review_seconds`, `reaper_interval_seconds`, `drift_interval_seconds`, `flow_warn_seconds`, `perimeter_soak_seconds`, `rest_max_attempts`, `token_lifetime_seconds`, `tenant_default_quota`, `client_timeout_seconds`, `control_plane_fail_mode` (`fail_503` or `fail_boot`), `git_provider` (`github` or `gitlab`), `github_base_branch`, `tf_state_bucket`, `service_accounts`, `bootstrap_profiles`, plus the GCP base URLs. The ConfigMap copy omits about 40 keys present in `config/default.yaml` (for example `env_ready_*`, `adopt_sla_seconds`, `env_stuck_seconds`, `github_owner`, `github_repo`, `gitlab_project_id`, `wif_audience`, and the per-API `*_base_url` entries), so with `control_plane_fail_mode: fail_boot` those must come from elsewhere. Values that are present match the default file (`promo_soak_seconds` is `300` in both).

Run the curl test:

```bash
bash scripts/test/test.environment-management.curl.sh
```

This wrapper executes `scripts/test/features/environment-management.curl.sh`. A few database-assisted checks (for example the stuck `TEARING_DOWN` preview case) need `psql` and `DATABASE_URL` and print `[SKIP]` otherwise; checks that need real GCP or Git hosts are not claimed as verified here.


chiefJ
scaibu
