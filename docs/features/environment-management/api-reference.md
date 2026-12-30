# Environment Management — API & REST Call Reference

## Environment API surface

Everything goes through these endpoints. All mutating calls require an Idempotency-Key, carry the end user's audience-restricted token, return 202 with an operation for long work, and are audited.

```text
ENVIRONMENT API
│
├── REGISTRY (platform + security roles only)
│   ├── GET/POST/PATCH /v1/env-classes            ── folders, regions, perimeter, approvers, ttl_max
│   ├── GET/POST/PATCH /v1/env-types              ── promotion_from, gates
│   └── Every change: reviewed, versioned, effective-from; never edits running envs silently
│
├── ENVIRONMENTS
│   ├── POST   /v1/environments:plan              ── dry run: projects, regions, identities, cost band
│   ├── POST   /v1/environments                   ── mode=create|adopt; 202 + operation
│   ├── GET    /v1/environments/{env_uid}         ── state, projects, regions, flows, reap_at
│   ├── PATCH  /v1/environments/{env_uid}         ── add region, change approvers (validated)
│   ├── GET    /v1/environments/{env_uid}/audit   ── adoption findings, posture result
│   └── POST   /v1/environments/{env_uid}:retire  ── ordered teardown; retention required
│
├── EPHEMERAL
│   ├── POST   /v1/previews                       ── key (tenant, app, pr_ref); TTL clamped
│   ├── POST   /v1/previews/{id}:extend           ── ≤ class.ttl_max from creation
│   └── DELETE /v1/previews/{id}                  ── teardown (DNS first)
│
├── CROSS-ENVIRONMENT FLOWS
│   ├── POST   /v1/flows                          ── source, target, kind, services, methods, identities, expiry
│   ├── POST   /v1/flows/{id}:approve             ── target owner + security
│   ├── POST   /v1/flows/{id}:revoke              ── removes all rendered controls together
│   └── GET    /v1/flows?env={env_uid}            ── active flows per env
│
├── PROMOTION
│   ├── POST   /v1/environments/{target}/promotions   ── digest + source env
│   ├── POST   /v1/promotions/{id}:approve            ── approver ≠ requester; bound to plan hash
│   └── GET    /v1/promotions/{id}                    ── gates, approvals, rollout status
│
├── ACCESS
│   ├── POST   /v1/environments/{env_uid}/access-requests  ── creates PAM grant request
│   └── GET    /v1/environments/{env_uid}/access         ── current grants, expiry
│
└── ERRORS
    ├── 400 malformed · 401/403 authz · 404 unknown env/class · 409 conflict/quota/in-flight
    ├── 422 validation (region not allowed, flow kind forbidden, TTL beyond max)
    └── 429 rate limit with Retry-After · 503 downstream unavailable (retryable)
```

> **Additional routes wired in `environment-management.router.go` (not shown in the tree above):**
> - `POST /api/v1/projects:initialize`, `GET /api/v1/projects`
> - `POST /v1/environments/bootstrap:gcp`, `POST /v1/environments/{env_uid}:re-audit`, `GET /v1/environments/{env_uid}:download-config`, `GET /v1/flows/{id}`
> - `GET/PUT /v1/preview-edge-settings` (platform admin: `ResourceAll`/`ActionAll`)
> - `GET/PUT /api/v1/apps/{appId}/environments/{environment}/variables`
> - `DELETE /api/v1/apps/{appId}/environments/{environment}/variables/{key}`
> - `POST /api/v1/apps/{appId}/environments/{environment}/variables/rotate`
> - `GET/PATCH /api/v1/apps/{appId}/environments/{environment}/config`

## REST call reference (curl only)

No CLI is installed or assumed anywhere; every call below is plain HTTPS. Variables in capitals are resolved from the registry at runtime — none are typed by hand. Write calls on Terraform-owned resources appear only in the break-glass block, because using them in normal operation would create a second writer.

```text
TOKEN CHAIN — NO KEYS, NO CLI
│
├── 1. Runtime identity token
│   ├── On GKE: metadata server (Workload Identity Federation for GKE)
│   └── In CI:   CI provider's OIDC token
├── 2. If not already a Google token: STS exchange → federated token
├── 3. Impersonate the function service account (sa-*) → short-lived access token
│   └── Caller needs Service Account Token Creator on that sa-* only
└── 4. Call the API with that token; token never written to disk or logs
```

```bash
# 1a. GKE workload: token from metadata server
curl -sS --fail-with-body -H "Metadata-Flavor: Google" \
  "http://metadata.google.internal/computeMetadata/v1/instance/service-accounts/default/token"

# 2. CI: exchange the CI OIDC token for a federated token (no keys)
curl -sS --fail-with-body -X POST "https://sts.googleapis.com/v1/token" \
  -H "Content-Type: application/json" \
  -d @- <<EOF
{
  "audience": "//iam.googleapis.com/projects/${PLATFORM_PROJECT_NUMBER}/locations/global/workloadIdentityPools/${WIF_POOL}/providers/${WIF_PROVIDER}",
  "grantType": "urn:ietf:params:oauth:grant-type:token-exchange",
  "requestedTokenType": "urn:ietf:params:oauth:token-type:access_token",
  "scope": "https://www.googleapis.com/auth/cloud-platform",
  "subjectTokenType": "urn:ietf:params:oauth:token-type:jwt",
  "subjectToken": "${CI_OIDC_TOKEN}"
}
EOF

# 3. Impersonate the function service account (short lifetime)
curl -sS --fail-with-body -X POST \
  "https://iamcredentials.googleapis.com/v1/projects/-/serviceAccounts/${SA_EMAIL}:generateAccessToken" \
  -H @"${AUTH_HEADER_FILE}" -H "Content-Type: application/json" \
  -d "{\"scope\":[\"https://www.googleapis.com/auth/cloud-platform\"],\"lifetime\":\"${TOKEN_LIFETIME}\"}"
```

