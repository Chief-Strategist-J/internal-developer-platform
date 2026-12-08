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

## Permissions to request

Images need four separate identities — build, sign, promote, retain — each with one narrow job. Most grants sit inside the platform's registry and KMS projects, which you manage; the org-level asks are small.

```text
IMAGE PERMISSION TREE
│
├── A. GOOGLE ORG ADMINISTRATORS (one-time)
│   ├── Registry project + KMS key project under the platform folder
│   ├── Org policy: resource locations for both projects (B-1)
│   └── sa-registry-admin: Artifact Registry Administrator ON registry project only
│       (creates repositories and cleanup policies via Terraform)
│
├── B. SECURITY (KMS project)
│   ├── Asymmetric signing key per env class, destruction protection on
│   ├── sa-image-sign: Cloud KMS signer (useToSign) ON that key only
│   └── Public key export for verifiers (no runtime KMS calls at admission)
│
├── C. INSIDE THE REGISTRY PROJECT (you manage)
│   ├── sa-build-<repo>:   Artifact Registry Writer ON <tenant>-dev only
│   ├── sa-image-promote:  Reader ON <tenant>-dev, Writer ON <tenant>-release (+ DR region)
│   ├── sa-image-retain:   Repository Administrator ON repositories (cleanup + attachment deletes)
│   ├── tenant node SAs:   Reader ON their own <tenant>-release only
│   └── platform-mirror:   Reader for all node SAs; Writer only for sa-image-intake
│
└── D. AWS (only if AWS workloads exist — via org owners, IaC doc)
    ├── ECR repositories per tenant in allowed regions
    └── aws-image-promote role (web identity, pinned trust): push to those repositories only
```

| Identity | Role | Scope | Granted by |
| --- | --- | --- | --- |
| sa-registry-admin | Artifact Registry Administrator | Registry project | Org admins |
| sa-image-sign | Cloud KMS signer | One signing key per env class | Security |
| sa-build-\<repo> | Artifact Registry Writer | One dev repository | You |
| sa-image-promote | Reader (dev) + Writer (release) | Tenant repositories | You |
| sa-image-retain | Repository Administrator | Repositories | You |
| tenant node SAs | Artifact Registry Reader | Own release repository | You |
| aws-image-promote | ECR push | Tenant ECR repositories | AWS org owners |

### Email to org administrators and security

```text
Subject: Container image platform — registry and signing key access (least privilege)

Hi [org admins / security],

For [platform name] I need a registry project and a signing key project, with narrow access:

1. Projects [registry, kms] under [platform folder], locations limited to [B-1 regions].
2. Artifact Registry Administrator for sa-registry-admin on the registry project only
   (repositories and cleanup policies are created through reviewed Terraform).
3. Security: an asymmetric signing key per environment class in [region], destruction
   protection on; Cloud KMS signer for sa-image-sign on that key only.
   Build identities will never have signing rights.
4. Confirmation on Q-M01: may signing events go to a public transparency log?
   Our default is no (KMS keys, no public log).

No organization-wide or owner roles are requested.

Thanks,
[name], [role], [contact]
```

## Terraform integration

Everything long-lived about images — repositories, their settings, cleanup policies, IAM, keys — is Terraform-owned and generated by the Images API from the registry. Runtime data (digests, attestations, keep sets) is not.

```text
IMAGES — WRITER OWNERSHIP
│
├── Terraform stack: images-registry  (generated; security co-approves IAM and keys)
│   ├── Repositories per tenant: dev / release / DR, region from B-1, CMEK
│   ├── dockerConfig.immutableTags = true on release repositories
│   ├── Cleanup policies (delete + keep), dry-run flag from registry
│   ├── Repository IAM (writer / reader per identity in the permission tree)
│   └── Vulnerability scanning settings
│
├── Terraform stack: images-keys  (security applies)
│   └── Signing keys per env class; IAM useToSign for sa-image-sign only
│
├── Terraform stack: images-aws  (if AWS workloads exist)
│   └── ECR repositories, immutability, encryption, lifecycle rules, repository policies
│
└── NOT Terraform (Images API owns at runtime)
    ├── Image digests, tags in dev, attestations, signatures
    ├── Keep set (computed daily) ── written as keep-policy inputs through a Terraform change
    │   only when the policy shape changes; day-to-day keep markers via version tags/annotations
    └── Attachment retention job
```

```text
CHANGE FLOW — NEW TENANT REPOSITORY SET
Trigger: tenant onboarding (Environment API)
├── Images API renders repositories + IAM + cleanup policies JSON for tenant
├── PR ──> plan ──> policy checks:
│   ├── region allowed? CMEK set? release immutable? no public access?
│   ├── cleanup policy in dry-run for first cfg.ret.dryrun_cycles?
│   └── no reader granted to another tenant's node SA?
├── Approve (hash-bound) ──> apply saved plan
└── Verify via REST: repository config + IAM match
```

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