# Internal Developer Platform (IDP)

A self-hosted platform that takes a service from **application code + `Dockerfile`** to a **scanned, policy-checked, observable Kubernetes workload** with one command, one API call or one click in the portal. Developers don't write Kubernetes YAML, Terraform, policy rules or rollback scripts.

> **Status (checked against the code on 2026-12-21):** 24 of 25 feature modules are built and wired into the API in `src/app/compose*.go`. Only `service-templates` is not wired yet. Several modules have known gaps, including security gaps, listed under [Known gaps](#known-gaps). This is not production-ready yet.

---

## Quick start

Install the standalone `idp` CLI:

```bash
curl -fsSL -o ~/.local/bin/idp https://github.com/Chief-Strategist-J/internal-developer-platform/releases/latest/download/idp-linux-amd64 && chmod +x ~/.local/bin/idp
idp install
```

Or with Go:

```bash
go install github.com/Chief-Strategist-J/internal-developer-platform/src/cmd/idp@latest
idp install
```

Commands: `idp install` · `idp start` · `idp stop` · `idp deploy <dir-or-image>` · `idp view` · `idp run <script>` · `idp help`. (`idp ai` is reserved and does nothing yet.)

### Local URLs after `idp install` / `idp start`

| Service | URL | Login |
|---|---|---|
| Platform API | `http://127.0.0.1:8080` | JWT |
| Developer portal | `http://127.0.0.1:7007` | dev login |
| Grafana | `http://127.0.0.1:3000` | `admin` / `admin` |
| Argo CD | `https://127.0.0.1:8085` | `admin` / `kubectl -n argocd get secret argocd-initial-admin-secret -o jsonpath="{.data.password}" \| base64 -d` |

The default `auth.jwt_secret` in `config/default.yaml` is for local use only. The API refuses to start in `staging` or `production` until `JWT_SECRET` overrides it.

---

## How a deploy works

A developer brings a repo with application code that exposes `/health` and `/ready`, plus a `Dockerfile` or a pre-built image digest (see [`examples/demo-service/`](examples/demo-service/)). They then deploy from the portal, the CLI or the API:

```http
POST /api/v1/deployments
{
  "tenant_id": "default",
  "service_name": "demo-orders-service",
  "namespace": "staging",
  "environment": "staging",
  "image_repository": "ghcr.io/org/demo-orders-service",
  "image_digest": "sha256:<digest>",
  "port": 8080,
  "replicas": 2,
  "strategy": "rolling",
  "wait": true
}
```

The `deployment-orchestrator` records a `drun_*` run and executes these stages, with Temporal for durable execution:

1. **Auth and context:** role-based access control, platform regime checks and identity resolution.
2. **Pre-deploy gates:** image security (scan results and waivers), policy-as-code, disaster-recovery fencing and control-plane health. A failing gate blocks the deploy with every failure reason and a suggested fix.
3. **Provision and roll out:** reconciles the Kubernetes `Namespace`, `Deployment` and `Service` through `k8s.io/client-go`, with hooks into environment management, self-service provisioning, workload provisioning, GitOps reconciliation and deployment strategies (rolling, blue-green, canary).
4. **Recovery:** `automated-rollback` serves its own API. The orchestrator consumes its release-freeze gate; it does not yet trigger an automatic abort on its own.
5. **Day 2:** autoscaling and cost-allocation hooks. Stage results are available at `GET /api/v1/deployments/{id}` and in the portal.

Source control integration can also deploy straight from a GitHub repo: it discovers Dockerfiles and Compose files and builds either on the server or in CI.

```mermaid
flowchart TD
    Dev["Developer: code + Dockerfile"] -->|"Portal / CLI / REST"| Orch["deployment-orchestrator"]
    Orch --> L0["Auth & context: RBAC, platform-regime, identity"]
    L0 --> L1["Gates: image-security, policy-as-code, disaster-recovery, health-checks"]
    L1 -->|"Fail"| Reject["Blocked, with reasons and fixes"]
    L1 -->|"Pass"| L2["Rollout: client-go, environments, GitOps, strategies"]
    L2 -->|"Unhealthy"| L3["automated-rollback (freeze gate)"]
    L2 -->|"Healthy"| Ready["READY + run_id"]
    Ready --> L4["Day 2: autoscaling, cost, observability, SLOs, incidents, audit"]
```

---

## Architecture

| Part | Location | Stack |
|---|---|---|
| Platform API and workers | `src/` | Go 1.26, modular monolith, one package per feature under `src/features/` |
| Durable workflows | `src/infra/orchestration`, `src/cmd/orchestration-worker` | Temporal |
| Data | `database/`, per-feature migrations | PostgreSQL with row-level security, Redis |
| Messaging | `messaging/` | NATS, transactional outbox |
| Observability | `src/infra`, `deploy/` | OpenTelemetry, Prometheus, Grafana |
| Developer portal | `typescript-modules/` | Next.js 15, React 19, Mantine |
| CLI | `src/cmd/idp` | Go |
| Native helpers | `rust-modules/` | Rust (small) |
| Deployment | `deploy/` | Helm, Kustomize (`deploy/k8s`), Argo CD app-of-apps (`deploy/argocd`), Terraform (`deploy/terraform`) |
| API contracts | `src/api/contracts` (also `contracts/`) | OpenAPI and AsyncAPI per feature |
| CI | `.github/workflows` | One workflow per feature, a main platform workflow, CodeQL, release |

Other binaries in `src/cmd`: `migrate`, `local-git-worker`, `replay-dead-letters`.

---

## Feature modules

Each feature has docs in `docs/features/<feature>/` (`overview.md`, `adr.md`, `diagrams.md`, `failure-cases.md`).

| Feature | Wired | Notes |
|---|---|---|
| `deployment-orchestrator` | Yes | Deploy pipeline, build modes, run history |
| `source-control-integration` | Yes | GitHub connect, webhooks with dead-letter queue, Dockerfile/Compose discovery |
| `service-catalog` | Yes | Thin: name, owner, lifecycle and status only; deploys don't check it yet |
| `role-based-access-control` | Yes | |
| `identity-integration` | Yes | |
| `platform-regime` | Yes | |
| `image-security` | Yes | |
| `policy-as-code` | Yes | CEL-based |
| `disaster-recovery` | Yes | |
| `health-checks` | Yes | No tests yet |
| `secrets-management` | Yes | Static secrets with envelope encryption, Cloud KMS client |
| `environment-management` | Partial | See known gaps |
| `self-service-provisioning` | Yes | |
| `kubernetes-workload-provisioning` | Yes | Per-tenant GKE connections |
| `gitops-reconciliation` | Yes | |
| `deployment-strategies` | Yes | Rolling, blue-green, canary |
| `infrastructure-as-code` | Yes | Terraform plan/apply |
| `automated-rollback` | Partial | See known gaps |
| `autoscaling` | Yes | |
| `cost-allocation` | Yes | |
| `centralized-observability` | Yes | |
| `slo-management` | Yes | |
| `incident-management` | Yes | |
| `platform-audit-trail` | Yes | Append-only ledger with hash chain and redaction |
| `service-templates` | **No** | Code exists in `src/features/service-templates`, not wired into the API |

"Wired" means the module is built in `src/app` and serves its routes. It does not mean every path has been verified against a real cloud.

---

## Known gaps

These come from each feature's `failure-cases.md`. Read them before running this for real users.

- **Tenant isolation (`environment-management`):** some id-only handlers lack a tenant check, and row-level security on 5 tables can be bypassed with an empty tenant value. See [`docs/features/environment-management/failure-cases.md`](docs/features/environment-management/failure-cases.md).
- **Approvals:** `environment-management` and `automated-rollback` take the approver's identity from the request body instead of the authenticated caller.
- **Rollback (`automated-rollback`):** the abort pipeline can't resume after a crash, the outbox has no relay, the revert pull request's branch and commit aren't created by the Git adapters, and quarantine isolation isn't implemented. Several `rollback:` settings (forensics, feature flags, peer check, saturation, reaper) are not set in the default config, so those features stay off. See [`docs/features/automated-rollback/failure-cases.md`](docs/features/automated-rollback/failure-cases.md).
- **Service catalog:** stores only basic fields and isn't used as a deploy gate.
- **Tests:** `health-checks` has no tests and `service-catalog` has very few.
- **Docs:** `TODO.md` predates most of the code and is out of date.

---

## Development

```bash
make build        # Go, TypeScript and Rust
make test
make run
```

Tests by scope:

```bash
bash scripts/test/test.unit.sh
bash scripts/test/test.integration.sh   # needs PostgreSQL and Redis
bash scripts/test/test.e2e.sh
bash scripts/test/test.curl-api.sh      # curl checks of the feature APIs
```

Per-feature curl suites live in `scripts/test/features/` (for example `bash scripts/test/test.automated-rollback.sh`). Coverage of the curl suites is tracked in [`docs/processes/curl-coverage.md`](docs/processes/curl-coverage.md).

Configuration lives in `config/default.yaml` (struct definitions in `src/infra/config/config.go`) and is overridden by environment variables; see `.env.example`. Local Kubernetes setup is described in [`docs/setup/local-kubernetes-setup-and-decisions.md`](docs/setup/local-kubernetes-setup-and-decisions.md).

See [`CONTRIBUTING.md`](CONTRIBUTING.md) and [`SECURITY.md`](SECURITY.md).

---

## License

GPL-3.0. See [`LICENSE`](LICENSE).
