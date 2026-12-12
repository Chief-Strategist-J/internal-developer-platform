# Container Images — Build, Sign, Verify, Retain (Government, Cost-First)

Dec 8, 2026 · @Chief

## Doubts I need answered

Twelve doubts. Q-M01 to Q-M04 decide whether signing metadata may be public and which registries exist; the rest change defaults.

| # | Doubt | Why it matters | Provisional default used here |
| --- | --- | --- | --- |
| Q-M01 | May image names, digests and signer identities be written to a **public** transparency log? | Keyless Cosign signing records them publicly and permanently; image names can reveal projects and tenants | No. Sign with keys in our KMS only (no public log entries) |
| Q-M02 | Which registry is approved: Artifact Registry only, or also Harbor / ECR? | Each registry is another trust anchor, another replication path and another bill | Artifact Registry only, regional repositories, one per tenant class |
| Q-M03 | Are base images from public catalogs (e.g. Chainguard, Docker Official) allowed under the regime? | Licence, provenance and vendor-support rules differ | Only mirrored, digest-pinned bases that passed our own verification |
| Q-M04 | Is a vendor-hardened base catalog budgeted, or do we build our own minimal bases? | Hardened catalogs cut CVE noise and patch time; building ours costs engineer time | Decided by D-BASE (pending); design works for either |
| Q-M05 | Must images run on both amd64 and arm64? | Multi-arch doubles build time and storage per image | amd64 by default; arm64 only where a node pool exists for it |
| Q-M06 | Are container images classified as sensitive? | Images can embed tenant code, config and build-time details | Treated as internal-restricted; cross-tenant pull denied |
| Q-M07 | Retention: how long must released images and build records be kept? | Drives storage cost and rollback ability | Released digests kept for the rollback window plus the regime's period (B-1) |
| Q-M08 | Which regions may hold images? | Residency and cross-region egress cost | Regions from B-1 only; no image stored outside |
| Q-M09 | Are third-party images (operators, sidecars) used by tenants? | Each one is code we did not build | Mirrored by digest after review; no direct pulls from the internet |
| Q-M10 | Who may push to a production repository? | Push access is the strongest attack path | Only the CI identity for that repository; no humans |
| Q-M11 | Is a P2P image distribution layer wanted for scale? | It adds a component and cost; only worth it if pull time is measured as a problem | No; measure pull time first |
| Q-M12 | Are build logs and build caches retained, and who may read them? | Logs can contain secrets printed by mistake | Logs redacted and kept short; caches never shared across trust levels |

## Pending selections

Ten choices. D-IMG-SIGN and D-IMG-PUB decide whether anything becomes public; D-IMG-BUILD is now a real decision because the reference tool is archived.

| ID | Decision | Options | Provisional default | Decider |
| --- | --- | --- | --- | --- |
| D-IMG-SIGN | Signing keys | Keyless Sigstore (public log) · KMS-backed Cosign keys · Cloud Build signed provenance only | KMS-backed keys held by the build identity; no public log | Escalate (Q-M01) |
| D-IMG-BUILD | Build tool | Kaniko (archived June 2025) · Chainguard Kaniko fork · BuildKit (rootless) · Buildah | BuildKit rootless on ephemeral pods; no privileged builds | Core developer |
| D-IMG-BASE | Base image source | Vendor-hardened catalog · own minimal builds | Own minimal builds for phase 1; revisit after one quarter of CVE-noise data | Core developer + budget |
| D-IMG-REG | Registry | Artifact Registry · Harbor · ECR | Artifact Registry regional repositories | Core developer (after Q-M02) |
| D-IMG-REPL | What gets replicated and where | Everything · released digests only · on demand | Released digests only, copied by digest to the regions that run them | Core developer |
| D-IMG-RET | Retention periods | Per data class | Released: rollback window + regime period; untagged build records: short | Escalate (Q-M07) |
| D-IMG-ARCH | Architectures | amd64 only · amd64 + arm64 | amd64; arm64 added per node pool | Core developer (after Q-M05) |
| D-IMG-P2P | Image distribution accelerator | None · P2P layer | None until pull-time data shows a need | Core developer |
| D-IMG-THIRD | Third-party image intake | Direct pulls · mirror by digest after review | Mirror by digest after review | Core developer + security |
| D-IMG-ADMIT | Verification engine at admission | Binary Authorization attestors (per ENG and D-VERIFY) · Kyverno verifyImages | Same engine as the rest of the policy tree | Core developer |

**Decided since first draft.**

