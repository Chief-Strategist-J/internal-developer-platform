# Identity Integration: Failure Modes & Recovery Catalog

> Failure modes covering OIDC callback state replay, JWKS refresh failures, redirect SSRF blocks, SCIM/SSF mutations, and cross-feature bridge outages (`2026-12-07`).

---

| Failure ID | Failure Mode | Root Cause | Impact | Mitigation & Operator Recovery | Severity |
|---|---|---|---|---|---|
| **ID-01** | Replayed or expired OIDC `state` nonce | Callback resubmitted twice or delayed past state TTL | `consumeCallbackState` rejects callback deterministically (`401` / `400`). | Restart `/oidc/authorize` flow from client to obtain fresh `state` + PKCE challenge. | P2 |
| **ID-02** | JWKS rotation mismatch or IdP timeout | External IdP rotates signing `kid` or HTTP adapter hits `resilience.NewHTTPClient` timeout/redirect block | `refreshJWKSKeys` / `verifyRawIDToken` fails closed (`401`/`503`). | Verify external IdP JWKS endpoint returns direct `200` (no 3xx cross-host redirects) and check outbound firewall rules. | P1 |
| **ID-03** | Unverified SSF / Backchannel Logout token | Security Event Token (`SET`) or logout JWT fails issuer/signature check | `HandleOIDCBackchannelLogout` / `HandleSSFEvents` rejects payload without altering active sessions. | Confirm configured issuer JWKS URI and clock skew tolerance match external IdP. | P1 |
| **ID-04** | Cross-feature identity bridge disabled or timed out | `IdentityBridgeProvider` circuit/kill switch engaged or DB stalled | Deployment/workload identity checks fail closed (`503`/`403`) blocking unsafe deploys. | Restore Postgres availability and clear bridge kill switch before retrying deployment. | P1 |
