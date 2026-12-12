# Container Images — API & REST Call Reference

## REST call reference (curl only)

All calls are plain HTTPS with a short-lived impersonated token (token chain in the Environment Management doc). Two APIs are involved: the Artifact Registry management API for repositories, versions and attachments, and the OCI registry API on the regional `pkg.dev` host for manifests and blobs.

```bash
# Repository config (immutable tags, cleanup policies, size for cost reports)
curl -sS --fail-with-body -H @"${AUTH_HEADER_FILE}" \
  "https://artifactregistry.googleapis.com/v1/projects/${PROJECT}/locations/${REGION}/repositories/${REPO}"

# List versions of one image (package) — input to keep-set and retention jobs
curl -sS --fail-with-body -H @"${AUTH_HEADER_FILE}" \
  "https://artifactregistry.googleapis.com/v1/projects/${PROJECT}/locations/${REGION}/repositories/${REPO}/packages/${PACKAGE}/versions?pageSize=${PAGE_SIZE}"

# List attachments (SBOMs, signatures, provenance) for attachment retention
curl -sS --fail-with-body -H @"${AUTH_HEADER_FILE}" \
  "https://artifactregistry.googleapis.com/v1/projects/${PROJECT}/locations/${REGION}/repositories/${REPO}/attachments"

# Who can read/write a repository (verify after Terraform apply)
curl -sS --fail-with-body -H @"${AUTH_HEADER_FILE}" \
  "https://artifactregistry.googleapis.com/v1/projects/${PROJECT}/locations/${REGION}/repositories/${REPO}:getIamPolicy"

# OCI: does a manifest exist by digest? (HEAD; token as bearer)
curl -sS --fail-with-body -I -H @"${AUTH_HEADER_FILE}" \
  -H "Accept: application/vnd.oci.image.index.v1+json, application/vnd.oci.image.manifest.v1+json" \
  "https://${REGION}-docker.pkg.dev/v2/${PROJECT}/${REPO}/${IMAGE}/manifests/${DIGEST}"

# Sign a digest with the KMS key (sa-image-sign only); body digest is base64 of the payload hash
curl -sS --fail-with-body -X POST -H @"${AUTH_HEADER_FILE}" -H "Content-Type: application/json" \
  "https://cloudkms.googleapis.com/v1/${KEY_VERSION_NAME}:asymmetricSign" \
  -d "{\"digest\":{\"sha256\":\"${PAYLOAD_SHA256_B64}\"},\"digestCrc32c\":\"${PAYLOAD_DIGEST_CRC32C}\"}"

# Public key for verifiers (export once; admission verifies offline)
curl -sS --fail-with-body -H @"${AUTH_HEADER_FILE}" \
  "https://cloudkms.googleapis.com/v1/${KEY_VERSION_NAME}/publicKey"
```

```text
CURL RULES
├── Token in a 0600 header file; never in URLs or argv
├── Every manifest reference by digest; never by tag in production paths
├── KMS sign responses: check signatureCrc32c and verifiedDigestCrc32c; retry a few times on mismatch
├── Copy across regions = GET blobs/manifests from source, PUT to target, compare digests
└── AWS mirror calls are SigV4-signed with curl (IaC doc pattern)
```

## Images API surface

Tenants and other platform APIs call these; nobody calls the registry or KMS directly. Mutations require an Idempotency-Key and return 202 with an operation ID.

```text
IMAGES API
│
├── BUILDS
│   ├── POST /v1/images/builds                      ── {tenant, service, repo_id, commit, platforms?}
│   ├── GET  /v1/images/builds/{id}                 ── status, checks, digest(s), logs link (redacted)
│   └── GET  /v1/images/builds/{id}/events          ── SSE progress
│
├── DIGESTS
│   ├── GET  /v1/images/digests/{digest}            ── provenance, SBOM, licences, scan, signatures, where copied
│   └── GET  /v1/images/digests/{digest}/running    ── clusters and Pods using it
│
├── PROMOTION
│   ├── POST /v1/images/promotions                  ── {digest, source_env, target_env}; copies + Git update
│   └── GET  /v1/images/promotions/{id}             ── copy status per region / cloud, equality result
│
├── INTAKE (third-party)
│   ├── POST /v1/images/intake                      ── {source_ref, digest, justification}; security approval
│   └── POST /v1/images/intake/{id}:approve
│
├── RETENTION
│   ├── GET  /v1/images/keep-set?tenant=            ── current keep set with reasons
│   ├── GET  /v1/images/retention/dry-run?repo=     ── what would be deleted next cycle
│   └── POST /v1/images/holds                       ── legal / incident hold on a digest
│
├── COST
│   └── GET  /v1/images/cost?tenant=                ── storage per repository, build minutes, transfer
│
└── ERRORS
    ├── 403 not owner / approval role · 409 build quota or promotion in flight
    └── 422 check failed (names the rule: base, user, secret, licence, size, platform, signature)
```
