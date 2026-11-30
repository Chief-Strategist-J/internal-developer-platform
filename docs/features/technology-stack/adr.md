# ADR: Platform Technology Stack & Multi-Runtime Service Architecture

- **Status**: Accepted
- **Deciders**: Lead Systems Architect & Platform Engineering Team
- **Date**: 2026-11-02

---

## 1. Context and Problem Statement

The Internal Developer Platform (IDP) requires an enterprise-grade, polyglot, CNCF-aligned infrastructure to support self-service provisioning, service catalogs, policy enforcement, distributed observability, and automated rollouts across multiple environments.

The platform must balance developer ergonomics (Backstage portal), control plane efficiency (Go controllers), high-throughput computing (Rust workers), low-latency execution (C++ engines), and operational resilience without creating vendor lock-in.

---

## 2. Decision Matrix: Evaluated Services & Technologies

| Layer | Selected Technology | Version | Wire Port | Key Responsibility | Why Chosen & Key Trade-offs |
|---|---|:---:|:---:|---|---|
| **Control Plane API** | **Go** | `1.27.3` | `8080` | Platform APIs, controllers, and Kubernetes operators | Low memory footprint, fast startup, standard for cloud-native operators. Strict hexagonal domain boundary enforced. |
| **Developer Portal** | **React + TypeScript (Backstage)** | `Node 26.13` (TS 5.6) | `7007` | Service catalog, software templates, TechDocs | Industry standard for platform engineering portals, extensive plugin ecosystem. |
| **High-Throughput Worker** | **Rust** | `1.99.1` | `9000` | Asynchronous worker processing, queue processing | Zero-cost abstractions, memory safety without GC pauses. |
| **Compute Engine** | **C++ (CMake/GCC)** | `16.2.0` | `9090` | Ultra-low-latency execution engine | Maximum compute and memory control for critical platform algorithms. |
| **API Gateway & Ingress** | **Envoy (via Istio) / ingress-nginx / Caddy** | Caddy `2.9` / Envoy `1.31` / ingress-nginx (`kind`) | `80`, `443`, `8080` | Edge routing, TLS termination, W3C trace ingestion | Caddy for Docker Compose; `ingress-nginx` (`spec.ingressClassName: nginx`) for local `kind` dev; Envoy/Istio (`spec.ingressClassName: istio`) for staging/production mTLS and L7 routing. |
| **Container Engine** | **Docker / BuildKit** | `29.8` | N/A | Multi-stage, non-root image compilation | Standardized reproducible builds; enforced non-root (`10001:10001`) and `tini` PID 1 supervisors. |
| **Orchestration** | **Kubernetes (GKE)** | `1.30+` | `443` | Container scheduling, autoscaling, workload isolation | Industry standard; private clusters with Shielded VMs and Workload Identity. |
| **Local Development** | **Kind / K3d / Docker Compose** | Compose `v5.5` | N/A | Rapid local feedback loop | Fast iteration with mock backing services and live file watches. |
| **Infrastructure as Code** | **Terraform** | `1.17.1` (Google `~> 8.9`) | N/A | Cloud VPC, database, cache, and KMS provisioning | Declarative state management, cross-cloud capability, modular directory structure. |
| **K8s Packaging** | **Helm** | `v3` | N/A | Application packaging, parameterization, OCI push | Canonical packaging format for Kubernetes deployments with Kyverno policy hooks. |
| **GitOps Engine** | **Argo CD** | `v2.12` | `443` | Declarative GitOps reconciliation | Eliminates manual `kubectl` access; reconciles Git state automatically. |
| **Progressive Delivery** | **Argo Rollouts** | `v1.7` | N/A | Canary and blue-green zero-downtime deployments | Native integration with Istio metrics for automated rollback on error rate spikes. |
| **Service Mesh** | **Istio** | `1.23` | `15021`, `15090` | Transparent mTLS, L7 traffic management, tracing | Zero-code mutual TLS encryption and traffic shadowing. |
| **Secret Authority** | **HashiCorp Vault** | `1.17` | `8200` | Centralized KMS and secret lifecycle management | Enterprise HSM integration, dynamic secret leasing. |
| **Secret Synchronization** | **External Secrets Operator** | `v0.10` | N/A | Synchronizes Vault/GCP secrets into K8s Secrets | Decouples application code from secret vault SDKs. |
| **Policy Engine** | **Kyverno** | `1.12` | N/A | Kubernetes Pod Security & admission enforcement | Native YAML policy rules; avoids Rego learning curve while blocking root execution. |
| **Identity & SSO** | **Keycloak** | `25.0` | `8081` | OIDC, SAML, developer SSO authentication | Battle-tested open-source identity provider with fine-grained RBAC. |
| **Container Registry** | **Harbor / GHCR** | OCI Compliant | `443` | Private container image and Helm chart storage | Built-in vulnerability scanning, replication, and artifact signing verification. |
| **Artifact Security** | **Trivy** | Latest | N/A | Container and filesystem vulnerability scanning | Fast scanning integrated into release and packaging gates. |
| **Supply Chain Security**| **Cosign + SBOM** | Latest | N/A | Cryptographic image signing and provenance | Guarantees only signed container digests deploy into production. |
| **Distributed Tracing** | **Grafana Tempo** | `2.6.0` | `3200` | Distributed trace storage and query | High-efficiency object-storage backend with native Prometheus metrics generator. |
| **Centralized Logging** | **Grafana Loki** | `3.1.1` | `3100` | Log aggregation and indexing | Indexes metadata labels rather than full text, lowering storage costs. |
| **Metrics Engine** | **Prometheus** | `2.54.1` | `9090` | Time-series metrics collection | Native PromQL support, scrapes OTel collector and Tempo RED metrics. |
| **Visualization & Access**| **Grafana** | `11.2.0` | `3000` | Unified platform monitoring dashboards | Unifies traces (Tempo), logs (Loki), and metrics (Prometheus) with cross-linking. |
| **Telemetry Collector** | **OpenTelemetry Collector** | `0.108.0` | `4317`, `4318`, `8889` | Ingestion, processing, and batching gateway | Vendor-neutral pipeline decoupling applications from backend telemetry databases. |
| **Relational Database** | **PostgreSQL** | `18.6` | `5432` | System-of-record relational persistence | ACID transactions, JSONB flexibility, composite foreign key support. |
| **In-Memory Cache** | **Redis (Valkey)** | `8.10.3` | `6379` | Session storage, rate limiting, distributed locking | Sub-millisecond latency, RESP3 protocol, LRU eviction. |

