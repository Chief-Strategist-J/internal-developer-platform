# Container Images — Invariants, Edge Cases & Failure Points

## Invariants

Fifteen invariants; IMG-01 to IMG-05 are the ones whose breach lets unreviewed code run or breaks running services.

| ID | Invariant | Enforce | Detect | Production handling |
| --- | --- | --- | --- | --- |
| IMG-01 | Every image in every Pod slot is signed by the env-class key and has valid provenance | Admission on all slots (BA + D-SLOT control) | Running digests without valid attestations | PAGE security; replace pod |
| IMG-02 | Production manifests reference digests only | Admission rejects tag-only; promotion writes digests | Tag references in prod manifests | Block merge |
| IMG-03 | Only the repository's CI identity pushes to release repositories | IAM per repository; no humans | Push by other principal (audit log) | PAGE security |
| IMG-04 | Build identity cannot sign; signing identity cannot push | Separate identities and KMS IAM | Signing by build identity | PAGE security |
| IMG-05 | Cleanup never deletes a digest in the keep set | Keep policies + retention job guard | Pull errors for missing digests | PAGE platform; restore from DR copy or rebuild |
| IMG-06 | Base images come only from the internal mirror, pinned by digest | Dockerfile check | FROM outside mirror | Block build |
| IMG-07 | Final images run as non-root with no setuid binaries | Build result check + Pod Security | Root user in config | Block build |
| IMG-08 | No secrets in any layer, ARG or ENV | Layer secret scan; secret mounts only | Scanner findings | Block; rotate secret |
| IMG-09 | Builds run rootless, unprivileged, ephemeral, with per-trust-level caches | Builder pod spec + admission | Privileged builder or shared cache | Block |
| IMG-10 | Promotion copies bytes; never rebuilds | Copy by digest + equality check | Digest mismatch after copy | HALT, PAGE |
| IMG-11 | Images stored only in allowed regions | Repository creation via IaC with region from B-1 | Repository in disallowed region | PAGE security |
| IMG-12 | Third-party images enter only through the mirror after review | Admission repository allowlist | Pulls from public registries | Deny |
| IMG-13 | Every released digest has SBOM + provenance retained per B-1 | Attestations required at promotion; evidence store | Released digest without SBOM | Block promotion |
| IMG-14 | Platforms in image match node pools that may run it | Build check vs D-IMG-ARCH; scheduling | exec format errors | TICKET owner |
| IMG-15 | Every build and promotion is attributable (commit, identity, approver) | Ledger + audit sink | Gaps | TICKET platform |

### Invariants — added with Google-primary, AWS mirror and cost scope

| ID | Invariant | Enforce | Detect | Production handling |
| --- | --- | --- | --- | --- |
| IMG-16 | Artifact Registry is the only place images are built, signed and scanned; AWS holds copies only | No build/sign identities in AWS | ECR push by any identity except promote role | PAGE security |
| IMG-17 | ECR copies are byte-identical to Artifact Registry digests | Equality check after copy | Digest mismatch | HALT, PAGE |
| IMG-18 | Evidence for released digests (SBOM, provenance, signatures) outlives the image layers | Attachment retention job + evidence bucket | Released digest without evidence | PAGE platform |
| IMG-19 | No release image ships a denylisted or unresolved licence | Licence gate | Licence findings in release repos | Block promotion |
| IMG-20 | Repositories, cleanup policies, IAM and keys change only through Terraform | Generated stacks; no console write roles | Audit-log writes by non-Terraform identities | Revert via apply |
| IMG-21 | Build cost stays inside tenant build budget | Minutes/concurrency quotas | Budget overrun | TICKET budget role |

### Edge cases — added

| # | Edge case | Handling |
| --- | --- | --- |
| EC-M16 | AWS workload pulls from Artifact Registry directly (no mirror) | Blocked by repository IAM; mirror required (egress cost on every pull) |
| EC-M17 | ECR lifecycle rule deletes a digest still running in AWS | Same keep set feeds ECR lifecycle rules; AWS inventory included |
| EC-M18 | Attachment deleted before evidence copied | Copy-then-delete order; evidence bucket locked |
| EC-M19 | Licence of a transitive dependency changes in a new version | Gate runs on every build; exception needs legal role |
| EC-M20 | GPU base update invalidates many large images at once | Staged rebuild per service class; storage headroom check first |
| EC-M21 | KMS sign response checksum mismatch | Discard and retry a few times; then fail the run (never accept unverified signatures) |

### Invariant enforcement trees

```text
IMG-01 — EVERY SLOT SIGNED AND PROVENANCED
Trigger: Pod admission
├── Enumerate images in containers, initContainers, ephemeralContainers, image volumes
├── For each: digest? signature valid? provenance builder + repo ID allowlisted? verifier attestation?
│   └── any NO ──> deny with slot name and reason
└── Continuous: inventory job re-checks running digests daily (keys rotate, attestations revoked)
```

```text
IMG-03 / IMG-04 — SEPARATION OF BUILD, SIGN, PUSH
├── build identity:  push to <tenant>-dev only; no KMS sign permission
├── sign identity:   KMS sign on env-class key only; no push
├── promote identity: copy dev → release; requires valid signature + attestations first
└── Check: any identity holding two of these roles? ──> IAM scan alert (PAGE security)
```

