# Threat Model & Security Boundaries

This document summarizes the primary trust boundaries, assets, mitigations, and tracked security gaps of `internal-developer-platform`. For reporting vulnerabilities and supported branches, see [`SECURITY.md`](SECURITY.md).

---

## 1. Critical Assets Protected

| Asset | Storage / Control |
|---|---|
| Tenant workload & cluster state | PostgreSQL multi-tenant schemas with RLS ([`database/`](database/)), Kubernetes `client-go` |
| Tenant encryption keys, static secrets & dynamic leases | [`src/features/secrets-management/`](src/features/secrets-management/) (envelope encryption, K8s KMS bridge, buffer zeroization) |
| Signed credentials, JWT signing keys, webhook secrets | Environment/Secret injection (`JWT_SECRET`, `RBAC_BOOTSTRAP_SECRET`, `GITOPS_WEBHOOK_SECRET`, `API_PAGE_CURSOR_SECRET`) |
| Cloud connections & Terraform state/workspaces | [`src/features/infrastructure-as-code/`](src/features/infrastructure-as-code/) & [`src/features/self-service-provisioning/`](src/features/self-service-provisioning/) |
| Container supply chain | [`src/features/image-security/`](src/features/image-security/) & [`src/features/policy-as-code/`](src/features/policy-as-code/) (digest pinning, waivers, VEX, CEL policies) |

---

## 2. Trust Boundaries & Controls

1. **External HTTP / Webhook Edge -> `platform-api`:**
   - Verified JWT bearer authentication + RBAC permission checks per route (`RequirePermission`).
   - Strict closed JSON decoding (`DecodeStrictJSON`), bounded payload sizes, and HMAC-signed pagination cursors.
   - GitHub/Alertmanager webhook verification with fail-closed behavior when webhook secrets are missing.
   - Idempotency enforcement (`Idempotency-Key`) backed by Redis/Postgres preventing duplicate state transitions.
2. **Service Layer -> PostgreSQL:**
   - Tenant context extracted from verified credentials (`VerifyPrincipalMatch`) rather than trusting conflicting request headers.
   - Schema isolation and Row-Level Security (RLS) policies defined in [`database/`](database/) and per-feature migrations.
3. **Platform -> Downstream Cloud / Docker / Git / Scanners:**
   - Fail-closed bridges in [`src/app/bridges/`](src/app/bridges/) reject calls when kill switches trigger, deadline budgets are insufficient, or downstream KMS/scanner/Git endpoints are unconfigured (`503` / `424`).
   - Docker host registration validates endpoint allowlists against SSRF.
   - Image security blocks unpinned mutable tags outside local/dev unless verified against platform builds/registries.
4. **Repository & Supply Chain Boundary:**
   - Protected `main` with mandatory SSH/GPG commit signatures, `CODEOWNERS` security team gating (`@platform-security`), `go mod verify`, and automated [`.github/workflows/codeql.yml`](.github/workflows/codeql.yml) across Go, TypeScript/JavaScript, and GitHub Actions.

---

## 3. Known Open Security Risks

See each feature's `failure-cases.md` and [`README.md#known-gaps`](README.md#known-gaps) for active gaps before production exposure:
- Some ID-only handlers in `environment-management` and 5 tables require tighter empty-tenant RLS hardening (see [`docs/features/environment-management/failure-cases.md`](docs/features/environment-management/failure-cases.md)).
- Some approval endpoints (`environment-management`, `automated-rollback`) still accept approver identifiers from the request body alongside caller checks.
- Rollback Git PR automation and quarantine isolation paths remain incomplete ([`docs/features/automated-rollback/failure-cases.md`](docs/features/automated-rollback/failure-cases.md)).