---

## 3. End-to-End Tracing & Telemetry Architecture

Every execution flow across the platform is bound within an end-to-end W3C Trace Context space.

### 3.1 Trace Context Ingestion & Propagation
1. **Ingress Extraction**: Edge proxies (Envoy or Caddy) ingest the inbound W3C `traceparent` header (format: `00-{traceId}-{spanId}-{flags}`) or generate a compliant 128-bit UUIDv7 trace identifier if absent.
2. **Context Binding**: The trace identifier is injected into thread-local/context objects across all microservice requests.
3. **Internal Spans**:
   - `platform-api` (Go) initializes a Root Span via OpenTelemetry Go SDK.
   - Child spans are spawned at each execution boundary (`Router` -> `Handler` -> `Service` -> `Port`).
   - All outgoing requests to database adapters, the Rust worker (via gRPC metadata), and the C++ engine carry the propagated context.
4. **OTLP Export**: Traces are delivered asynchronously via OTLP gRPC (`0.0.0.0:4317`) or HTTP (`0.0.0.0:4318`) to the centralized OpenTelemetry Collector.
5. **Tempo Storage**: The OTel Collector flushes batched spans (`send_batch_size: 256`, `timeout: 1s`) to Grafana Tempo (`tempo:4317`).
6. **RED Metrics Generation**: Tempo's `metrics_generator` derives Rate, Errors, and Duration metrics from spans and streams them into Prometheus (`http://prometheus:9090/api/v1/write`) with exemplars.

---

## 4. Database & Stateful Configuration Architecture

### 4.1 PostgreSQL Database Configuration
- **Engine**: PostgreSQL 18.6 (Local Compose) / Cloud SQL PostgreSQL 18 (GCP Production).
- **Network Isolation**: Zero public IP exposure. Bound strictly to `backend` internal network (Local) or Private Service Access VPC Peering (GCP).
- **Security & Secrets**:
  - Root password never injected via plaintext environment variables.
  - Runtime container reads secret file: `POSTGRES_PASSWORD_FILE: /run/secrets/db_password`.
  - GCP Cloud SQL provisions credentials via Google Secret Manager and mounts them into GKE pods using `ExternalSecrets`.
