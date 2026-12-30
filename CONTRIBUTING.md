# Contributing to internal-developer-platform

This repository is the control plane for provisioning and operating Kubernetes, Docker, and cloud infrastructure workloads. Changes here can affect deployment pipelines, cluster state, secrets, and multi-tenant isolation, so contributions follow strict contract, security, and verification standards.

- **Security vulnerabilities:** Do **not** open a public issue or PR. Follow [`SECURITY.md`](SECURITY.md) or GitHub Private Vulnerability Reporting.
- **Architecture & design intent:** Read [`ARCHITECTURE.md`](ARCHITECTURE.md), [`docs/decisions/platform-decision-register.md`](docs/decisions/platform-decision-register.md), [`docs/decisions/`](docs/decisions/), and the relevant feature directory under [`docs/features/`](docs/features/) before changing behavior.
- **Governance & conduct:** All contributors agree to abide by [`CODE_OF_CONDUCT.md`](CODE_OF_CONDUCT.md) and [`GOVERNANCE.md`](GOVERNANCE.md).

---

## 1. Repository Map

| Path | Purpose |
|---|---|
| [`src/main.go`](src/main.go), [`src/cmd/`](src/cmd/) | Platform binaries: `platform-api` (`src/main.go`), `idp` CLI (`src/cmd/idp`), `migrate`, `local-git-worker`, `orchestration-worker`, and `replay-dead-letters`. |
| [`src/app/`](src/app/) | Modular-monolith wiring (`compose*.go`, `modules.go`, `capability_bindings.go`, `step_bindings.go`), cross-feature [`bridges/`](src/app/bridges/), and [`contract_parity_test.go`](src/app/contract_parity_test.go). |
| [`src/features/<feature>/`](src/features/) | 28 bounded-context feature modules (see Section 2). |
| [`src/infra/`](src/infra/) | Shared chassis: config, PostgreSQL, Redis, NATS/messaging, Temporal orchestration, HTTP middleware, resilience clients, and OpenTelemetry observability. |
| [`src/shared/`](src/shared/) | Small shared types, constants, errors, and domain helpers. |
| [`src/api/contracts/`](src/api/contracts/), [`contracts/`](contracts/) | OpenAPI, AsyncAPI, problem definitions, and per-contract changelogs. |
| [`database/`](database/) | Database roles (`roles.sql`), PostgreSQL configuration, migrations, and `schema.lock`. |
| [`messaging/`](messaging/) | Event topics, schemas, policies, and `topics.lock`. |
| [`config/`](config/), [`integrations.yml`](integrations.yml), [`integration-policy.yml`](integration-policy.yml) | Default runtime settings, endpoint catalog, env schema, feature flags, platform regimes, and external integration policies. |
| [`typescript-modules/`](typescript-modules/) | Next.js developer portal UI and Playwright E2E/visual suites. |
| [`deploy/`](deploy/) | Deployment definitions: `k8s` (Kustomize), `helm`, `argocd`, `docker`, `terraform`, `topology`, `release`. |
| [`scripts/`](scripts/) | Local dev (`run/dev.sh`), schema migrations (`migrate/`), and verification suites (`test/`). |
| [`docs/`](docs/) | Decision register and ADRs (`decisions/`, with redirect stubs in `desison/`), per-feature docs, process records, runbooks, and local setup guides. |

---

## 2. Feature Module Layout

Each feature under `src/features/<feature>/` follows a hexagonal architecture:

```
src/features/<feature>/
  context.yml                 # ownership, ports, entities, invariants
  <feature>.module.go         # DI module constructor and router registration
  index.go                    # public exported module facade
  database/migrations/        # forward-compatible .up.sql and .down.sql files
  internal/
    api/rest/v1/              # HTTP handlers and route table
    contracts/                # typed request/response & bridge DTOs
    domain/{machines,rules}/  # pure state machines and business rules
    infrastructure/{ports,adapters,queries}/
    service/                  # application orchestration & transactions
  tests/                      # architecture, rule, guardrail, and DB integration tests
```

