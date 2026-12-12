# Container Images — Production Handling & Go-Live Gates

## Production handling

### SLIs (targets are `cfg.*`)

| SLI | Target |
| --- | --- |
| Running digests with valid signature + provenance (all slots) | 100% |
| Build success rate (excluding test failures) | ≥ `cfg.build.success` |
| Commit → signed digest in dev p95 | ≤ `cfg.build.lead_time` |
| Pull errors from missing digests | 0 |
| Base images older than `cfg.base.max_age` | 0 |
| Registry storage per tenant vs budget | within `cfg.reg.budget` |

### Alerts

- **PAGE security:** push or sign by an unexpected identity; unattested running digest; key use outside pipeline; cross-tenant pull; repository in disallowed region.
- **PAGE platform:** pull errors for missing digests; retention guard skipped (stale inventory) twice in a row; promotion digest mismatch; registry outage.
- **TICKET:** stale bases; oversized images; storage growth above `cfg.reg.growth`; build failures by platform cause.

```text
RUNBOOK TREE — SUSPECTED MALICIOUS IMAGE
Trigger: unexpected pusher/signer, or provenance mismatch
├── Freeze promotions for affected service
├── Find all clusters running the digest (inventory)
├── Signature valid with our key?
│   ├── YES ──> treat as key/pipeline compromise (CF-M01/CF-M02): rotate key, audit pipeline
│   └── NO  ──> admission gap: which slot? fix rule immediately
├── Replace running pods with last known-good digest
└── Preserve image and logs as evidence (legal hold in keep set)
```

### Cadence and ownership

- **Daily:** keep set computation; inventory freshness; unattested-digest scan.
- **Weekly:** base mirror refresh and rebuild PRs; storage report per tenant.
- **Monthly:** retention dry-run review; signing key access review.
- **Quarterly:** key rotation drill; malicious-image tabletop.
- **Owners:** platform (builders, registry, retention), security (keys, admission, intake), tenants (Dockerfiles, size, releases).

## Roadmap and go-live gates

Signing and admission come before speed work; the template's P2P distribution phase is deferred until pull time is measured as a problem (D-IMG-P2P).

```text
CONTAINER IMAGES — ROADMAP TREE (exit gates, no dates)
│
├── PHASE 0 — TRUSTED BUILD [P0]
│   ├── Base mirror by digest; build standard checks; rootless ephemeral builders
│   ├── Separate build / sign / promote identities; KMS signing key
│   └── EXIT: unsigned, root, or secret-bearing image never reaches a release repository
│
├── PHASE 1 — VERIFY EVERYWHERE [P0]
│   ├── Admission on all Pod slots; digest-only prod manifests
│   ├── SBOM + provenance attestations; evidence retention
│   └── EXIT: unattested image in each slot denied in drill
│
├── PHASE 2 — PROMOTION & PLACEMENT [P0]
│   ├── Promotion by digest copy with equality check; release repositories per tenant
│   ├── DR copies for tier-critical; regions from B-1
│   └── EXIT: promoted digest identical in every target; cross-tenant pull denied
│
├── PHASE 3 — COST & RETENTION [P1]
│   ├── Keep set + cleanup policies (dry-run first); size gates; storage reports
│   └── EXIT: one month of cleanup with zero missing-digest pull errors
│
└── PHASE 4 — MULTI-ARCH & SPEED [P2, only if needed]
    ├── arm64 builds where node pools exist; pull-time measurement
    └── EXIT: P2P layer only if measured pull time breaches cfg.pull.p95
```

**Go-live gates**

- [ ] Q-M01 (public log), Q-M02 (registry) and Q-M07 (retention) answered in writing
- [ ] IMG-01 to IMG-15 enforced with detection
- [ ] Key rotation and malicious-image drills completed
- [ ] Retention dry-run reviewed with zero keep-set violations

## Sources checked

| Claim used in this doc | Source |
| --- | --- |
| Original Kaniko archived June 2025; Chainguard fork continues it | [The New Stack: Chainguard forks Kaniko](https://thenewstack.io/kaniko-lives-on-chainguard-forks-googles-dumped-tool/) |
| Old Kaniko images unmaintained; no major feature work planned in the fork | [Kaniko fork documentation](https://pkg.go.dev/github.com/chainguard-dev/kaniko@v1.25.23) |
| Cleanup policies: keep wins over delete; max 10 per repository; background runs take effect within about a day; per-repository daily deletion limit | [Artifact Registry: Cleanup policy overview](https://docs.cloud.google.com/artifact-registry/docs/repositories/cleanup-policy-overview) |
| Delete conditions use time since version creation in the repository; dry run available | [Artifact Registry: Configure cleanup policies](https://docs.cloud.google.com/artifact-registry/docs/repositories/cleanup-policy) |
| Keyless signing logs events in the public Rekor transparency log | [Sigstore: Cosign signing overview](https://docs.sigstore.dev/cosign/signing/overview/) |
| Cosign signs with Google Cloud / AWS KMS keys; tlog upload can be disabled | [Cosign sign reference](https://www.github.com/sigstore/cosign/blob/2acc28b29616f229a6ad13fc0ff150225a3215a0/doc/cosign_sign.md) |
| Binary Authorization checks only containers and ephemeralContainers at deploy time | Image Security doc (V-70) |

**Added with the Google-primary, REST and Terraform sections.**

| Claim used in this doc | Source |
| --- | --- |
| Repository attachments aren't subject to cleanup policies | [Artifact Registry: Cleanup policy overview](https://docs.cloud.google.com/artifact-registry/docs/repositories/cleanup-policy-overview.md.txt) |
| REST methods for repositories (get, patch, IAM), versions list/batchDelete, attachments list/delete | [Artifact Registry REST reference](https://docs.cloud.google.com/artifact-registry/docs/reference/rest?hl=he) |
| Repository fields: cleanupPolicies, dockerConfig.immutableTags, kmsKeyName, sizeBytes | [Artifact Registry: repositories resource](https://docs.cloud.google.com/artifact-registry/docs/reference/rest/v1/projects.locations.repositories) |
| KMS asymmetricSign endpoint, digest input, CRC32C integrity fields, useToSign permission | [Cloud KMS: asymmetricSign](https://docs.cloud.google.com/kms/docs/reference/rest/v1/projects.locations.keyRings.cryptoKeys.cryptoKeyVersions/asymmetricSign) |