| ID | Decision | Effect |
| --- | --- | --- |
| Q-M02 / D-IMG-REG | Google Cloud is primary: Artifact Registry is the registry of record (your decision) | Every image is built, signed, scanned and retained in Artifact Registry first |
| D-IMG-AWS | AWS workloads (if any) get ECR mirrors of released digests only | Copied by digest from Artifact Registry with signatures and attestations; never built or signed in AWS; same keep-set rules |
| D-IMG-ATTACH | Attachments (SBOM, signatures, provenance) get their own retention job | Artifact Registry cleanup policies don't apply to attachments |

## Business tree

The container image feature turns tenant source code into images that are small, signed, traceable to their source, stored only where allowed, and kept only as long as they are useful — so production runs exactly what was reviewed, at the lowest storage and transfer cost.

```text
CONTAINER IMAGES — BUSINESS TREE
│
├── 1. PURPOSE & VALUE
│   ├── Every running image is traceable: source commit → build → digest → signature
│   ├── Production runs exactly the digest that passed review and tests
│   ├── Images are minimal: fewer CVEs, faster pulls, less storage
│   ├── Storage and egress cost kept low by retention and regional placement
│   └── Government evidence: SBOM and provenance for every released image
│
├── 2. ACTORS & WHAT THEY OWN
│   ├── Tenant / service owner → their source, Dockerfile within the standard, release decisions
│   ├── Platform team (core developer) → builders, base images, registry, signing, retention
│   ├── Security → signing keys, base image approval, third-party intake, admission rules
│   ├── Budget role → registry storage and transfer budget
│   └── Auditors → read-only SBOM, provenance and signature records
│
├── 3. OFFERINGS
│   ├── Golden base images per runtime (from D-IMG-BASE)
│   ├── Managed build: rootless, ephemeral, signed, with SBOM and provenance
│   ├── Promotion by digest across environments and regions
│   ├── Third-party image intake (mirror by digest after review)
│   └── Automatic retention that never deletes what is running or needed for rollback
│
├── 4. BUSINESS RULES
│   ├── Only platform builders push to production repositories; no humans
│   ├── Deploy by digest, never by tag
│   ├── No unsigned or unattested image runs in any Pod slot
│   ├── Images stored only in regions allowed by B-1
│   ├── Cross-tenant pulls denied
│   └── Cleanup is evidence-aware: released and running digests are kept
│
├── 5. LIFECYCLE
│   ├── Build → scan → sign + attest → push (dev repository)
│   ├── Verify → promote by digest to higher environments / regions
│   ├── Run → admission verifies every slot → runtime rescans
│   └── Retire → retention keeps rollback window + regime period → delete
│
├── 6. BUSINESS RISKS
│   ├── Malicious image built or pushed by a compromised pipeline
│   ├── Cleanup deletes a digest still running → next node can't start the pod
│   ├── Tag moved → different code runs than what was tested
│   ├── Public signing log reveals project or tenant names (Q-M01)
│   └── Storage and cross-region transfer costs grow unnoticed
│
└── 7. KPIs
    ├── Running images with valid signature + provenance (target 100%)
    ├── Median image size and CVE count per base
    ├── Registry storage per tenant and month-on-month change
    ├── Pull failures caused by deleted digests (target 0)
    └── Build-to-promoted time
```

## At a glance

Six steps take an image from source to a running Pod; retention watches three of them so cleanup can't remove anything still needed.

&#91;embedded content: image lifecycle with retention\]

The highlighted step is the one most often incomplete in practice: admission that checks main containers but not init containers, sidecars or image volumes.

## Build standard

Every image built by the platform meets the same standard, checked automatically before push. Rules that only the Dockerfile can show are checked in CI; rules about the result are checked on the built image.

```text
BUILD STANDARD — CHECK TREE
Trigger: build requested for (tenant, service, commit)
│
├── 1. SOURCE
│   ├── Commit signed, on protected ref (or approved deployment env)      NO ──> reject
│   └── Repository ID has a build-trust row for this service              NO ──> reject
│
├── 2. DOCKERFILE (static check)
│   ├── FROM uses an approved base by digest from our mirror              NO ──> reject
│   ├── Multi-stage: build tools only in builder stages                    NO ──> reject
│   ├── Final stage sets a numeric non-root USER                          NO ──> reject
│   ├── No ADD from URLs; remote fetches only with checksum               NO ──> reject
│   ├── No secrets in ARG/ENV; build secrets via secret mounts only      NO ──> reject
│   └── Runtimes from package manager or checksummed vendor artifact      NO ──> reject (scanner blind spot)
│
├── 3. RESULT (on built image, before push)
│   ├── Config user is non-root; no setuid binaries in final image        NO ──> reject
│   ├── Secret scan of every layer clean                                   NO ──> reject
│   ├── Size ≤ cfg.image.max_size for its class (warn above cfg.image.warn_size)
│   ├── Platforms present match D-IMG-ARCH for target node pools          NO ──> reject
│   └── SBOM generated from build + scan; PRIO-0/1 findings without exception ──> reject
│
└── 4. REPRODUCIBILITY (best effort, recorded)
    ├── Timestamps normalised; base and dependencies pinned
    └── Rebuild of same commit compared; differences logged, not blocking
```