- **Database Topology**:
  - Connection Pool: Dedicated pool with `max_connections = 100`, `idle_timeout = 10m`.
  - Concurrency Safety: Optimistic locking via `version BIGINT NOT NULL` on all mutable tables.
  - Multi-Tenant Composite Keys: Tenant partitioning leads every primary and foreign key (`UNIQUE(tenant_id, id)`).

### 4.2 Redis Cache Configuration
- **Engine**: Redis 8.10.3 / Memorystore Redis 7.0.
- **Port**: `6379`.
- **Memory & Eviction Policy**:
  - Memory clamp: `--maxmemory 200mb` (Local) / `1GB` (Cloud).
  - Eviction: `--maxmemory-policy allkeys-lru` (Least Recently Used eviction without crashing on memory ceiling).
  - Persistence: RDB snapshots disabled for pure cache tiers (`--save ""`).

---

## 5. Grafana Access Point & Unified Telemetry Integration

- **Access Point URL**: `http://127.0.0.1:3000` (Local Dev) / `https://grafana.internal.company.com` (Production Ingress).
- **Default Credentials**: `admin` / `admin` (Provisioned locally via compose secrets).
- **Data Source Linkage Matrix**:
  - **Prometheus (`http://prometheus:9090`)**: Default metrics datasource with Exemplars enabled linking to Tempo.
  - **Tempo (`http://tempo:3200`)**: UID `tempo`. Configured with `nodeGraph: enabled: true` and `serviceMap: datasourceUid: prometheus`.
  - **Loki (`http://loki:3100`)**: UID `loki`. Configured with `derivedFields` parsing `traceId: ([0-9a-f]{32})` and linking directly to `$${__value.raw}` in Tempo.

---

## 6. Environment & Configuration Manifests

Per Rule 00 & Rule 03, all environment configurations are decoupled from code and validated via strict schemas:

### 6.1 Environment Variable Taxonomy
| Variable | Environment | Default Value | Description |
|---|:---:|---|---|
| `APP_ENV` | All | `production` / `dev` | Application runtime environment tier |
| `PORT` | All | `8080` | Core Go API HTTP listening port |
| `METRICS_PORT` | All | `9090` | Prometheus metrics scraping port |
| `DB_HOST` | All | `db` (Compose) / `10.10.0.X` (GCP) | PostgreSQL host address |
| `DB_PORT` | All | `5432` | PostgreSQL port |
| `DB_NAME` | All | `idp_db` | Application relational database name |
| `DB_PASSWORD_FILE` | All | `/run/secrets/db_password` | Filepath to mounted database password |
| `CACHE_HOST` | All | `cache` (Compose) / `10.10.0.Y` (GCP)| Redis cache host address |
| `CACHE_PORT` | All | `6379` | Redis cache port |
| `OTEL_EXPORTER_OTLP_ENDPOINT`| All | `http://otel-collector:4317` | OTLP gRPC telemetry endpoint |
| `LOG_LEVEL` | All | `info` (Prod) / `debug` (Dev) | Structured logging severity threshold |
| `NODE_OPTIONS` | Portal | `--max-old-space-size=384` | Node.js memory ceiling (75% rule) |

---

## 7. Local Kubernetes (`kind`) Setup, Runtime Architecture & Decision Log

### 7.1 Automated Setup & Port-Forwarding
- **Bootstrap**: `./scripts/run/k8s-local.sh up` provisions Docker backing services, `kind` cluster `idp-cluster` (host port mappings `30080`/`30443`, CoreDNS `1.1.1.1`/`8.8.8.8`), External Secrets CRDs, `metrics-server`, `ingress-nginx` (`IngressClass: nginx`, `--publish-status-address=127.0.0.1`), ArgoCD, `platform-api` container image, `deploy/k8s/overlays/dev`, port-forwarding (`./scripts/run/port-forward.sh`), and per-feature SQL migrations (`./scripts/migrate/migrate.sh`).
- **Incremental Operations**:
  - `./scripts/run/k8s-local.sh reload` — rebuilds `src/main.go`, imports image into `kind`, restarts `platform-api`.
  - `./scripts/run/k8s-local.sh ingress` — installs/reconciles `ingress-nginx` and waits for controller pod readiness.
  - `./scripts/run/port-forward.sh start|status` — forwards `platform-api` (`8080`), `argocd` (`8085`), `grafana` (`3000`), `otel-collector` (`4318`), `tempo` (`3200`), `postgres` (`5432`), and `redis` (`6379`).
  - `./scripts/test/test.curl-api.sh` — runs the full HTTP curl & DB verification suite (including `cost-allocation`, `deployment-strategies` + DR fencing bridge, `autoscaling`, `GET /api/v1/clusters`, and `127.0.0.1:8080` k8s verification with DB cleanup).

