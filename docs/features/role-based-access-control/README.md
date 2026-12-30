# Role-Based Access Control (`role-based-access-control`)

Authorizes every protected API request across the platform with HS256 JWT verification, Redis revocation checks, tenant-scoped RBAC/ABAC rules, DAG role hierarchies, and JIT/break-glass grants.
Provides the kernel `authz` capability (`RBACAuthorizerProvider`) and persists state/audit outbox rows in PostgreSQL (`role_based_access_control` schema, role `svc_rbac`).

## Wired Status

- **Module:** `rbac.BuildModule` wired in `src/app/compose.go:126` (`RBACModule`); provides `authz` via `RBACAuthorizerProvider` and mounts `RBACRouter`.
- **Middleware:** `middleware.NewRBACMiddleware(bindings.Authorizer).WithServerPolicy(cfg)` (`compose.go:128`) enforces `change_freeze_active` and `require_step_up_mfa` in production.
- **Bridges:** `IdentityRBACRevocationBridge` (`identity__rbac.bridge.go`), `SessionTokenProvider` (`compose.go:268`), `GitopsRBACBridge` (`gitops__rbac.bridge.go`), and `WorkloadRBACBridge` (`workload__rbac.bridge.go`).
- **Lifecycles:** `rbac.invalidation-listener` (Redis Pub/Sub `rbac:cache:invalidate`), `rbac.prune-scheduler` (24h ticker + Redis lease), `rbac.streaming-reaper` (60s ticker), `rbac.audit-outbox-relay` (5s ticker + `db.Exclusive`).
- **Tables (5 in `role_based_access_control`):** `rbac_roles`, `rbac_user_bindings`, `rbac_role_hierarchy`, `access_grants`, `rbac_audit_outbox`. RLS on the 3 tenant-scoped tables (`20261127120003`); `ON DELETE RESTRICT` on FKs (`20261207132100`, `20261207132200`).
- **Key Routes (18 patterns):** `/api/v1/auth/{token,me,revoke,evaluate,jit/grants,jit/grants/,bindings,bindings/claim,bindings/}` and `/api/v1/rbac/{authorize,roles/validate-hierarchy,sidecar/evaluate,least-privilege/analyze,least-privilege/prune,ebpf/enforce,leases/evaluate,jobs/evaluate-drift,sessions/stream}`.

## Which Doc to Read

| Goal | Read | Notes |
| --- | --- | --- |
| Decision trees, invariants (`P0-01`..`P1-04`), edge cases, roadmap | [overview.md](./overview.md) | Design & policy baseline |
| Architecture, sequence diagrams, config env vars, curl examples | [diagrams.md](./diagrams.md) | Updated for lifecycle & migration names |
| ADRs (`ADR-001`..`ADR-007`) & middleware call stacks | [adr.md](./adr.md) | Includes `2026-12-30` runtime verification note |
| Failure modes & recovery table | [failure-cases.md](./failure-cases.md) | Corrected fail-closed Redis behavior |

## Top Verified Caveats & Code Bugs

- **Redis outage fails closed (`401`):** No local in-memory blacklist fallback exists (`role-based-access-control.service.go:325-327, 459-463, 1091-1093`).
- **Sidecar & eBPF audit enqueue bug:** `recordSidecarAudit` (`service.go:349-360`) omits `ID` and writes `Decision: "ALLOW"`, which violates `rbac_audit_outbox`'s `CHECK (decision IN ('PERMIT','DENY','ELEVATED_PERMIT'))`; `enforceEBPFHookTraced` (`service.go:445-456`) also omits `ID`.
- **Swapped heartbeat args:** `EvaluateStreamingHeartbeat` (`service.go:1169`) and `reapStreams` (`service.go:1350`) pass `(expiresAt, sessionStart, now)` instead of `(grantExpiresAt, now, sessionStartedAt)` (`rules.go:510`).
- **Bridge OIDC gap:** `rbacBridgeAdapter.EvaluateAsyncJobDrift` (`role-based-access-control.module.go:64`) passes `nil` for `oidcIntrospect`, unlike the HTTP route (`EvaluateAsyncJobDriftWithOIDC`).
- **Prune scheduler has no usage feed:** `RunLeastPrivilegeAuditCycle` (`service.go:392`) passes `nil` for `usage` telemetry; `POST /api/v1/rbac/ebpf/enforce` is a policy evaluator, not a kernel eBPF hook.