**Cost link.** Minimal final stages are the single biggest storage saving: every megabyte is stored once per architecture per repository region and transferred on every cold node pull.

### Licence compliance

The SBOM already lists every package; licence checks turn it into a gate, because government procurement commonly requires knowing what licences ship in delivered software.

```text
LICENCE GATE — per build
├── Read SBOM licences (declared + detected)
├── Licence on denylist for this tenant class (registry)?          ──> block, name package
├── Licence unknown / unresolved?                                   ──> warn; block for release repos
├── Licence needs attribution / notice?                             ──> generate notice file as attestation
└── Exceptions: per package + version, approved by legal role, expiring
```

### Large and GPU images

Accelerator bases (CUDA and similar) are often several gigabytes; treated like normal images they break the size gate and dominate pull time and storage.

```text
LARGE IMAGE CLASS
├── Separate size class with its own ceiling cfg.image.max_size_gpu
├── Base layers shared across services (same base digest) so storage is paid once per region
├── Models and datasets NOT baked into images; pulled from object storage at start
├── Release copies only in regions with accelerator node pools
└── Pull time measured per pool; image streaming / pre-pull considered only if p95 breaches cfg.pull.p95
```

### Build cost

Registry storage is only part of the bill; build minutes and cache storage grow with every PR.

```text
BUILD COST CONTROLS
├── Build minutes and concurrency per tenant (cfg.build.minutes, cfg.build.concurrency)
├── Cache per repository + trust level, size-capped, expired after cfg.cache.ttl
├── PR builds: single platform unless the PR changes platform-specific code
├── Builder pods on spot / preemptible capacity (builds are retryable)
└── Cost per build and per tenant reported with registry storage
```

## Build tooling and CI path

The template's Kaniko is no longer a safe default: Google archived the original project in June 2025, its old images are unmaintained, and the community fork's maintainers say no major feature work is planned. Builds therefore use a maintained builder (default: BuildKit in rootless mode) on ephemeral pods, with no privileged containers and no Docker daemon.

&#91;embedded content: build, sign, promote, retain identities\]

```text
BUILD PATH — DECISION TREE
Trigger: POST /v1/images/builds {tenant, service, repo_id, commit}
│
├── 1. ADMIT BUILD
│   ├── Source checks (Build standard §1)
│   └── Build quota for tenant (cfg.build.concurrency, cfg.build.minutes) not exceeded
│
├── 2. BUILDER POD (one per build)
│   ├── Rootless builder, non-privileged, seccomp RuntimeDefault, no host mounts
│   ├── Isolated namespace per trust level (prod builds never share nodes or cache with PR builds)
│   ├── Egress: Git host, internal base/package mirrors, registry only
│   ├── Identity: per-repository build identity via workload federation; push to its own path only
│   └── Cache: per repository and trust level; never shared across tenants
│
├── 3. BUILD + CHECKS
│   ├── Build all required platforms (D-IMG-ARCH)
│   ├── Build standard §2–§3 checks
│   └── Record: builder version, base digests, commit, start/end, logs (redacted)
│
├── 4. PUSH
│   ├── Push to dev repository for this tenant/service (by digest)
│   └── Index digest + per-platform digests recorded in ledger
│
└── 5. SIGN + ATTEST (separate step, separate identity)
    ├── Signing identity ≠ build identity (a compromised build can't sign itself)
    ├── Attestations: provenance (builder, source repo ID, commit), SBOM, scan result
    └── Verifier attestation for admission follows Image Security doc (D-VERIFY)
```

## Digest pinning and promotion

The template resolves tags to digests at admission time by rewriting manifests. That is replaced here: a mutating rewrite at admission means the cluster runs something Git never recorded, and it races with Argo CD self-heal. Instead, digests are written into Git when a release is promoted, and admission only verifies.