```bash
# READ / VERIFY — used in normal operation

# Project state
curl -sS --fail-with-body -H @"${AUTH_HEADER_FILE}" \
  "https://cloudresourcemanager.googleapis.com/v3/projects/${PROJECT_ID}"

# Long-running operation status (create, move, etc.)
curl -sS --fail-with-body -H @"${AUTH_HEADER_FILE}" \
  "https://cloudresourcemanager.googleapis.com/v3/${OPERATION_NAME}"

# Billing link
curl -sS --fail-with-body -H @"${AUTH_HEADER_FILE}" \
  "https://cloudbilling.googleapis.com/v1/projects/${PROJECT_ID}/billingInfo"

# Enabled services (project number, not ID)
curl -sS --fail-with-body -H @"${AUTH_HEADER_FILE}" \
  "https://serviceusage.googleapis.com/v1/projects/${PROJECT_NUMBER}/services?filter=state:ENABLED"

# IAM policy (version 3 to see conditions)
curl -sS --fail-with-body -X POST -H @"${AUTH_HEADER_FILE}" -H "Content-Type: application/json" \
  "https://cloudresourcemanager.googleapis.com/v3/projects/${PROJECT_ID}:getIamPolicy" \
  -d '{"options":{"requestedPolicyVersion":3}}'

# Effective org policy for one constraint
curl -sS --fail-with-body -H @"${AUTH_HEADER_FILE}" \
  "https://orgpolicy.googleapis.com/v2/projects/${PROJECT_ID}/policies/${CONSTRAINT}:getEffectivePolicy"

# Perimeter membership
curl -sS --fail-with-body -H @"${AUTH_HEADER_FILE}" \
  "https://accesscontextmanager.googleapis.com/v1/accessPolicies/${ACCESS_POLICY}/servicePerimeters/${PERIMETER}"
```

```text
CONTROL PATH — HOW THE API CHANGES INFRASTRUCTURE (curl to Git host + CI, not to Google)
├── Commit generated Terraform JSON to branch    ── Git host REST API (depends on D-SCM)
├── Open PR with plan request                    ── Git host REST API
├── Trigger plan / apply pipeline                ── CI REST API (depends on D-CI)
└── Read plan/apply result + Terraform outputs  ── CI REST API → then READ/VERIFY calls above
```

```bash
# BREAK-GLASS WRITE CALLS — only with an incident ID and two-person approval.
# Each must be followed by a Terraform change that makes Git match, or the next apply reverts it.

# Create project under a folder (no billing attached by this call)
curl -sS --fail-with-body -X POST -H @"${AUTH_HEADER_FILE}" -H "Content-Type: application/json" \
  "https://cloudresourcemanager.googleapis.com/v3/projects" \
  -d "{\"projectId\":\"${PROJECT_ID}\",\"parent\":\"folders/${FOLDER_ID}\",\"displayName\":\"${DISPLAY_NAME}\"}"

# Link billing
curl -sS --fail-with-body -X PUT -H @"${AUTH_HEADER_FILE}" -H "Content-Type: application/json" \
  "https://cloudbilling.googleapis.com/v1/projects/${PROJECT_ID}/billingInfo" \
  -d "{\"billingAccountName\":\"billingAccounts/${BILLING_ACCOUNT_ID}\"}"

# Enable services (atomic; 2 to 20 per call)
curl -sS --fail-with-body -X POST -H @"${AUTH_HEADER_FILE}" -H "Content-Type: application/json" \
  "https://serviceusage.googleapis.com/v1/projects/${PROJECT_NUMBER}/services:batchEnable" \
  -d "{\"serviceIds\":${SERVICE_IDS_JSON}}"

# IAM change: read-modify-write with etag (409 on conflict → re-read, re-apply, retry)
#   1) getIamPolicy (above)  2) add binding in memory, keep etag  3) setIamPolicy:
curl -sS --fail-with-body -X POST -H @"${AUTH_HEADER_FILE}" -H "Content-Type: application/json" \
  "https://cloudresourcemanager.googleapis.com/v3/projects/${PROJECT_ID}:setIamPolicy" \
  -d @"${MODIFIED_POLICY_FILE}"
```

```text
CURL RULES (all calls)
├── Tokens only in a header file with 0600 permissions or stdin; never in argv, URLs or logs
├── --fail-with-body; parse error JSON; classify retryable (429, 503, ABORTED) vs fatal (400, 403, 404)
├── Honor Retry-After; exponential backoff with jitter; bounded attempts cfg.rest.max_attempts
├── Long-running operations: store operation name in ledger before polling
├── IAM writes: always read-modify-write with etag; never overwrite a policy blind
├── Every call tagged with request ID in the ledger and audit sink
└── Token lifetime ≤ cfg.token.lifetime; re-impersonate per job, never cache across jobs
```
