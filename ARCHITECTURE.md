# System Architecture Overview

`internal-developer-platform` is a Go `1.26.0` modular monolith paired with a Next.js developer portal (`typescript-modules/`), PostgreSQL storage with row-level security, Redis state, NATS messaging, and Temporal durable workflows.

---

## 1. Runtime Entry Points

| Binary / App | Source | Role |
|---|---|---|
| `platform-api` | [`src/main.go`](src/main.go) -> [`src/app/compose.go`](src/app/compose.go) | HTTP/REST control plane serving all 25 wired feature modules |
| `idp` | [`src/cmd/idp/`](src/cmd/idp/) | Developer CLI for local install/start/stop and deployment commands |
| `migrate` | [`src/cmd/migrate/`](src/cmd/migrate/) | PostgreSQL schema migration runner |
| `orchestration-worker` | [`src/cmd/orchestration-worker/`](src/cmd/orchestration-worker/) | Temporal durable workflow worker |
| `local-git-worker` | [`src/cmd/local-git-worker/`](src/cmd/local-git-worker/) | Git repository/build execution worker |
| `replay-dead-letters` | [`src/cmd/replay-dead-letters/`](src/cmd/replay-dead-letters/) | Dead-letter queue replay operational command |
| Developer Portal | [`typescript-modules/`](typescript-modules/) | Next.js web UI communicating with `platform-api` |

---

## 2. Hexagonal Modular Monolith & Bridges

All 25 bounded contexts under [`src/features/`](src/features/) follow strict hexagonal boundaries:

```
HTTP / Event Ingress (internal/api/rest/v1)
  -> Application Service & Tx Boundary (internal/service)
       -> Pure Domain Rules & State Machines (internal/domain/{rules,machines})
       -> Driven Ports (internal/infrastructure/ports)
            -> Concrete Backing Adapters (internal/infrastructure/adapters)
```

Cross-feature interactions happen strictly through typed interfaces and bridges mounted in [`src/app/bridges/`](src/app/bridges/), [`src/app/capability_bindings.go`](src/app/capability_bindings.go), [`src/app/step_bindings.go`](src/app/step_bindings.go), and [`src/app/modules.go`](src/app/modules.go) — never by direct cross-feature internal imports.

---

## 3. Infrastructure & Persistence Topology

| Concern | Implementation | Reference |
|---|---|---|
| Relational data & tenant isolation | PostgreSQL 16 with per-feature schemas, migrations (`149` `.up.sql` files), `schema.lock`, and row-level security | [`database/`](database/) |
| Cache & HTTP idempotency | Redis + transactional idempotency middleware (`Idempotency-Key` enforcement and replay headers) | [`src/infra/middleware/`](src/infra/middleware/) |
| Async messaging | NATS JetStream + transactional outbox + topic registry (`topics.lock`) + dead-letter replay | [`messaging/`](messaging/) |
| Durable workflows | Temporal SDK (`go.temporal.io/sdk`) and step bindings | [`src/infra/orchestration/`](src/infra/orchestration/) |
| Security & AuthN/Z | JWT authentication, RBAC middleware, secret envelope encryption/leases, and fail-closed bridges | [`src/features/role-based-access-control/`](src/features/role-based-access-control/), [`src/features/secrets-management/`](src/features/secrets-management/) |
| Observability | OpenTelemetry traces/metrics (`otelsql`, HTTP spans, OB-20 `code.*` origin), Prometheus rules, Loki/Tempo adapters | [`src/infra/observability/`](src/infra/observability/), [`deploy/k8s/base/observability/`](deploy/k8s/base/observability/) |
| Cluster & Delivery | `k8s.io/client-go`, Argo CD, Helm, Kustomize, Terraform, Docker Engine adapters | [`deploy/`](deploy/) |

---

## 4. Feature Modules & Documentation

| Domain Group | Modules |
|---|---|
| Core Delivery & GitOps | `deployment-orchestrator`, `deployment-strategies`, `gitops-reconciliation`, `automated-rollback`, `source-control-integration` |
| Workloads & Infrastructure | `kubernetes-workload-provisioning`, `infrastructure-as-code`, `environment-management`, `self-service-provisioning`, `autoscaling` |
| Security, Access & Governance | `role-based-access-control`, `identity-integration`, `secrets-management`, `image-security`, `policy-as-code`, `platform-regime`, `platform-audit-trail` |
| Catalog, Reliability & Cost | `service-catalog`, `service-templates`, `centralized-observability`, `slo-management`, `incident-management`, `health-checks`, `disaster-recovery`, `cost-allocation` |

Per-feature architecture, ADRs, sequence diagrams, and known failure cases live in [`docs/features/`](docs/features/). Cross-cutting ADRs live in [`docs/decisions/`](docs/decisions/) and [`docs/desison/`](docs/desison/).
