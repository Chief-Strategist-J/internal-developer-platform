# Source Control & CI Integration — Failure Cases and Critical Edge Cases

| # | Case | Required behaviour |
|---|---|---|
| F1 | Provider token revoked or expired mid-deploy | 401/403 maps to CREDENTIAL_REJECTED; connection -> DEGRADED; no retry loop; deploy step fails with a clear error; owner alerted |
| F2 | Provider outage / timeout after request sent | Outcome unknown: look up branch/PR/run by idempotency key before any retry; never create a duplicate PR or pipeline |
| F3 | Provider rate limit (429 / secondary limit) | Honour Retry-After, bounded attempts in the adapter, then THROTTLED; client-side limiter prevents bursts |
| F4 | Target branch moved between read and commit | One rebase attempt, else STALE_BASE; never force push |
| F5 | Protected branch rejects the write | Fall back to PR/MR path only if policy allows; otherwise fail PROTECTED_BRANCH |
| F6 | Webhook with bad signature | 401, counted, nothing stored beyond a metric; no detail about which check failed |
| F7 | Webhook replay / duplicate delivery | Dedupe by delivery id; 200 idempotent; outside window -> reject |
| F8 | Webhook during secret rotation | Accept current and previous secret for the overlap window only |
| F9 | Webhook flood | Per-connection rate limit; body cap; inbox backpressure returns 503 with Retry-After |
| F10 | Base URL points at an internal address (SSRF) | Rejected at registration and again at call time (DNS rebinding check on resolved IP); redirects to other hosts refused |
| F11 | Repository renamed/moved/deleted upstream | Provider 404/301 detected; repository -> DEGRADED, not silently re-pointed; operator re-registers |
| F12 | Two deploys race on the same branch | Idempotency key + provider conditional update; loser re-reads and rebases once |
| F13 | Credential reference deleted in secrets-management | Next call fails SECRET_REFERENCE_UNRESOLVED; connection DEGRADED |
| F14 | Self-hosted provider with a private CA | Per-connection CA bundle reference; no global TLS verification bypass exists |
| F15 | CI run state webhook lost | Poll fallback at configured interval reconciles run state; terminal states immutable |
| F16 | Kill switch engaged | All outbound provider calls refused with a typed error; reads of stored records still work |
| F17 | Tenant deleted / connection revoked while runs in flight | In-flight runs marked CANCELLED where the provider allows; no new calls; audit event |
| F18 | Legacy static config conflicts with a registry connection | Registry wins; conflict logged once per start |
| F19 | Huge provider response | Size cap -> error, never unbounded memory |
| F20 | Clock skew on webhook timestamps | Window tolerance from config; skew beyond it rejected and counted |
