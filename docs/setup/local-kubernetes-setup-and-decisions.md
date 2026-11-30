# Local Kubernetes Setup, Architecture & Decision Record

This document records how the local `kind` Kubernetes environment is set up, how the platform components work together at runtime, and the engineering decisions made to resolve deployment, ingress, authentication, and API issues.

---

## 1. Local Kubernetes Setup (`idp-cluster`)

### Prerequisites
- `docker`, `kind`, `kubectl`, `go`, `psql`

### One-Command Bootstrap
```bash
./scripts/run/k8s-local.sh up
```

What `k8s-local.sh up` automates in order:
1. **Backing Docker Services** (`start_docker_backing_services`): Starts Docker Compose infra and applies initial SQL migrations.
2. **Kind Cluster** (`create_cluster`): Creates `idp-cluster` with `extraPortMappings` on host ports `30080` and `30443`, and configures CoreDNS (`1.1.1.1`, `8.8.8.8`).
3. **CRDs & Metrics Server** (`install_crd_dependencies`, `install_metrics_server`): Installs External Secrets CRDs and `metrics-server` (`--kubelet-insecure-tls`) for HPA.
4. **Ingress Controller** (`install_ingress_controller`): Installs `ingress-nginx` (`provider/kind/deploy.yaml`), patches `--publish-status-address=127.0.0.1` so `Ingress.status.loadBalancer` is populated in `kind` without a cloud LoadBalancer, and waits for the controller pod to be `Ready` (ensuring the admission webhook is accepting requests).
5. **ArgoCD** (`install_argocd`): Installs ArgoCD in `argocd` namespace.
6. **Build & Load `platform-api`** (`build_and_load_platform_api`): Compiles `src/main.go`, packages `ghcr.io/scaibu/platform-api:latest`, and imports it into `idp-cluster-control-plane`.
7. **Deploy `dev` Overlay** (`apply_idp_project`): Applies ArgoCD `AppProject` + `Application` (`internal-developer-platform-dev`) and `deploy/k8s/overlays/dev`.
8. **Wait, Port-Forward & Migrate** (`wait_for_services`, `start_port_forward`, `apply_migrations`): Waits for all pods, starts `scripts/run/port-forward.sh`, and runs `scripts/migrate/migrate.sh` (per-feature `.up.sql` migrations).

### Day-to-Day Commands
```bash
./scripts/run/k8s-local.sh reload       # Rebuild Go binary, load into kind, restart platform-api
./scripts/run/k8s-local.sh ingress      # Install/reconcile ingress-nginx controller
./scripts/run/k8s-local.sh status       # Show argocd and dev pod status
./scripts/run/port-forward.sh start     # Forward all platform & observability ports
./scripts/run/port-forward.sh status    # Check bound local ports
./scripts/test/test.curl-api.sh         # Run full HTTP curl & DB verification suite
```

### Forwarded Ports (`scripts/run/port-forward.sh`)
| Service | Local Port | Target | Purpose |
|---|---:|---|---|
| `platform-api` | `8080` | `svc/platform-api:8080` | REST API (`/api/v1/*`, `/healthz`, `/readyz`) |
| `argocd` | `8085` | `svc/argocd-server:443` | ArgoCD UI & API |
| `grafana` | `3000` | `svc/grafana:3000` | Grafana dashboards (`admin` / `admin`) |
| `otel-collector` | `4318` | `svc/otel-collector:4318` | OpenTelemetry OTLP HTTP |
| `tempo` | `3200` | `svc/tempo:3200` | Distributed trace query API |
| `postgres` | `5432` | `svc/postgres:5432` | PostgreSQL (`idp_db`) |
| `redis` | `6379` | `svc/redis:6379` | Redis cache & idempotency store |

---

## 2. How It Works

```text
Caller / curl / UI
   │
   ├──▶ ingress-nginx (IngressClass: nginx, ADDRESS: localhost)
   └──▶ port-forward.sh (127.0.0.1:8080)
          │
          ▼
   platform-api (dev namespace, 2 replicas, HPA + PDB)
     ├── RBACMiddleware (JWT + Policy Decision Point)
     ├── IdempotencyMiddleware (Redis/Postgres)
     ├── Hexagonal Feature Modules (cost-allocation, deployment-strategies,
     │   disaster-recovery, self-service-provisioning, autoscaling, etc.)
     ├── X-03 In-Process Bridges (src/app/bridges/)
     │     └── e.g. deployment-strategies ──▶ disaster-recovery (fail-closed)
     │          cost-allocation ──▶ service-catalog
     └── Persistence & Telemetry
           ├── PostgreSQL (per-feature schemas + platform.schema_migrations)
           ├── Redis (sessions, idempotency)
           └── OTel Collector ──▶ Tempo (traces), Prometheus (metrics), Loki (logs) ──▶ Grafana
```

