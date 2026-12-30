# Project Governance

`internal-developer-platform` uses a maintainer-led governance model aligned with [`CODEOWNERS`](CODEOWNERS) and GitHub branch protection on `main`.

---

## 1. Roles and Responsibilities

| Role | GitHub Team / Identity | Scope & Authority |
|---|---|---|
| **Contributors** | Any developer opening issues or signed PRs | Follow [`CONTRIBUTING.md`](CONTRIBUTING.md) and [`CODE_OF_CONDUCT.md`](CODE_OF_CONDUCT.md) |
| **Platform Core Maintainers** | `@platform-core` | Architecture integrity, module composition, CI/release health, PR reviews & merges |
| **Platform Security Maintainers** | `@platform-security` | Auth/RBAC, secrets/KMS, PostgreSQL RLS/roles (`database/`), CI workflows, CodeQL/advisories |
| **Feature Owners** | Declared in `src/features/<feature>/context.yml` and [`CODEOWNERS`](CODEOWNERS) | Domain contracts, invariant enforcement, feature migrations, curl/integration suites |

See [`MAINTAINERS.md`](MAINTAINERS.md) for current team ownership mapping.

---

## 2. Decision-Making & ADRs

- **Routine fixes and feature work:** Decided via pull request review by the applicable owners.
- **Cross-feature, schema, or security-boundary changes:** Must be documented as an Architecture Decision Record (ADR) under [`docs/decisions/`](docs/decisions/) (existing decisions are indexed in [`docs/decisions/README.md`](docs/decisions/README.md) and [`docs/decisions/platform-decision-register.md`](docs/decisions/platform-decision-register.md)).
- **Numeric policy changes:** Limits, timeouts, and retry parameters changed in [`integration-policy.yml`](integration-policy.yml) or [`integrations.yml`](integrations.yml) require explicit rationale and source attribution in the PR.

---

## 3. Merge Policy & Protected `main`

1. No direct commits, deletions, or force-pushes to `main`. All changes enter via Pull Request.
2. Every commit targeting `main` must carry a verified cryptographic signature (SSH or GPG).
3. Required status checks—[`ci-platform-main.yml`](.github/workflows/ci-platform-main.yml), affected per-feature `ci-<feature>.yml` workflows, and [`codeql.yml`](.github/workflows/codeql.yml)—must pass before merge.
4. Changes touching [`database/`](database/), `integrations.yml`, `integration-policy.yml`, `deploy/`, `identity-integration`, `role-based-access-control`, or `secrets-management` require `@platform-security` sign-off in addition to `@platform-core`.
5. No contributor or maintainer may disable a gate or skip security checks to force a merge.

---

## 4. Escalation & Dispute Resolution

When maintainers disagree on an architectural or security trade-off:
1. Document options, trade-offs, and invariants in the PR or a draft ADR under [`docs/decisions/`](docs/decisions/).
2. Escalate to `@platform-core` and `@platform-security` leads for final resolution.
3. Record the decision in the ADR register before merging conflicting code.

---

## 5. Becoming a Maintainer

Contributors with sustained, high-quality, signed contributions across a feature module or infrastructure subsystem may be nominated by an existing maintainer in `@platform-core` and added to [`MAINTAINERS.md`](MAINTAINERS.md) and [`CODEOWNERS`](CODEOWNERS). Inactive maintainers may step down to emeritus status or be rotated during quarterly access reviews.
