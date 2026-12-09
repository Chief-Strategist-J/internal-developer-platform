# Contributing to internal-developer-platform

This repository is the control plane for provisioning and operating Kubernetes workloads (GKE primary, AWS secondary). A mistake here can reach production clusters, so the bar for changes is higher than for a typical application repo.

- **Security vulnerabilities:** do not open an issue or PR. Follow [SECURITY.md](SECURITY.md).
- **Design intent:** read `docs/desison/platform-decision-register.md` and the feature's folder under `docs/features/<feature>/` before changing behaviour.
- **Status of each module:** the README lists which feature modules are wired into `src/main.go` and which are still pending. Do not assume a directory under `src/features/` is live.

---

## 1. Repository map

| Path | What lives here |
|---|---|
| `src/main.go`, `src/cmd/idp/` | Platform entry points. `src/main.go` wires active feature modules. |
| `src/app/` | Module registry, capability bindings, bridges, and the contract-parity test. |
| `src/features/<feature>/` | One directory per feature (see section 2). |
| `src/infra/` | Shared infrastructure: clients, resilience, middleware, observability. |
| `src/shared/` | Shared types, constants, errors, utilities. Keep it small. |
| `src/api/contracts/` | OpenAPI, AsyncAPI, GraphQL contracts, problem types, and `changelog.md` files. |
| `contracts/` | Repo-level contracts. |
| `database/` | Roles, topology, row-level security, `schema.lock`. |
| `typescript-modules/` | Next.js developer portal. |
| `rust-modules/`, `cpp-modules/` | Polyglot workers and engines. Built when the toolchain is present. |
| `deploy/` | `k8s` (kustomize), `helm`, `argocd`, `docker`, `terraform`, `topology`, `release`. |
| `scripts/` | Build, check, migrate, test, DR and deploy scripts. |
| `docs/` | Decision register, per-feature docs, runbooks, setup guides. |
| `integration-policy.yml` | Organisation-wide numeric parameters, each with a declared source. |
| `violations.todo.yml` | Architecture-violation ratchet. It must stay empty. |

## 2. Anatomy of a feature

```
src/features/<feature>/
  context.yml                 # feature contract: owners, ports, entities, invariants
  <feature>.module.go         # wiring into the platform
  index.go
  tests/                      # *_architecture_test.go, *_guardrails_test.go, service/rest/rules tests
  internal/
    api/rest/v1/              # HTTP handlers
    service/
    contracts/
    domain/{machines,rules}/  # state machines and business rules
    infrastructure/{ports,adapters,queries}/
  database/migrations/        # NNN_name.up.sql and NNN_name.down.sql
```

Rules the CI gate enforces (`scripts/check/check-all-contracts.sh`):

- Every active feature has a non-empty `context.yml` (DC-10).
- Every field in an entity declares `type`, `null`, `default`, `normalize`, `constraints`, `mutability`, `data_class` (DC-11).
- Every entity has invariants and every invariant names `enforced_by` (DC-12).
- A critical entity cannot use `history: current-only` (DC-18).

Run the script locally. Its output is the authoritative list; the rules above are a summary and may lag the script.

## 3. Prerequisites

| Tool | Needed for |
|---|---|
| Go (version in `go.mod`) | backend, tests |
| Node.js and npm | `typescript-modules/` |
| Python 3 | `scripts/check/check-all-contracts.sh` |
| PostgreSQL client (`psql`) and a database | migrations, Postgres-backed tests |
| Docker, `kubectl`, `kind` | local cluster (`make k8s-*`) |
| `cargo`, `cmake` | optional; `make build` skips them with a message if absent |

```bash
cp .env.example .env     # .env is git-ignored; never commit it
```

`.env.example` must match `config/env.schema`. If you add a variable, update both.

## 4. Build and test

Run these before opening a PR. They mirror CI (`.github/workflows/ci-platform-main.yml`).

```bash
go mod verify
bash scripts/check/check-all-contracts.sh
go test -race -timeout 300s ./...

# portal
cd typescript-modules && npm ci && npm run typecheck && npm test

# manifests (only if you touched deploy/k8s)
kubectl kustomize deploy/k8s/base/observability > /dev/null
kubectl kustomize deploy/k8s/base/apps > /dev/null
kubectl kustomize deploy/k8s/overlays/dev > /dev/null
```