```text
IMG-05 — CLEANUP NEVER BREAKS RUNNING WORKLOADS
Trigger: daily retention job (before registry cleanup window)
├── Build keep set: running digests (all clusters) ∪ Git-referenced ∪ rollback window ∪ holds
├── Inventory fresh (≤ cfg.inv.max_age) and complete for every cluster?
│   ├── NO  ──> skip deletion this cycle; alert (never delete on partial data)
│   └── YES ──> mark keep set in repositories (keep policy)
├── Registry cleanup runs (delete policies respect keep)
└── After run: any running digest missing? ──> PAGE; restore from DR copy or rebuild + re-sign
```

```text
IMG-10 — PROMOTION COPIES, NEVER REBUILDS
Trigger: promotion
├── Copy index + manifests + blobs + attestations by digest
├── Compare digests source vs target (index and every platform manifest)
│   ├── equal ──> continue
│   └── differ ──> delete target copy; HALT; PAGE (corruption or tampering)
└── Git updated only after equality confirmed
```

## Critical edge cases

Fifteen cases, then trees for the four that most often cause outages or security gaps.

| # | Edge case | Handling |
| --- | --- | --- |
| EC-M01 | Single-arch image scheduled to a node of another architecture | Build check against D-IMG-ARCH; node affinity from image platforms |
| EC-M02 | Multi-arch index signed but one platform manifest not | Sign recursively; admission checks the platform digest actually pulled |
| EC-M03 | Base image digest in mirror gets a CVE fix upstream | Mirror refresh job; rebuild bot opens PRs for dependents |
| EC-M04 | Cleanup deletes a digest a node still needs to pull | Keep set (IMG-05); restore from DR copy |
| EC-M05 | Signing key rotated; old releases signed with old key | Overlap window; re-sign kept digests before old key disabled |
| EC-M06 | Registry regional outage during scale-up | Nodes with cached image continue; new nodes fail; DR copy region for tier-critical |
| EC-M07 | Build cache poisoned by a PR build | Caches per trust level; PR builds never write prod cache |
| EC-M08 | Secret printed in build log | Log redaction; logs short-retained; secret rotated |
| EC-M09 | Image too large (debug tools left in) | Size gate; final-stage check |
| EC-M10 | Third-party operator image updates its tag upstream | Mirror by digest only; updates go through intake review |
| EC-M11 | Promotion copy interrupted half-way | Retry by digest; Git updated only after equality |
| EC-M12 | Same source commit built twice gives different digests | Provenance records both; only the tested digest is promoted |
| EC-M13 | Tenant tries to run another tenant's image | Cross-tenant pull denied by repository IAM + admission |
| EC-M14 | Rollback needs a digest older than retention | Rollback window in keep set; beyond it, rebuild from tagged commit |
| EC-M15 | Registry storage bill jumps | Per-repository storage alert; dev retention and size gate reviewed |

```text
EC-M02 — PARTIALLY SIGNED MULTI-ARCH IMAGE
Trigger: admission sees index digest
├── Resolve platform manifest for the node architecture
├── Signature + attestations present for THAT platform digest?
│   ├── YES ──> continue checks
│   └── NO  ──> deny; signing pipeline must sign recursively
└── Build pipeline test: every platform digest signed before push completes
```

```text
EC-M04 — RUNNING DIGEST DELETED
Trigger: ImagePullBackOff "manifest unknown" on new nodes
├── Confirm digest missing from release repository
├── DR-region copy exists? ── YES ──> copy back by digest; verify equality
├── NO ──> rebuild from provenance commit ──> new digest ──> promote + roll out
└── Post-incident: why keep set missed it (inventory gap? policy change?)
```

```text
EC-M05 — SIGNING KEY ROTATION
Trigger: scheduled rotation or compromise
├── Create new key version; admission accepts old + new for cfg.sign.overlap
├── Re-sign every digest in keep set with new key
├── Verify: all running digests have new-key signatures
└── Disable old key version; compromise case also hunts digests signed only by old key
```

```text
EC-M06 — REGISTRY UNAVAILABLE DURING SCALE-UP
Trigger: pulls failing in region
├── Existing pods unaffected; nodes with cached layers can start replicas
├── Tier-critical: nodes in DR region pull from DR copy (if DR active)
├── Pause deployments that need new digests
└── Never switch to a public or remote repository as fallback
```

## Critical failure points

Ten failures, ordered by blast radius.

| # | Failure | Impact | Handling | Detection |
| --- | --- | --- | --- | --- |
| CF-M01 | Signing key compromised | Attacker can produce "trusted" images | KMS-only key, separate signing identity, rotation runbook | Key-use audit outside pipeline |
| CF-M02 | Build pipeline compromised | Malicious code in signed images | Provenance pins source repo ID; build ≠ sign identity; source signed commits | Provenance mismatch, unusual build sources |
| CF-M03 | Retention deletes running digests | Pods can't start on new nodes | Keep set + guard (IMG-05) | Pull errors |
| CF-M04 | Admission gap in some Pod slot | Unsigned code runs | All-slot checks (IMG-01) | Inventory finds unattested digests |
| CF-M05 | Registry region outage | Scale-up and deploys blocked | DR copies for tier-critical | Pull error rate |
| CF-M06 | Base mirror stale | Known CVEs ship in new builds | Mirror refresh SLA; rebuild bot | Base age metric |
| CF-M07 | Cross-tenant image access | Code / data exposure | Repository IAM + admission | Pulls across tenants |
| CF-M08 | Images in disallowed region | Compliance breach | IaC-created repositories only | Repository location audit |
| CF-M09 | Storage growth unchecked | Cost overrun | Dev retention, size gate, alerts | Storage trend per repository |
| CF-M10 | Builder runs privileged | Node compromise path | Rootless builder; admission blocks privileged | Privileged pod alert |
