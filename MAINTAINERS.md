# Maintainers

This file documents repository ownership matching [`CODEOWNERS`](CODEOWNERS) and [`GOVERNANCE.md`](GOVERNANCE.md).

---

## Lead & Teams

| Role / Team | Scope | Contact / Handle |
|---|---|---|
| Lead Maintainer | Project stewardship & releases | Jaydeep Vagh (`jaydeep.9664920749@gmail.com`) |
| Core Engineering | Control plane, app composition, contracts, database, all platform features (except dedicated security overrides) | `@platform-core` |
| Platform Security | `identity-integration`, `integrations.yml`, `integration-policy.yml`, security advisories, RBAC/RLS/KMS reviews | `@platform-security` |

---

## Path Ownership Summary

| Path | Required Reviewers |
|---|---|
| `*` (default fallback), `/contracts/`, `/database/`, `/src/app/`, `/src/infra/`, `/src/shared/` | `@platform-core` |
| `/integrations.yml`, `/integration-policy.yml` | `@platform-core` + `@platform-security` |
| `/src/features/identity-integration/` | `@platform-security` |
| All other `/src/features/<feature>/` packages (`27` features; `mesh`, `routing`, and `server-deployment` currently fall under the `* @platform-core` default rule in `CODEOWNERS`) | `@platform-core` |

Changes to `.github/workflows/` or security-critical paths in `role-based-access-control`, `secrets-management`, and `deploy/` should additionally request `@platform-security` review per [`CONTRIBUTING.md`](CONTRIBUTING.md).

---

## Updating Ownership

To update maintainers or team assignments:
1. Update [`CODEOWNERS`](CODEOWNERS) and this file in the same PR.
2. Update any impacted feature's `src/features/<feature>/context.yml`.
3. Obtain approval from `@platform-core` and (for security paths) `@platform-security`.