### 7.2 How It Works at Runtime
- **Ingress & Routing**: Inbound HTTP traffic arrives via `ingress-nginx` (`Ingress/platform-api-ingress`, `ADDRESS: localhost`) or `port-forward.sh` (`127.0.0.1:8080`) into `platform-api` (`dev` namespace, 2 replicas with HPA + PDB).
- **Middleware & Bridges**: `RBACMiddleware` (JWT + PDP) and `IdempotencyMiddleware` guard all `/api/v1/*` routes; cross-feature calls flow exclusively through `src/app/bridges/` (e.g., `deployment-strategies` -> `disaster-recovery` fail-closed fencing guard, `cost-allocation` -> `service-catalog`).
- **GitOps Reconciliation**: ArgoCD (`internal-developer-platform-dev`) continuously reconciles `deploy/k8s/overlays/dev` from `origin/main` (`selfHeal: true`), so all `dev` configuration (secrets, ingress class) is declarative in Git rather than applied imperatively.

#### Kubernetes Cluster & Port-Forward Topology (`idp-cluster`)
```text
idp-cluster (kind)
├── kube-system
│   ├── coredns (upstream 1.1.1.1, 8.8.8.8)
│   └── metrics-server (--kubelet-insecure-tls -> pods.metrics.k8s.io)
├── ingress-nginx
│   ├── IngressClass/nginx
│   └── Deployment/ingress-nginx-controller (--publish-status-address=127.0.0.1)
├── argocd
│   ├── Service/argocd-server:443 ◀── port-forward.sh (127.0.0.1:8085)
│   └── Application/internal-developer-platform-dev (syncs deploy/k8s/overlays/dev)
└── dev
    ├── Ingress/platform-api-ingress (class: nginx, address: localhost, path: /api/v1)
    ├── Deployment/platform-api (2 replicas, HPA 2..10, PDB minAvailable: 1)
    │   ├── Service/platform-api:8080 ◀── port-forward.sh (127.0.0.1:8080)
    │   ├── Secret/platform-credentials (JWT_SECRET, RBAC_BOOTSTRAP_SECRET)
    │   └── Secret/postgres-credentials (DATABASE_PASSWORD)
    ├── CronJob/ssp-daily-sweeper (0 3 * * *)
    ├── StatefulSet/postgres ── Service/postgres:5432 ◀── port-forward.sh (127.0.0.1:5432)
    ├── Deployment/redis ── Service/redis:6379 ◀── port-forward.sh (127.0.0.1:6379)
    ├── Deployment/otel-collector ── Service/otel-collector:4318 ◀── port-forward.sh (127.0.0.1:4318)
    ├── Deployment/tempo ── Service/tempo:3200 ◀── port-forward.sh (127.0.0.1:3200)
    ├── Deployment/prometheus ── Service/prometheus:9090
    ├── Deployment/loki ── Service/loki:3100
    └── Deployment/grafana ── Service/grafana:3000 ◀── port-forward.sh (127.0.0.1:3000)
```