All 28 feature modules are currently wired into the platform composition in [`src/app/compose.go`](src/app/compose.go) (`src/features/server-deployment/` does not yet have a `context.yml`).

---

## 3. Prerequisites

| Tool | Version / Role |
|---|---|
| Go | Version declared in [`go.mod`](go.mod) (`go 1.27.0`) |
| Node.js & npm | Portal build, typecheck, `tsx` unit tests, and Playwright (`typescript-modules/`) |
| PostgreSQL 16 (`psql`) | Schema migrations and real-database integration tests |
| Redis | Idempotency store, caching, and API integration tests |
| Docker, `kubectl`, `kind` | Local Kubernetes cluster and manifest validation (`make k8s-*`) |

Local environment setup:

```bash
cp .env.example .env     # Never commit .env or .env.secrets-dev.local
```

Keep `.env.example` synchronized with [`config/env.schema`](config/env.schema) whenever you add or rename environment variables.

To run the full local development environment (backend, portal, debug helpers):

```bash
bash scripts/run/dev.sh          # interactive, or pass: all | backend | portal | urls | debug
```

---

## 4. Build, Verification, and CI Parity

Main CI is defined in [`.github/workflows/ci-platform-main.yml`](.github/workflows/ci-platform-main.yml), with additional per-feature workflows (`ci-<feature>.yml`) and [`codeql.yml`](.github/workflows/codeql.yml). Run the matching checks locally before opening or updating a PR:

### Go Backend & Database
```bash
go mod verify
go vet ./...
bash scripts/migrate/migrate.sh          # requires PostgreSQL reachable via DATABASE_URL
go test -race -timeout 300s ./...
```

### API & Operational Curl Suites
```bash
bash scripts/test/test.unit.sh
bash scripts/test/test.integration.sh    # requires PostgreSQL & Redis
bash scripts/test/test.curl-api.sh       # end-to-end REST contract verification
```

### Developer Portal (`typescript-modules/`)
```bash
cd typescript-modules
npm ci
npm run typecheck
npm test
# Optional UI suites when portal screens change:
# npm run test:visual
# npm run test:bdd
```

### Kubernetes Manifests (required when modifying `deploy/k8s/`)
```bash
kubectl kustomize deploy/k8s/base/observability > /dev/null
kubectl kustomize deploy/k8s/base/apps > /dev/null
kubectl kustomize deploy/k8s/overlays/dev > /dev/null
```

Useful [`Makefile`](Makefile) targets: `make build`, `make test`, `make docker-build`, `make k8s-render`, `make k8s-up`, `make k8s-status`, `make k8s-down`.

---

## 5. Change Standards

### 5.1 API Contracts
- OpenAPI specifications in [`src/api/contracts/openapi/`](src/api/contracts/openapi/) (and mirrored schemas in [`contracts/`](contracts/)) are the source of truth for every REST endpoint.
- Update the OpenAPI spec, handler/router, [`src/app/contract_parity_test.go`](src/app/contract_parity_test.go), and the feature curl script in the same PR.
- Breaking changes require a new API version path rather than mutating an existing contract in place.

### 5.2 Database Migrations
- Place paired `.up.sql` and `.down.sql` migrations in `src/features/<feature>/database/migrations/` (or [`database/migrations/`](database/migrations/) for shared/platform objects).
- Never modify a migration that has already been merged to `main`; create a new forward migration instead.
- Migrations must be expand-and-contract compatible so running binaries tolerate the schema transition.
- Verify both forward execution and rollback via [`scripts/migrate/migrate.sh`](scripts/migrate/migrate.sh) and [`scripts/migrate/rollback.sh`](scripts/migrate/rollback.sh).
- Changes to [`database/roles.sql`](database/roles.sql), row-level security policies, or database topology require review from `@platform-security` and `@platform-core`.