- **GitOps Reconciliation**: ArgoCD (`internal-developer-platform-dev`) continuously syncs `deploy/k8s/overlays/dev` from `origin/main`. Any manual `kubectl` edit to a tracked resource that is not committed to Git will be reverted by ArgoCD self-heal.
- **Verification**: `scripts/test/test.curl-api.sh` compiles and tests all REST APIs, runs `scripts/test/test.deployment-strategies.sh` (including the DR fencing bridge abort test), tests `platform-api` on `127.0.0.1:8080` when available, and cleans up generated `self_service_provisioning` and `cost_allocation` test rows from PostgreSQL.

---

## 3. Decision Record

| ID | Decision | Root Cause / Context | Alternatives Considered | Outcome & Files |
|---|---|---|---|---|
| **D-K8S-01** | Use `networking.k8s.io/v1` `spec.ingressClassName` (`istio` in base, `nginx` in `dev`) and install `ingress-nginx` in `k8s-local.sh` with `--publish-status-address=127.0.0.1` | `Ingress/platform-api-ingress` stayed `Progressing` in ArgoCD because `status.loadBalancer` was `{}` (deprecated `kubernetes.io/ingress.class` annotation, no Ingress controller installed, and no cloud LoadBalancer in `kind`) | Patching out `Ingress` in `dev` overlay; installing full Istio control plane locally | `Ingress/platform-api-ingress` has `CLASS: nginx`, `ADDRESS: localhost`, and ArgoCD is `Synced` / `Healthy`. Files: [ingress.yaml](../../deploy/k8s/base/ingress/ingress.yaml), [kustomization.yaml](../../deploy/k8s/overlays/dev/kustomization.yaml), [k8s-local.sh](../..//scripts/run/k8s-local.sh), [technology-stack ADR](../features/technology-stack/adr.md) |
| **D-K8S-02** | Generate `platform-credentials` (`JWT_SECRET`, `RBAC_BOOTSTRAP_SECRET`) in `deploy/k8s/overlays/dev/kustomization.yaml` and inject into `platform-api` | `dev` overlay deleted `ExternalSecret/platform-credentials`, leaving `platform-api` without `JWT_SECRET` or `RBAC_BOOTSTRAP_SECRET` (`401` on `/api/v1/auth/token` and `/api/v1/cost-allocation/runs`) | Creating secret imperatively via `kubectl` (reverted/untracked by ArgoCD) | Committed in `dev` overlay so ArgoCD syncs and preserves auth secrets. File: [kustomization.yaml](../../deploy/k8s/overlays/dev/kustomization.yaml) |
| **D-API-01** | Support `GET /api/v1/clusters` without `?clusterId=` by returning `ListClusters` (`200 OK`) and gate `GET` on `ActionRead` | `GetCluster` passed empty `clusterId` to `GetCluster(ctx, "")`, returning `404 Not Found` on collection `GET /api/v1/clusters`, and `GET` was gated on `ActionWrite` | Returning `400 Bad Request` when `clusterId` is omitted | Standard REST collection `GET /api/v1/clusters` returns `200 OK`; `GET /api/v1/clusters?clusterId=<missing>` still returns `404`. Files: [self-service-provisioning.service.go](../../src/features/self-service-provisioning/internal/service/self-service-provisioning.service.go), [self-service-provisioning.rest.handler.go](../../src/features/self-service-provisioning/internal/api/rest/v1/self-service-provisioning.rest.handler.go), [self-service-provisioning.router.go](../../src/features/self-service-provisioning/internal/api/rest/v1/self-service-provisioning.router.go) |
| **D-TEST-01** | Add `cost-allocation`, `GET /api/v1/clusters` (list), DR fencing bridge abort check, and `127.0.0.1:8080` k8s verification + DB cleanup to curl scripts | `cost-allocation` and DR fencing bridge lacked end-to-end curl coverage, and generated test runs needed automatic cleanup | Separate manual curl commands | Single regression entry point `./scripts/test/test.curl-api.sh` with DB cleanup. Files: [test.curl-api.sh](../../scripts/test/test.curl-api.sh), [test.deployment-strategies.sh](../../scripts/test/test.deployment-strategies.sh) |