```text
PROMOTION BY DIGEST — DECISION TREE
Trigger: POST /v1/environments/{target}/promotions {digest, source_env}
│
├── 1. DIGEST CHECKS
│   ├── Digest exists in source repository and is the one tests ran against   NO ──> 422
│   ├── Signature + provenance + SBOM attestations present and valid           NO ──> 422
│   └── Scan fresh (≤ cfg.scan.max_age); no open PRIO-0/1 without exception     NO ──> 422
│
├── 2. COPY (not rebuild)
│   ├── Copy index + all platform manifests + attestations to target repository
│   ├── Target region ∈ B-1 allowed regions                                     NO ──> 422
│   └── Digest after copy == source digest (byte-identical)                      NO ──> HALT, PAGE
│
├── 3. GIT UPDATE
│   ├── Bot commits image@sha256:<digest> to target env's GitOps path (signed)
│   └── Human-readable version only as a label/annotation, never as the reference
│
└── 4. ADMISSION
    └── Verifies; never mutates image references (rejects tag-only references)
```

**Tags.** Tags are allowed in dev repositories for convenience, but production repositories have tag immutability on, and production manifests never reference tags.

## Signing and attestations

Keyless Sigstore signing records every signing event in the public Rekor log, which is the point of it — and also why it is off by default here until Q-M01 is answered. Cosign signs equally well with a key held in Cloud KMS (or AWS KMS) and can skip the public log upload; verifiers then check against our public key instead of the public log.

```text
SIGNING — DECISION TREE
│
├── Q-M01: public transparency log allowed?
│   ├── NO (default) ──> KMS-backed key; no public log upload
│   │   ├── Key: asymmetric signing key in Cloud KMS, per env class, region per B-1
│   │   ├── Only the signing identity may use it (not the build identity)
│   │   ├── Verifiers use exported public key; no runtime KMS dependency for verify
│   │   └── Optional: private transparency log if auditors want one
│   └── YES ──> keyless with workload identity; verify by exact issuer + identity
│
├── WHAT IS SIGNED
│   ├── The image index digest and every platform manifest digest (recursive)
│   └── Never a tag
│
├── ATTESTATIONS (attached as OCI referrers, signed)
│   ├── Provenance: builder ID, source repo ID, commit, build config, start/end
│   ├── SBOM: from the build (includes vendored and static deps)
│   ├── Scan result: scanner, feed timestamp, PRIO findings
│   └── Verifier attestation for admission (Image Security doc, D-VERIFY)
│
└── KEY LIFECYCLE
    ├── Rotation: new key version; both accepted for cfg.sign.overlap; old disabled after
    ├── Compromise: revoke key version ──> re-sign verified digests ──> staged removal (Image Security RB-I7)
    └── Destruction protection on; key never exported
```

## Admission verification

Admission is where a signed image becomes a running one, so it must check every place an image can enter a Pod. Binary Authorization checks only `containers` and `ephemeralContainers` at deploy time; init containers, native sidecars and image volumes need the D-SLOT control from the Image Security doc.

```text
ADMISSION — EVERY POD SLOT
Trigger: Pod create/update (any controller)
│
├── For each image in: containers · initContainers (incl. native sidecars) · ephemeralContainers · image volumes
│   ├── Reference is a digest (no tag-only)                      NO ──> deny
│   ├── Repository is an approved prod repository for this tenant NO ──> deny (cross-tenant pull)
│   ├── Signature by env-class key valid for digest               NO ──> deny
│   ├── Provenance: builder + source repo ID allowlisted          NO ──> deny
│   └── Verifier attestation present (D-VERIFY)                   NO ──> deny
│
├── Platform exemptions: narrow, digest-pinned system images only (documented)
├── Breakglass: only break-glass group; audited; continuous checks keep flagging
└── Never: mutate image references at admission
```

## Registry layout, replication and residency

Repositories are split by trust level and tenant so that push rights, cleanup rules and cross-tenant isolation can be enforced per repository. Only released digests are copied to other regions, and only to regions that run them — the template's replicate-everything-globally approach multiplies storage cost and residency risk.

```text
REGISTRY LAYOUT (names from registry, regions from B-1)
│
├── <region>/platform-mirror      ── approved bases + third-party images, by digest (read-only to tenants)
├── <region>/<tenant>-dev         ── build outputs; short retention; tags allowed; immutable tags off
├── <region>/<tenant>-release     ── promoted digests only; immutable tags ON; CI-only push
└── <dr-region>/<tenant>-release  ── copies of released digests that run in DR (DR doc)

RULES
├── Each tenant's node pools read only their tenant's repositories (cross-tenant pull denied)
├── Remote / pull-through repositories never serve production
├── CMEK per region; vulnerability scanning on for every release repository
└── Replication = digest copy with attestations, verified byte-identical after copy
```