### 5.3 Configuration & Non-Hardcoded Values
- Limits, timeouts, retry budgets, and integration toggles belong in [`integration-policy.yml`](integration-policy.yml), [`integrations.yml`](integrations.yml), or [`config/`](config/) — never hardcoded inside handlers or services.
- Do not hardcode project IDs, hostnames, cluster names, ports, credentials, or URLs. Resolve them from config or request context.

### 5.4 No Fake or In-Memory Production Adapters
- Adapters must talk to real backing systems (PostgreSQL, Redis, NATS, Kubernetes, Temporal, cloud SDKs, container engines). Do not introduce in-memory bypasses, mock repositories, or stub adapters in production code or live integration paths.

---

## 6. Security & Compliance Requirements

- **Zero secrets in git:** Never commit `.env` files, private keys, API tokens, real cloud account IDs, or production fixtures.
- **Short-lived credentials:** Prefer workload identity and ephemeral tokens over static secrets.
- **Container image pinning:** Reference container images by immutable `sha256:` digest rather than mutable tags.
- **Signed commits mandatory (`required_signatures`):** Protected `main` requires cryptographically signed commits (`git config commit.gpgsign true` via SSH or GPG key registered on GitHub) and Developer Certificate of Origin sign-off (`git commit -s`).
- **Least privilege & auditability:** Document why any new RBAC permission, IAM binding, or cluster role is needed, and ensure destructive operations enforce explicit approval checks and emit audit trail events.
- **Dependencies:** Explain every new Go or npm dependency in the PR, confirm license compatibility with `GPL-3.0`, and run `go mod verify`.

---

## 7. Pull Request Workflow

1. Sync `main` (`git checkout main && git pull --ff-only`) and create a scoped branch (`feat/...`, `fix/...`, `docs/...`, `chore/...`). Never push or force-push directly to `main`.
2. Commit with SSH/GPG signature and DCO sign-off:
   ```bash
   git commit -s -S -m "feat(<scope>): concise imperative summary"
   ```
3. Fill out [`.github/PULL_REQUEST_TEMPLATE.md`](.github/PULL_REQUEST_TEMPLATE.md): what changed, why, ADR/issue references, risk/rollback plan, and exact verification commands executed.
4. Ensure CI (`ci-platform-main.yml`, relevant `ci-<feature>.yml`, and `codeql.yml`), review threads, and [`CODEOWNERS`](CODEOWNERS) approvals are green before merge.

### Review & Escalation Tiers

| Change Class | Scope Examples | Required Review |
|---|---|---|
| Low | Docs, comments, non-behavioral test cleanup | 1 maintainer (`@platform-core`) |
| Standard | Feature service logic, REST endpoint, portal screen, feature migration | Feature owner / `@platform-core` |
| Sensitive | Auth/RBAC, secrets/KMS, `database/` roles or RLS, `deploy/`, CI workflows, integration limits | `@platform-core` + `@platform-security` |
| Emergency | Production incident mitigation | Expedited review with mandatory follow-up test/postmortem PR within 24h |

---

## 8. AI-Assisted Contributions

This repository provides agent guidance in [`AGENTS.md`](AGENTS.md), [`CLAUDE.md`](CLAUDE.md), [`GEMINI.md`](GEMINI.md), and [`.github/copilot-instructions.md`](.github/copilot-instructions.md). If you use AI tooling:

- You remain fully accountable for correctness, security, and test fidelity of every line submitted.
- Inspect every diff across `database/`, migrations, `deploy/`, RBAC, secrets, and `.github/workflows/` manually before committing.
- Never paste credentials, private keys, or live customer/cluster data into prompts.

---

## 9. Support, Release, and Licensing

- **Support & Troubleshooting:** See [`SUPPORT.md`](SUPPORT.md) and [`docs/runbooks/`](docs/runbooks/).
- **Versioning & Releases:** See [`RELEASE.md`](RELEASE.md) and [`CHANGELOG.md`](CHANGELOG.md).
- **License:** Contributions are licensed under the repository's GNU General Public License v3.0 ([`LICENSE`](LICENSE)).
