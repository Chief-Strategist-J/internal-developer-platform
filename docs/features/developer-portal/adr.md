# Architecture Decision Records (ADRs) — `developer-portal`

> [!NOTE]
> `src/features/developer-portal` currently contains `context.yml` (`mode: stateless_hexagonal`). The ADRs below capture the proposed target architecture derived from [business-logic.md](file:///home/btpl-lap-22/live/System-Architect/internal-developer-platform/docs/features/developer-portal/business-logic.md) while open platform blockers `D-PORTAL`, `D-TPL`, `D-SCM`, `D-IDP-ROLE`, and `B-1` await final decisions.

## ADR-001: Zero Control-Plane Privilege in Portal ("UI Over Owning APIs Only")
- **Status**: Proposed
- **Date**: 2026-12-09
- **Platform Invariants**: `PP-1`, `PP-2`, `PP-3`, `PI-B02`, `PI-B03`, `PI-E01`, `PI-E02`, `PI-G01`
- **Context**: Developer portals often become monolithic shadow control planes carrying cluster-admin kubeconfigs or shared cloud IAM keys, creating confused-deputy vulnerabilities and bypassing RBAC/GitOps gates (`V-73`).
- **Decision**:
  1. Strip the portal backend service identity of all direct Kubernetes/cloud mutation privileges (`PI-B03`).
  2. Map every self-service action (`READ | STANDARD | SENSITIVE | DESTRUCTIVE`) to a single operation on the owning platform API (e.g., Workload API) via an audited action broker with deterministic `Idempotency-Key` (`PI-E01`, `PI-E03`).
  3. Re-authorize every call at the owning API Policy Decision Point (`PI-B02`) and route desired-state mutations through signed Git PRs rather than live cluster patches (`PI-E02`).
  4. Keep platform CLI/REST operational paths independently usable when the portal itself is unavailable (`PI-G01`).
- **Consequences**:
  - *Positive*: Eliminates portal-level privilege escalation and guarantees portal outages never block incident response or rollbacks.
  - *Negative*: Action latency depends on downstream owning-API `202` async handoff and status polling rather than synchronous portal local state.

---

## ADR-002: OIDC + PKCE AuthN, Single IdP Resolver & Audience-Exchanged Tokens (No Static Proxies)
- **Status**: Proposed
- **Date**: 2026-12-09
- **Platform Invariants**: `PI-A01..A06`, `PI-B01`, `PI-D01..D03`, `PI-F01..F02`
- **Context**: Default portal starters ship with guest providers, allow-all permission modules (`V-72`), multi-resolver email account-hijacking risks (`V-74`), static proxy vendor tokens causing confused-deputy tenant leaks (`V-73`), and cross-site cookie hijacking over WebSockets (`V-79`).
- **Decision**:
  1. Enforce OIDC with Authorization Code + PKCE (never Implicit Grant); require catalog user resolution backed solely by IdP ingestion (`PI-A01..A04`).
  2. Remove allow-all RBAC policies (`PI-B01`) and unauthenticated backend plugin/proxy defaults (`PI-D01`, `PI-D02`).
  3. Ban static shared proxy credentials (`PI-D03`); exchange user identity via audience-restricted per-downstream tokens (e.g., RFC 8693 token exchange, `PI-A06`) plus fresh WebAuthn/IdP step-up for `SENSITIVE`/`DESTRUCTIVE` actions (`PI-A05`).
  4. Require exact origin allowlist matching and token authentication with periodic re-validation on real-time streaming WebSockets (`PI-F01`, `PI-F02`).
- **Consequences**:
  - *Positive*: Prevents cross-tenant proxy leakage, token replay across APIs, and cross-site WebSocket hijacking.
  - *Negative*: Requires IdP token-exchange configuration and short-lived break-glass authentication outside the portal when IdP is down (`EC-P41`).

---

## ADR-003: Sandboxed CI Documentation Builds & Dual-Approved Catalog Governance
- **Status**: Proposed
- **Date**: 2026-12-09
- **Platform Invariants**: `PI-C01..C04`, `PI-D04..D06`
- **Context**: 2026 TechDocs advisories (`V-78`) demonstrated RCE via doc hooks, arbitrary file read via symlinks, SSRF, and cross-entity static read bypasses, while Backstage catalog defaults allow tenants to edit `spec.owner` or forge `Group`/`User` YAML entities (`V-75`).
- **Decision**:
  1. Never render documentation inside the portal runtime; build TechDocs inside ephemeral, credential-free CI containers with strict plugin/hook allowlists, symlink rejection, secret scans, isolated storage, and per-entity authorization on reads (`PI-D05`).
  2. Ingest `User` and `Group` catalog entities strictly from the enterprise IdP (`PI-C01`); restrict `Location` registration to platform admins (`PI-C04`) and trusted reading allowlists (`PI-C03`).
  3. Require dual approval (old + new owner) in CI for catalog `spec.owner` changes (`PI-C02`), and pin/attest all third-party portal plugins via SBOM (`PI-D04`).
- **Consequences**:
  - *Positive*: Isolates doc rendering exploits away from portal credentials and prevents tenant self-promotion via YAML catalog edits.
  - *Negative*: Documentation updates incur asynchronous CI build delay before appearing in the portal viewer.