**Cost link.** Storage is billed per repository region, and pulls across regions add transfer cost; keeping release copies only where workloads run, and pulling from the same region, avoids both.

### AWS mirror (secondary)

Google stays the source of truth. AWS only receives copies of released digests that AWS workloads actually run, so every image is still built, signed and scanned once. Pulling across clouds on every cold start would add transfer cost to each node pull, which is why the copy exists.

&#91;embedded content: AWS mirror flow\]

```text
AWS MIRROR — DECISION TREE
Trigger: promotion of a digest to an environment that runs in AWS
├── Digest valid in Artifact Registry (signature, provenance, SBOM, fresh scan)?   NO ──> 422
├── AWS region allowed for this env class (B-1)?                                 NO ──> 422
├── Copy index + manifests + blobs + attestations to ECR repository <tenant>-release
│   └── Copier runs as the AWS promote role (web identity, no keys — IaC doc)
├── Digest in ECR == digest in Artifact Registry?                                NO ──> HALT, PAGE
├── ECR repository settings (Terraform-owned):
│   ├── Tag immutability on; encryption with your AWS KMS key
│   ├── Push allowed only to the promote role; pull only to that tenant's workloads
│   └── Lifecycle rules generated from the same keep set as Google
└── Admission in AWS clusters verifies the same signatures (public key from our KMS)

Never in AWS: builds, signing, pull-through caches from public registries
```

## Retention and cleanup

Artifact Registry cleanup policies delete by age since an artifact version was created in the repository; they don't know what is running. So an old digest that is still serving production would be deleted by an age rule unless something keeps it. Keep policies win over delete policies, a repository can have at most 10 cleanup policies, runs happen in a background job and take effect within about a day, and a dry-run mode shows what would be deleted.

&#91;embedded content: keep set inputs and the three deletion paths it guards\]

```text
RETENTION — DECISION TREE (per artifact version)
│
├── 1. NEVER DELETE (keep set, computed daily by the platform)
│   ├── Digest referenced by any running Pod in any cluster (inventory)
│   ├── Digest referenced in any environment's Git manifests (desired state)
│   ├── Last N released digests per service (rollback window, N from registry)
│   ├── Digests under legal hold or open incident
│   └── Base and third-party digests used by any kept image
│   └── Enforcement: keep set marked in repository (keep policy by tag/version prefix)
│       AND platform retention job refuses to delete anything in the set
│
├── 2. RELEASE REPOSITORIES
│   ├── Outside keep set and older than regime period (Q-M07) ──> delete
│   └── Always run in dry-run for cfg.ret.dryrun_cycles after any rule change
│
├── 3. DEV REPOSITORIES
│   ├── Untagged / PR builds older than cfg.ret.dev_days ──> delete
│   └── Most recent cfg.ret.dev_keep versions per service kept
│
└── 4. EVIDENCE
    ├── Deleted digest list + reason recorded (audit)
    └── SBOM, provenance and signatures for released digests retained per B-1,
        even after the image layers are deleted
```

**Cost link.** Dev repositories hold most of the bytes and least of the value; short dev retention plus minimal images is where the registry bill actually comes down.

### Attachment retention

Artifact Registry repository attachments — where SBOMs, signatures and provenance can live — are not subject to cleanup policies. Left alone, they grow forever; deleted carelessly, they destroy audit evidence. So they get their own job with its own rule: evidence for released digests is kept per B-1; everything else follows its image.

```text
ATTACHMENT RETENTION — DAILY JOB
├── List attachments per repository (REST)
├── Subject digest is a released digest?
│   ├── YES ──> keep until regime period ends (Q-M07), even if image layers were deleted
│   └── NO  ──> subject image still exists?
│       ├── YES ──> keep
│       └── NO  ──> delete after cfg.attach.grace_days
├── Copy evidence for released digests to the locked evidence bucket before any deletion
└── Record deletions with reason (audit)
```


## Split Reference Documents

- [Permissions & Terraform Integration](./iac-and-permissions.md)
- [API & REST Call Reference](./api-reference.md)
- [Invariants, Edge Cases & Failure Points](./invariants-and-edge-cases.md)
- [Production Handling & Go-Live Gates](./production-runbook.md)