Useful targets: `make build`, `make test`, `make k8s-up`, `make k8s-status`, `make k8s-down`.

Per-feature workflows (`ci-<feature>.yml`) also run on PRs that touch that feature. End-to-end scripts live in `scripts/test/` (`*.curl.sh`); this platform is API-first, so they exercise it with `curl`.

## 5. Changing things

### 5.1 API contracts
- The OpenAPI file under `src/api/contracts/openapi/` is the source of truth for a feature's REST surface.
- Change the contract, the handler, and the parity test (`src/app/contract_parity_test.go`) in the same PR.
- Add an entry to the relevant `changelog.md`. A breaking change needs a new version path, not an edit in place.

### 5.2 Database migrations
- Add `NNN_name.up.sql` **and** `NNN_name.down.sql` under the feature's `database/migrations/`.
- Never edit a migration that has been merged. Add a new one.
- Migrations are forward-compatible: old code must keep working while the migration runs (add nullable or defaulted columns, backfill, then enforce).
- Apply locally with `scripts/migrate/migrate.sh`; test the rollback with `scripts/migrate/rollback.sh`.
- Changes to roles, RLS, or topology go in `database/` and need a security-owner review.

### 5.3 Wiring a new feature
1. Create the directory with the layout in section 2 and a complete `context.yml`.
2. Register it in `src/app/modules.go` and `src/app/capability_bindings.go`; add the bridge if it crosses features.
3. Add contracts, migrations, architecture and guardrail tests.
4. Add `docs/features/<feature>/` and a `ci-<feature>.yml` workflow.
5. Update the status in `README.md`.

### 5.4 Numeric policy values
Timeouts, retry limits, waiver durations and similar values live in `integration-policy.yml`. Every parameter needs a `source` (decision, vendor_doc, regulation or measured). Do not hardcode a number in Go that belongs there.

### 5.5 Dynamic by default
No hardcoded project IDs, regions, cluster names, account IDs or URLs. Resolve them from configuration or the request. If a value truly must be fixed, say why in the PR.

## 6. Security rules for every PR

- No secrets, tokens, keys or real account identifiers in code, tests, fixtures, scripts or docs. Use obviously fake values.
- No long-lived cloud keys. Use workload identity or short-lived credentials.
- Least privilege: a new RBAC role, IAM binding or Kubernetes permission must be justified in the PR description.
- Do not log secret values or full request bodies that may contain them.
- Image references are digests (`sha256:...`), not mutable tags.
- Destructive or irreversible operations need an explicit approval path and an audit record.
- New dependencies: state why, check the licence, and run `go mod verify`.

## 7. Pull requests

- Branch from `main`; keep PRs focused on one concern.
- Title in the imperative mood and scoped to a feature, for example `cost-allocation: reject negative budget`.
- Describe **what changed, why, and how you tested it**. For risky changes include rollback steps.
- Link the decision-register item or issue if one exists. If you are changing a recorded decision, add or update the entry in the same PR.
- Tests are required for behaviour changes: unit plus the architecture and guardrail tests for the feature. A bug fix includes a test that fails without the fix.
- Do not weaken a gate (skip a test, loosen a check, add to `violations.todo.yml`) to get green. If a gate is wrong, fix the gate in its own PR.
- Required checks must pass before merge.

### Change classes

| Class | Examples | Review |
|---|---|---|
| Low | docs, tests, internal refactor with no behaviour change | one maintainer |
| Standard | feature logic, new endpoint, new migration | feature owner in `context.yml` |
| Sensitive | auth, RBAC, secrets, `database/` roles/RLS, `deploy/`, CI workflows, anything that reaches a cluster or cloud account | feature owner plus `@platform-security` |
| Emergency | live incident fix | merge first, then a follow-up PR within 24 hours with the retro and tests |

## 8. Working with AI coding tools

The repo ships `CLAUDE.md`, `AGENTS.md`, `GEMINI.md` and `.github/copilot-instructions.md`. They are generated or maintained for agents. If you use an agent:

- You are responsible for every line it produces; review it as you would a colleague's PR.
- Do not let an agent edit migrations, `database/`, `deploy/` or workflows without reading the diff.
- Do not paste secrets or production data into prompts.

## 9. Licence

By contributing you agree that your contribution is licensed under the repository's [LICENSE](LICENSE).
