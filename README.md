# Internal Developer Platform (IDP)

A self-hosted platform that takes a service from **application code + `Dockerfile`** to a **scanned, policy-checked, observable Kubernetes workload** with one command, one API call or one click in the portal. Developers don't write Kubernetes YAML, Terraform, policy rules or rollback scripts.

> **Status (module, migration, and stack counts checked on 2027-01-01):** **28 feature modules** are built and wired into the API in [`src/app/compose.go`](src/app/compose.go), with `253` feature `.up.sql` migrations and `60` shared ones (`313` total). The [Known gaps](#known-gaps) combine earlier `failure-cases.md` notes with gaps verified on 2027-01-01; the platform is still being hardened before production use. See also [`docs/processes/pending-work.md`](docs/processes/pending-work.md).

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

## Local development

### Run it

```bash
bash scripts/run/dev.sh   # asks: backend, portal, both, cluster and port forwards, or update the cluster
```

The portal is on `http://localhost:7007`. Without a sign-in provider, its sign-in button gives you a local administrator session.

### Sign-in with Keycloak

```bash
cp .env.example .env.keycloak.local              # then fill in the "tool settings: keycloak" lines
bash scripts/run/dev.sh keycloak-install         # Keycloak and a test mailbox in Docker; the API must be running
```

New users register on the sign-in page, confirm their email in the test mailbox (`http://localhost:8025`), and wait for an administrator to approve them.

### Test accounts (local development only)

| Email | Password | Role |
|---|---|---|
| `admin@idp.local` | `Idp-b7bdbfd7b6e4f19f` | Platform administrator |
| `developer@idp.local` | `Idp-3e4db0e82656a81b` | Developer |

`keycloak-install` does not create these accounts yet; that change is not merged. Until then, register them yourself. To make the first one an administrator, add it to the administrator group in Keycloak and run `keycloak-install` again. These passwords are public: use them only on your own machine.

---

## Using the portal

Start it on your own machine, then open `http://localhost:7007` and sign in with a test account:

```bash
DEPS_MODE=local bash scripts/run/dev.sh portal   # needs the local cluster; compiles the backend
```

| I want to | Where |
|---|---|
| Connect a repository | **Source control** (6-tab vertical rail) or **Infrastructure → Connectors → Git providers** |
| Connect a cloud account, SSH server, monitoring source, or Docker host | **Infrastructure → Connectors** (`Cloud & HTTP`, `SSH servers`, `Monitoring sources`, `Git providers`, `Docker hosts`) |
| Deploy an app | **Deployments** (vertical rail: `Quick deploy`, `Manual deploy`, `Live & images`, `SSH servers`) |
| Start an app again after a stop or a machine restart | **Deployments** → run history → **Start / restart** (a platform-built image is rebuilt from the stored commit) |
| Record release approval votes & decisions | **Deployments → Decision records** |
| Inspect logs, traces, probes, server logs, or mesh | **Observability** (vertical rail: `Logs`, `Compare`, `Explore`, `Signals`, `Monitoring`, `Health & Diagnostics`, `Dashboards & Alerts`, `Servers & Agents`, `Mesh`) |
| Manage Kubernetes nodes, capacity, and Docker hosts | **Infrastructure → Clusters & Docker** (vertical rail, including **Capacity**) |
| Manage members, org directory, offboarding, roles, and access | **Security → Identity** (`Members`, `Org directory`, `Offboarding`) & **RBAC** (`Access requests`, `Guest extensions`, custom roles matrix) |
| Review incidents & on-call handoffs | **Incidents** (`Incidents`, `App incidents`, `On-call handoff`) |
| Review audit history, export, and retention | **Governance → Audit trail** (`Platform events`, `Identity audit`) |
| Vote on provisioning priorities | **Self-service → Priority voting** |

Add and edit forms open as full pages; the back arrow leaves without saving.

### Production readiness: not ready yet

As of 2027-01-01 (see also [Known gaps](#known-gaps)):

- Browser tests of the portal still have failures in several screens, and the full deploy, rollback, autoscaling and routing path has not been re-run.
- Some features stay off until an administrator supplies settings: preview environments (Cloud DNS project and zone), infrastructure runs (stack file name and source-control target) and access alerts (SIEM webhook).
- Images built only on your machine can fail the image scan, because the scanner cannot download them.
- Nothing restarts by itself after a machine restart.
- Newly added IAM/RBAC/audit/observability work has known wiring gaps listed below (e.g., offboarding ownership checks wired for `services` only, unmounted `ServiceStatusCard`, and no automated audit retention purge).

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
| Platform API and workers | `src/` | Go 1.27.0, modular monolith, one package per feature under `src/features/` |
| Durable workflows | `src/infra/orchestration`, `src/cmd/orchestration-worker` | Temporal |
| Data | `database/`, per-feature migrations | PostgreSQL with row-level security, Redis |
| Messaging | `messaging/` | NATS, transactional outbox |
| Observability | `src/infra`, `deploy/` | OpenTelemetry, Prometheus, Grafana |
| Developer portal | `typescript-modules/` | Next.js 16 (`^16.5.3`), React 19 (`^19.3.1`), Mantine 9 (`^9.9.2`), TypeScript (`^7.1.2`) |
| CLI | `src/cmd/idp` | Go |
| Deployment | `deploy/` | Helm, Kustomize (`deploy/k8s`), Argo CD app-of-apps (`deploy/argocd`), Terraform (`deploy/terraform`) |
| API contracts | `src/api/contracts` (also `contracts/`) | OpenAPI and AsyncAPI per feature |
| CI | `.github/workflows` | One workflow per feature, a main platform workflow, CodeQL, release |

Other binaries in `src/cmd`: `migrate`, `local-git-worker`, `orchestration-worker`, `replay-dead-letters`.

---

## Feature modules

Each feature has docs in `docs/features/<feature>/` (`overview.md`, `adr.md`, `diagrams.md`, `failure-cases.md`).

| Feature | Wired | Notes |
|---|---|---|
| `deployment-orchestrator` | Yes | Deploy pipeline, build modes, run history, apps/builds/compose, workload endpoints, and change-approval decision records |
| `source-control-integration` | Yes | GitHub connect (centralized under `Connectors → Git providers`), webhooks with dead-letter queue, Dockerfile/Compose discovery |
| `service-catalog` | Yes | Service entries plus custom app domains, DNS verification, and SSL lifecycle |
| `role-based-access-control` | Yes | Built-in/custom roles matrix, two-person access requests, guest grant preview/extend/revoke/undo, and `RBACMiddleware.Allows()` |
| `identity-integration` | Yes | Members & invites, profile photos, Keycloak admin connection (`secret_ref`), org directory/reporting line, and scheduled member offboarding |
| `platform-regime` | Yes | |
| `image-security` | Yes | Vulnerability scans, waivers, VEX, quarantine, registries, and image inventory |
| `policy-as-code` | Yes | CEL policies, violations/exceptions, and Terraform plan policy-check |
| `disaster-recovery` | Yes | |
| `health-checks` | Yes | Platform liveness/readiness probes (grouped under `Observability → Health & Diagnostics → Platform probes`) |
| `secrets-management` | Yes | Static secrets with envelope encryption, lease management, K8s KMS client when configured |
| `environment-management` | Yes | Environments plus app env variables, config summary, and secret rotation |
| `self-service-provisioning` | Yes | Cloud resources, async ops, AWS/GCP discovery, cluster infra & posture, priority voting, and backend-only choice lists |
| `kubernetes-workload-provisioning` | Yes | Kubernetes workloads, cluster management, per-node team CPU capacity limits & pinning, per-tenant GKE, Docker hosts/settings |
| `gitops-reconciliation` | Yes | |
| `deployment-strategies` | Yes | Rolling, blue-green, canary (combined `Rollouts` view) |
| `infrastructure-as-code` | Yes | Unified `Connectors` hub plus legacy `/iac` stacks and Terraform cloud connections, templates, workspaces, plans, runs, drift, targets |
| `automated-rollback` | Partial | See known gaps |
| `autoscaling` | Yes | |
| `cost-allocation` | Yes | Cost-allocation runs plus `/cloud-costs` overview, trends, forecasts, and budgets |
| `centralized-observability` | Yes | Loki logs, Tempo traces, Istio mesh `p50`/`p95`/`p99` quantiles, monitoring/diagnostics/health checks, Docker host metrics, and overview API (card UI unmounted) |
| `slo-management` | Yes | SLO definitions, fixed-point error budget & burn-rate evaluation, freezes, scorecards, and PagerDuty/Jira dispatch |
| `incident-management` | Yes | Incident lifecycle, webhooks, per-app incident queries, on-call handoffs with read-back/confirm/accept, and escalation settings |
| `platform-audit-trail` | Yes | Append-only ledger with hash chain, redaction, timeline with diffs, formula-safe CSV/JSON export, retention settings, and broker recorder wiring |
| `service-templates` | Yes | Golden-path template registry, scaffolding, and portal screens wired via `TemplatesModule` |
| `mesh` | Yes | Service mesh settings and traffic control |
| `routing` | Yes | Gateways, routes and network changes |
| `server-deployment` | Yes | SSH host registry (trust-gated discovery/log/setup flags), key rotation, commit-archive Docker build/run, nginx switch, rollback, app detail, top errors, and server log collection |

"Wired" means the module is built in `src/app` and serves its routes. It does not mean every path has been verified against a real cloud.

---

## Known gaps

These come from each feature's `failure-cases.md`. Read them before running this for real users.

- **Tenant isolation (`environment-management`):** some id-only handlers lack a tenant check, and row-level security on 5 tables can be bypassed with an empty tenant value. See [`docs/features/environment-management/failure-cases.md`](docs/features/environment-management/failure-cases.md).
- **Approvals:** `environment-management` and `automated-rollback` take the approver's identity from the request body instead of the authenticated caller.
- **Rollback (`automated-rollback`):** the abort pipeline can't resume after a crash, the revert pull request's branch and commit aren't created by the Git adapters, and quarantine isolation isn't implemented. The module registers an outbox relay lifecycle (`config/default.yaml` sets `relay_interval_seconds: 5`, `batch_size: 50`, `max_attempts: 10`), and `src/app/compose.go` wires `Publisher: rollbackEvents(mw.broker)`, which returns `nil` (leaving events unpublished in the outbox) when `messaging.url` is empty (the shipped default in `config/default.yaml`). Several `rollback:` settings (forensics, feature flags, peer check, reaper) are not set in `config/default.yaml`, so those features stay off (`saturation_max: 0.8` and `outbox:` are set). See [`docs/features/automated-rollback/failure-cases.md`](docs/features/automated-rollback/failure-cases.md).
- **New endpoint live `curl` & runtime hardening:** Go DB integration tests cover the newer endpoints, while several live `curl` suites, CLI commands, and integration checks listed in [`docs/processes/pending-work.md`](docs/processes/pending-work.md) remain in progress.
- **Offboarding ownership wiring (`identity-integration`):** `contracts.OwnershipCategories` lists 6 categories, but only `services` is currently wired via `SetOwnershipSource` in `src/app/compose.go`; `repositories`, `servers`, `connectors`, `secrets`, and `clusters` are skipped during handover checks.
- **Audit permission mismatch (`platform-audit-trail` / `identity-integration` / `role-based-access-control`):** `/api/v1/audit/*` checks `audit:read` / `audit:update` / `audit:read-sensitive`, while `/api/v1/identity/audit-logs` checks `audit-logs:read`, and RBAC's custom role `PermissionCatalog` exposes `audit-logs:read` and `audit:read-sensitive` (not `audit:read` or `audit:update`).
- **Audit retention not enforced (`platform-audit-trail`):** `retention_settings` stores `retention_days` and emits `retention_changed`, but no automated purge/archival job removes expired rows yet.
- **Unmounted / backend-only additions:** `ServiceStatusCard` (`centralized-observability`) and `/api/v1/observability/views` are not mounted inside `LogExplorerView` yet (`overview.adapter.ts` also omits `PUT /views/{id}`); `/api/v1/choice-lists` (`self-service-provisioning`) has no frontend UI yet.
- **Server log retention validation quirk (`server-deployment`):** `log_retention_hours` is validated against `maxWindowDays` instead of an hour-based bound.
- **Service catalog:** Deploys do not yet block on catalog ownership checks.
- **Docs & metadata drift:** [`TODO.md`](TODO.md) tracks long-term interview prep and architecture study milestones rather than live feature status. The header comment in `src/app/compose.go` (line 5) still says `all 19 feature modules` despite 28 wired modules.

---

## Development

```bash
make build        # Go backend/CLI and TypeScript developer portal
make test
bash scripts/run/dev.sh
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

## Documentation Index

| Document | Purpose |
|---|---|
| [`docs/README.md`](docs/README.md) | Simple one-page map of all documentation (start here) |
| [`docs/portal.md`](docs/portal.md) | Developer portal architecture, auth flow, and UI-only modules |
| [`ARCHITECTURE.md`](ARCHITECTURE.md) | System overview, binaries, bounded contexts, data & messaging topology |
| [`CONTRIBUTING.md`](CONTRIBUTING.md) | Dev setup, verification gates, migrations, signed PR workflow |
| [`GOVERNANCE.md`](GOVERNANCE.md) | Project roles, ADR decision process, branch protection rules |
| [`MAINTAINERS.md`](MAINTAINERS.md) | Team ownership aligned with `CODEOWNERS` |
| [`SECURITY.md`](SECURITY.md) | Coordinated vulnerability disclosure and supported branches |
| [`THREAT_MODEL.md`](THREAT_MODEL.md) | Trust boundaries, multi-tenant RLS, KMS/secrets, and container security |
| [`SUPPORT.md`](SUPPORT.md) | Debugging helpers, issue intake, and runbook links |
| [`RELEASE.md`](RELEASE.md) | Tagging, cross-compiled `idp` binaries, checksums, and compatibility rules |
| [`CHANGELOG.md`](CHANGELOG.md) | Unreleased and released platform changes |
| [`CODE_OF_CONDUCT.md`](CODE_OF_CONDUCT.md) | Community standards and enforcement |

---

## License

GPL-3.0. See [`LICENSE`](LICENSE).
