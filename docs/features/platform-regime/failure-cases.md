# Platform Regime: Failure Modes & Recovery Catalog

> Failure modes covering regime baseline enforcement, CMEK encryption requirements, bridge outages, and idempotent policy updates (`2026-12-07`).

---

| Failure ID | Failure Mode | Root Cause | Impact | Mitigation & Operator Recovery | Severity |
|---|---|---|---|---|---|
| **PR-01** | Workload blocked for missing CMEK encryption (`HasEncryptedSecrets` / `KMSKeyURI`) | Tenant regime specifies `KMSKeyCustodyMode = CMEK`, workload lacks encrypted secrets or KMS key URI | `EvaluateWorkloadCompliance` returns `false` with violation; workload provisioning aborted. | Supply regional Cloud KMS `kms_key_uri` and encrypt workload secrets before retrying deployment. | P1 |
| **PR-02** | Audit retention below tenant baseline | Workload requests `AuditRetentionDays < policy.AuditRetentionDays` (e.g., `< 365` days) | Compliance violation raised across `workload__regime.bridge.go`. | Increase workload audit log retention window to meet active tenant regime floor. | P2 |
| **PR-03** | Regime bridge unreachable / kill-switched | `PlatformRegimeModule.BridgeProvider` nil or bridge disabled / >2s DB latency | Workload admission fails closed (`503`) to prevent unverified workloads entering regulated clusters. | Verify DB connectivity for `platform_regime` and bridge wiring in `src/main.go`. | P1 |
| **PR-04** | Policy mutation missing `Idempotency-Key` or wrong `Content-Type` | Caller submits `POST /api/v1/regimes` without JSON header or idempotency key | Rejected at `ContractChain` (`415`) or `IdempotencyMiddleware` (`400`). | Pass `Content-Type: application/json` and unique `Idempotency-Key`. | P3 |
