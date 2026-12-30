# RBAC Failure Modes & Recovery Strategies

| Failure Mode | Root Cause | Impact | Automated Recovery / Mitigation | Severity |
| :--- | :--- | :--- | :--- | :--- |
| **Token Expired** | Client request carries timestamp past `exp` claim. | HTTP 401 Unauthorized returned to client. | Client refreshes token with IdP / OAuth refresh flow. | P3 |
| **Tampered / Invalid Signature** | JWT signature fails cryptographic HMAC/RSA validation. | HTTP 401 Unauthorized. Security event logged. | Immediately reject. Record suspicious incident in audit trail. | P1 |
| **Revoked Session / Blacklisted Subject** | Admin invoked emergency session kill; key found in Redis revocation store. | HTTP 401 Unauthorized on subsequent calls. | Client forced to re-authenticate against IdP. | P1 |
| **Redis Revocation Store Offline** | `idp-cache-1` unreachable / network partition. | Revocation checks fail. | Fail-closed posture: **Always rejects with HTTP `401 Unauthorized`** (`role-based-access-control.service.go:325-327, 459-463, 1091-1093`); there is no local in-memory blacklist fallback. | P1 |
| **Cross-Tenant Access Violation** | User authenticated in `tenant-alpha` attempts to read/write in `tenant-bravo`. | HTTP 403 Forbidden. Access blocked at domain boundary. | Hard stop by domain authorization rules; emit security audit event with caller identity. | P1 |
| **Insufficient Action Permission** | Role possesses `read` but attempts `write` or `delete`. | HTTP 403 Forbidden. | Inform client of missing required action claim. | P2 |
| **Privilege Escalation Attempt** | Non-admin caller passes simulated `admin` role without signed claims from trusted issuer. | Cryptographic verification fails -> HTTP 401. | Cryptographic signature protects claims integrity. | P0 |
| **Role Deletion While Bindings Exist (`DC-18`)** | Operator deletes a row in `rbac_roles` referenced by `rbac_user_bindings` or `rbac_role_hierarchy`. | PostgreSQL `ON DELETE RESTRICT` (`20261207132100` / `20261207132200`) blocks silent cascading wipe. | De-assign or migrate user role bindings and hierarchy edges cleanly before retiring a role. | P2 |
| **PostgreSQL Idempotency Store Unavailable** | `PostgresIdempotencyStore` DB pool unreachable during unsafe `POST`/`PATCH`/`DELETE` write (`#128`). | Fail-closed middleware returns HTTP `503` instead of downgrading to process-local RAM. | Restore Postgres connectivity / check lease reaper on `platform.idempotency_records`. | P1 |
| **Non-JSON / Invalid `Content-Type` Write (`415`)** | Caller sends mutating body without `application/json`. | `api_contract` middleware rejects pre-handler with HTTP `415 Unsupported Media Type`. | Caller sets `Content-Type: application/json` and valid `Idempotency-Key`. | P3 |
