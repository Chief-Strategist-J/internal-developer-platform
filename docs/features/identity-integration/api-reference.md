# Identity Integration — API & REST Call Reference

## REST call reference (curl only)

All identity operations are plain HTTPS; values in capitals come from the registry. The token chain itself is the same as in the Environment Management doc and is not repeated here.

```bash
# OIDC discovery for the configured issuer (cache; refresh on schedule)
curl -sS --fail-with-body "${ISSUER}/.well-known/openid-configuration"

# Signing keys (use jwks_uri from discovery; refresh at most every cfg.jwks.min_interval)
curl -sS --fail-with-body "${JWKS_URI}"

# Code exchange with PKCE (server-side; client auth per IdP registration)
curl -sS --fail-with-body -X POST "${TOKEN_ENDPOINT}" \
  -H "Content-Type: application/x-www-form-urlencoded" \
  --data-urlencode "grant_type=authorization_code" \
  --data-urlencode "code=${AUTH_CODE}" \
  --data-urlencode "redirect_uri=${REDIRECT_URI}" \
  --data-urlencode "code_verifier=${PKCE_VERIFIER}" \
  --data-urlencode "client_id=${CLIENT_ID}" \
  --config "${CLIENT_SECRET_CURL_CONFIG}"     # secret read from file, never argv

# Platform SA token with explicit short lifetime (≤ 1 h; no extension)
curl -sS --fail-with-body -X POST -H @"${AUTH_HEADER_FILE}" -H "Content-Type: application/json" \
  "https://iamcredentials.googleapis.com/v1/projects/-/serviceAccounts/${SA_EMAIL}:generateAccessToken" \
  -d "{\"scope\":[\"https://www.googleapis.com/auth/cloud-platform\"],\"lifetime\":\"${TOKEN_LIFETIME}\"}"

# Verify a federation provider still has its attribute condition (posture check)
curl -sS --fail-with-body -H @"${AUTH_HEADER_FILE}" \
  "https://iam.googleapis.com/v1/projects/${IDENTITY_PROJECT}/locations/global/workloadIdentityPools/${POOL}/providers/${PROVIDER}"

# Who can impersonate a service account (verify after each Terraform apply)
curl -sS --fail-with-body -X POST -H @"${AUTH_HEADER_FILE}" -H "Content-Type: application/json" \
  "https://iam.googleapis.com/v1/projects/${PROJECT_ID}/serviceAccounts/${SA_EMAIL}:getIamPolicy" \
  -d '{"options":{"requestedPolicyVersion":3}}'
```

```text
INBOUND ENDPOINTS THE PLATFORM EXPOSES (called by the IdP)
├── POST /scim/v2/Users · PATCH /scim/v2/Users/{id} · POST/PATCH /scim/v2/Groups
│   └── Authenticated SCIM client only; idempotent by resource version
├── POST /oidc/backchannel-logout          ── logout token, signed by issuer
└── POST /ssf/events                       ── Shared Signals push delivery (if used)
```

## Identity API surface

Mutations require an Idempotency-Key, a step-up-fresh session for anything privileged, and are audited with the acting person.

```text
IDENTITY API
│
├── ISSUERS (security role only)
│   ├── GET/POST/PATCH /v1/issuers          ── issuer URL, client ID ref, alg allowlist, MFA rules
│   └── Changes take effect for new sessions; existing sessions re-validated
│
├── USERS
│   ├── GET  /v1/users/{user_id}            ── (iss, sub), attributes, state, groups, roles
│   ├── POST /v1/users/{user_id}:approve    ── PENDING_APPROVAL → ACTIVE (tenant admin)
│   └── POST /v1/users/{user_id}:suspend    ── immediate revocation path
│
├── GROUP → ROLE MAPPINGS
│   ├── POST /v1/role-mappings              ── group_id, role, scope; requires security approval
│   ├── POST /v1/role-mappings/{id}:approve
│   └── DELETE /v1/role-mappings/{id}       ── triggers eviction for affected users
│
├── SESSIONS
│   ├── GET    /v1/sessions?user={id}       ── active sessions, auth time, acr
│   └── DELETE /v1/sessions/{sid}           ── revoke one session
│
├── CI TRUST
│   ├── POST /v1/ci-trust                   ── service, env, repository_id, refs/environment
│   ├── POST /v1/ci-trust/{id}:approve      ── service owner (+ security for prod)
│   └── DELETE /v1/ci-trust/{id}            ── removes grant via Terraform
│
├── TOKENS
│   └── POST /v1/token:exchange             ── user session → audience-restricted platform token
│
└── ERRORS
    ├── 400 bad signal / malformed · 401 invalid token · 403 not permitted / step-up needed
    ├── 409 conflict (mapping exists, session already revoked) · 422 validation
    └── 503 IdP unavailable (sign-in only; existing sessions unaffected)
```

## Endpoints

All 22 REST endpoints for `identity-integration` (matching `src/shared/constants/system.constants.go`):

- **Human Sign-in, Sessions & Revocation**
  - `GET /api/v1/identity/oidc/authorize`
  - `GET /api/v1/identity/oidc/callback`
  - `POST /api/v1/identity/sessions:refresh`
  - `POST /api/v1/identity/sessions:logout`
  - `POST /api/v1/identity/oidc/backchannel-logout`
  - `POST /api/v1/identity/ssf/events`
- **SCIM, Reconciliation & Role Mappings**
  - `GET|POST /api/v1/identity/scim/v2/Users`
  - `GET|PATCH|DELETE /api/v1/identity/scim/v2/Users/`
  - `GET|POST /api/v1/identity/scim/v2/Groups`
  - `GET|PATCH|DELETE /api/v1/identity/scim/v2/Groups/`
  - `POST /api/v1/identity/reconcile:trigger`
  - `GET|POST /api/v1/identity/group-mappings`
  - `POST /api/v1/identity/group-mappings:approve`
- **CI Federation, Workload/Agent Exchange & Break-Glass**
  - `GET|POST /api/v1/identity/providers`
  - `GET|POST /api/v1/identity/ci-trust`
  - `DELETE /api/v1/identity/ci-trust/`
  - `POST /api/v1/identity/tokens:exchange`
  - `POST /api/v1/identity/break-glass:activate`
- **Approvals, MFA Step-Up, WIF & Audit**
  - `POST /api/v1/identity/users:approve`
  - `POST /api/v1/identity/mfa:step-up`
  - `GET|POST /api/v1/identity/workload-identities`
  - `GET /api/v1/identity/audit-logs`