#### Runtime Middleware, X-03 Bridges & External Integrations (`src/main.go`, `integrations.yml`)
```text
platform-api (src/main.go)
├── Middleware Layer
│   ├── RBACMiddleware (JWT + PDP)
│   ├── IdempotencyMiddleware
│   └── observability (OTel spans, Prometheus metrics, structured logs)
│
├── Feature Modules (src/features/*)
│   ├── role-based-access-control
│   ├── service-catalog
│   ├── gitops-reconciliation
│   ├── kubernetes-workload-provisioning
│   ├── disaster-recovery
│   ├── self-service-provisioning
│   ├── deployment-strategies
│   ├── autoscaling
│   ├── cost-allocation
│   ├── platform-regime
│   └── policy-as-code
│
├── In-Process X-03 Bridges (src/app/bridges/)
│   ├── kubernetes-workload-provisioning
│   │   ├── ──▶ role-based-access-control  (workload__rbac.bridge.go)
│   │   ├── ──▶ platform-regime            (workload__regime.bridge.go)
│   │   └── ──▶ policy-as-code             (workload__policy.bridge.go)
│   ├── gitops-reconciliation
│   │   └── ──▶ role-based-access-control  (gitops__rbac.bridge.go)
│   ├── deployment-strategies
│   │   └── ──▶ disaster-recovery          (deployment__dr.bridge.go, fail-closed)
│   └── cost-allocation
│       └── ──▶ service-catalog            (cost__catalog.bridge.go)
│
└── External Integrations (integrations.yml)
    ├── deployment-strategies
    │   ├── ──▶ Kubernetes / Argo Rollouts (deployment-strategies-k8s-argo-rollouts)
    │   ├── ──▶ Istio Service Mesh       (deployment-strategies-istio-mesh-traffic)
    │   └── ──▶ Prometheus                 (deployment-strategies-prometheus-analysis)
    └── cost-allocation
        ├── ──▶ service-catalog            (cost-allocation-service-catalog-labels)
        ├── ──▶ GCP Billing Export         (cost-allocation-gcp-billing-export)
        ├── ──▶ GCP Budgets API            (cost-allocation-gcp-budgets-api)
        └── ──▶ GCP Budget Notifications   (cost-allocation-gcp-budget-notifications)
```

### 7.3 Architectural Decisions (2026-11-30)

| ID | Decision | Root Cause / Context | Alternatives Considered | Outcome & Files |
|---|---|---|---|---|
| **ADR-TS-01 (`D-K8S-01`)** | Use `networking.k8s.io/v1` `spec.ingressClassName` (`istio` in base, `nginx` in `dev`) and install `ingress-nginx` in `scripts/run/k8s-local.sh` with `--publish-status-address=127.0.0.1` | `Ingress/platform-api-ingress` remained `Progressing` in ArgoCD because `status.loadBalancer` was `{}` (deprecated `kubernetes.io/ingress.class` annotation, no Ingress controller in `kind`, and no cloud LoadBalancer) | Patching out `Ingress` in `dev`; installing full Istio control plane in `kind` | `Ingress/platform-api-ingress` gets `CLASS: nginx`, `ADDRESS: localhost`; ArgoCD reports `Synced` / `Healthy`. Files: `deploy/k8s/base/ingress/ingress.yaml`, `deploy/k8s/overlays/dev/kustomization.yaml`, `scripts/run/k8s-local.sh` |
| **ADR-TS-02 (`D-K8S-02`)** | Generate `platform-credentials` (`JWT_SECRET`, `RBAC_BOOTSTRAP_SECRET`) in `deploy/k8s/overlays/dev/kustomization.yaml` | `dev` overlay deleted `ExternalSecret/platform-credentials`, leaving `platform-api` without auth secrets (`401` on `/api/v1/auth/token` and `/api/v1/cost-allocation/runs`) | Imperative `kubectl create secret` (overwritten/untracked by ArgoCD) | Committed in `dev` overlay so ArgoCD syncs and retains auth secrets. File: `deploy/k8s/overlays/dev/kustomization.yaml` |
| **ADR-TS-03 (`D-API-01`)** | Support `GET /api/v1/clusters` collection listing when `clusterId` is omitted (`ListClusters` -> `200 OK`) and gate `GET` on `ActionRead` | `GetCluster` passed empty `clusterId` to `GetCluster(ctx, "")`, returning `404` on `GET /api/v1/clusters`, and `GET` was gated on `ActionWrite` | Returning `400 Bad Request` when `clusterId` is omitted | `GET /api/v1/clusters` returns `200 OK`; `GET /api/v1/clusters?clusterId=<missing>` still returns `404`. Files: `self-service-provisioning.{service,rest.handler,router}.go` |
| **ADR-TS-04 (`D-TEST-01`)** | Consolidate `cost-allocation`, `GET /api/v1/clusters` (list), `deployment-strategies` + DR fencing bridge, and `127.0.0.1:8080` verification with PostgreSQL cleanup in `scripts/test/test.curl-api.sh` | New features lacked end-to-end curl coverage and generated test rows required deterministic cleanup | Ad-hoc manual curl checks | Single regression gate `./scripts/test/test.curl-api.sh` with automated cleanup. Files: `scripts/test/test.curl-api.sh`, `scripts/test/test.deployment-strategies.sh` |
