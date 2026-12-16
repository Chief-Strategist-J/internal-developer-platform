# Infrastructure as Code — API & REST Call Reference

## REST call reference (curl only)

No AWS or Google CLI is assumed. The AWS web-identity exchange is unsigned; every later AWS call is signed with curl's built-in SigV4 support (curl 7.75 or newer). Credentials always come from a curl config file, never the command line, so they never appear in process lists or logs. Service targets and endpoints marked \[verify\] should be checked against current AWS docs before use.

```bash
# 1. Google ID token for AWS (runner pod on GKE)
curl -sS --fail-with-body -H "Metadata-Flavor: Google" \
  "http://metadata.google.internal/computeMetadata/v1/instance/service-accounts/default/identity?audience=${AWS_AUDIENCE}&format=full"

# 2. AWS STS AssumeRoleWithWebIdentity — unsigned, token in POST body (not the URL)
curl -sS --fail-with-body -X POST "https://sts.${AWS_REGION}.amazonaws.com/" \
  -H "Content-Type: application/x-www-form-urlencoded" \
  --data-urlencode "Action=AssumeRoleWithWebIdentity" \
  --data-urlencode "Version=2011-06-15" \
  --data-urlencode "RoleArn=${AWS_ROLE_ARN}" \
  --data-urlencode "RoleSessionName=${RUN_ID}" \
  --data-urlencode "DurationSeconds=${AWS_SESSION_SECONDS}" \
  --data-urlencode "WebIdentityToken@${ID_TOKEN_FILE}"
# Response (XML): AccessKeyId, SecretAccessKey, SessionToken, Expiration → written to a 0600 curl config:
#   user = "AKID:SECRET"
#   header = "x-amz-security-token: TOKEN"

# 3. Verify who we are (signed)
curl -sS --fail-with-body -K "${AWS_CURL_CONFIG}" \
  --aws-sigv4 "aws:amz:${AWS_REGION}:sts" -X POST "https://sts.${AWS_REGION}.amazonaws.com/" \
  -H "Content-Type: application/x-www-form-urlencoded" \
  --data "Action=GetCallerIdentity&Version=2011-06-15"

# 4. State object exists and is versioned (signed HEAD)
curl -sS --fail-with-body -K "${AWS_CURL_CONFIG}" -I \
  --aws-sigv4 "aws:amz:${AWS_REGION}:s3" \
  "https://${STATE_BUCKET}.s3.${AWS_REGION}.amazonaws.com/${STATE_KEY}"

# 5. Cost for one account, last period (Cost Explorer, JSON target) [verify]
curl -sS --fail-with-body -K "${AWS_CURL_CONFIG}" \
  --aws-sigv4 "aws:amz:us-east-1:ce" -X POST "https://ce.us-east-1.amazonaws.com/" \
  -H "Content-Type: application/x-amz-json-1.1" \
  -H "X-Amz-Target: AWSInsightsIndexService.GetCostAndUsage" \
  -d @"${COST_QUERY_JSON}"

# 6. List prices for estimates (Price List Query API) [verify]
curl -sS --fail-with-body -K "${AWS_CURL_CONFIG}" \
  --aws-sigv4 "aws:amz:us-east-1:pricing" -X POST "https://api.pricing.us-east-1.amazonaws.com/" \
  -H "Content-Type: application/x-amz-json-1.1" \
  -H "X-Amz-Target: AWSPriceListService.GetProducts" \
  -d @"${PRICE_FILTER_JSON}"

# 7. Google list prices for estimates (Cloud Billing Catalog)
curl -sS --fail-with-body -H @"${GCP_AUTH_HEADER_FILE}" \
  "https://cloudbilling.googleapis.com/v1/services/${GCP_SERVICE_ID}/skus?currencyCode=${CURRENCY}"
```

```text
CURL RULES (both clouds)
├── Credentials only in 0600 config/header files; deleted when the run ends
├── Tokens in POST bodies, never URLs (URLs end up in proxy and access logs)
├── --fail-with-body; parse error codes; retry only throttling/5xx with backoff + jitter
├── AWS session ≤ cfg.aws.session_max; Google token ≤ 1 h; one credential set per run
└── Every call tagged with run ID (session name / request metadata) for audit correlation
```

## IaC API surface

Tenants call these endpoints; they never see Terraform, state, runners or cloud credentials. All mutations need an Idempotency-Key and return 202 with a run ID.

```text
IaC API
│
├── CATALOG
│   ├── GET  /v1/iac/modules                       ── modules, versions, input schemas, size classes per cloud
│   └── GET  /v1/iac/modules/{m}/versions/{v}/price ── indicative monthly cost per size class
│
├── REQUESTS & RUNS
│   ├── POST /v1/iac/requests:plan                 ── dry run: plan summary, policy result, cost delta
│   ├── POST /v1/iac/requests                      ── create/update resource; 202 + run ID
│   ├── GET  /v1/iac/runs/{run}                    ── state, plan summary, policy, cost, approvals, logs link
│   ├── POST /v1/iac/runs/{run}:approve            ── role by change class; bound to plan hash
│   ├── POST /v1/iac/runs/{run}:cancel             ── before apply only
│   └── GET  /v1/iac/runs/{run}/events             ── SSE progress stream
│
├── RESOURCES
│   ├── GET    /v1/iac/resources?tenant=&env=&cloud= ── inventory from ledger + state
│   ├── PATCH  /v1/iac/resources/{id}              ── change inputs (size class, schedule) → new run
│   └── DELETE /v1/iac/resources/{id}              ── retention decision required for data; destroy run
│
├── COST
│   ├── GET  /v1/iac/cost?tenant=&env=             ── actual vs estimate vs budget, per cloud
│   ├── GET  /v1/iac/savings?tenant=               ── open proposals (right-size, schedule, cleanup)
│   └── POST /v1/iac/savings/{id}:accept           ── becomes a normal run
│
├── DRIFT
│   ├── GET  /v1/iac/drift?stack=                  ── findings with writer and classification
│   └── POST /v1/iac/drift/{id}:resolve            ── codify | revert | import
│
└── ERRORS
    ├── 403 not owner / approval role missing · 409 stack busy (queued) · 422 inputs / region / policy
    ├── 402-style budget block is returned as 409 with reason COST_GATE and approval link
    └── 503 cloud API unavailable (retryable, run stays queued)
```
