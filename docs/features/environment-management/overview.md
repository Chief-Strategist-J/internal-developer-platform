# Environment Management — Secure, Multi-Region, API-Driven

Nov 28, 2026 · @Chief

## Doubts I need answered

You asked me to flag doubts. These thirteen change the design, so each has a provisional default in the rest of the doc and is marked where it applies. The first four are the ones I can't safely guess.

| # | Doubt | Why it matters | Provisional default used in this doc |
| --- | --- | --- | --- |
| Q-01 | "Inter-regional" means what: traffic between Google Cloud regions, or between government regions/agencies, or both? | Changes the trust boundary: region-to-region inside one agency vs agency-to-agency are different security problems | Both are designed for; agency-to-agency treated as cross-tenant (strictest) |
| Q-02 | Which cross-environment flows are actually needed (e.g. staging reads anonymised prod data, shared CI/registry, DR replication)? | Least privilege needs an explicit list; anything not listed must be denied | Default deny; only flows in the cross-environment registry are opened |
| Q-03 | Do you have a Google Cloud organization node, and can the platform identity create projects under a folder and link billing? | Creating projects needs folder-level create permission and a billing link permission; without an org node, policy inheritance and perimeters are much weaker | Org node exists; platform has create rights on environment folders only |
| Q-04 | Which regions are allowed for each environment (B-1)? | Region restrictions must be enforced by org policy, not by convention | Allowed regions read from a registry and enforced by resource-location policy |
| Q-05 | Is an environment a project, a cluster, or a namespace in a shared cluster? | Isolation strength, blast radius, cost | Project per environment per tenant (static); namespace in a shared nonprod project for ephemeral previews |
| Q-06 | May non-production ever hold production data, even anonymised? | Government regimes often forbid it | Never; synthetic or generated data only |
| Q-07 | Will existing projects have resources and IAM already in them? | Adopting a project with unknown IAM breaks least privilege | Existing projects are quarantined and audited before adoption |
| Q-08 | One billing account or one per tenant/agency? | Billing link permissions and project limits per billing account | One per agency, chosen dynamically from the tenant record |
| Q-09 | Are preview environments needed, and may they be reachable from the internet? | Public exposure of unreviewed code | Previews internal-only, behind identity-aware access |
| Q-10 | Who approves promotion per environment, and where is the change-freeze calendar? | Gates must read approvers and freezes dynamically | Approver roles and freeze windows from the environment registry |
| Q-11 | Is the environment registry in Git (GitOps) or a database behind the API? | "Nothing hardcoded" needs one source of truth | API writes to a database; desired state rendered to Git for Argo CD |
| Q-12 | Does the regime require application-level encryption between regions beyond Google's default in-transit encryption? | Decides whether mesh mTLS everywhere is mandatory across regions | mTLS required for all service-to-service traffic, all regions |
| Q-13 | Which environment types exist (dev, test, staging, perf, prod, DR, preview)? | Type drives policy, TTL, approvals | Read from registry; none built into code |

**New doubts after the Terraform and REST-only requirement.** These four decide where Terraform runs and who presses apply.

| # | Doubt | Why it matters | Provisional default |
| --- | --- | --- | --- |
| Q-14 | Where does Terraform run (your CI, Cloud Build, Terraform Cloud/Enterprise, self-hosted runner)? | Decides which CI REST API the Environment API calls, and where the runner's identity comes from | Runner inside the platform project using Workload Identity Federation |
| Q-15 | Who approves Terraform applies per environment class? | Applies change real infrastructure; approver must not be the requester | Approver roles from registry; security co-approves perimeter and IAM stacks |
| Q-16 | Do existing projects already have Terraform state somewhere? | Two states for one resource is a two-writer bug | Adoption checks for existing state; old state retired before import |
| Q-17 | Who are the named owners to email (org admins, billing admins, security)? | The permission request goes nowhere without them | Owner groups recorded in registry; email sent per group |

## Pending selections

Twelve decisions. Five of them are escalations because they come from the Doubts list; the rest the core developer can close once those are answered.

| ID | Decision | Options | Provisional default | Decider |
| --- | --- | --- | --- | --- |
| D-ENV-UNIT | What an environment is | Project per env per tenant · cluster per env in shared project · namespace in shared cluster | Project per env per tenant for static envs; namespaces in a shared nonprod project for ephemeral previews | Core developer (after Q-05) |
| D-ENV-PROJ | New project vs adopt existing | Always create · adopt existing after audit · both | Both, through one API with a mode flag; adoption only after quarantine audit | Core developer (after Q-03, Q-07) |
| D-ENV-HIER | Folder hierarchy | Org › tenant › env · Org › env › tenant | Org › environment class (prod / nonprod / preview) › tenant, so prod-wide guardrails attach once | Core developer |
| D-ENV-NET | Network model | Shared VPC per env class · VPC per env project · hub-and-spoke | Shared VPC host per environment class per region set; no peering between classes | Core developer + security |
| D-ENV-PERIM | VPC Service Controls layout | One perimeter per env class · per tenant-env | One perimeter per environment class; cross-env flows only via ingress/egress rules | Core developer + security |
| D-ENV-XENV | Allowed cross-environment flows | From Q-02 | Registry of named flows; everything else denied | Escalate (Q-02) |
| D-ENV-REGION | Allowed regions per env class | From B-1 / Q-04 | Read from registry; enforced by resource-location org policy | Escalate |
| D-ENV-JIT | Human elevated access | Standing roles · Privileged Access Manager grants | PAM time-bound grants only, no standing prod access | Core developer + security |
| D-ENV-REG | Environment registry store | Database behind API · Git only | Database behind API; desired state rendered to Git for Argo CD | Core developer (after Q-11) |
| D-ENV-DATA | Data allowed in nonprod | Synthetic only · anonymised prod copies | Synthetic only | Escalate (Q-06) |
| D-ENV-PREVIEW | Preview environment exposure | Internal only · identity-aware proxy · public | Internal only behind identity-aware access | Core developer (after Q-09) |
| D-ENV-NAMES | Naming and ID scheme | Human names in IDs · opaque generated IDs + labels | Generated opaque project IDs; human names only in display names, labels and tags | Core developer |

**Decided since first draft.**

| ID | Decision | Effect |
| --- | --- | --- |
| D-IAC | Terraform for cloud infrastructure (your decision) | Environment API generates Terraform config through the Git host API; Terraform is the single writer for long-lived cloud resources |
| D-EXEC | Everything through REST calls; no CLI assumed (your decision) | Token chain via metadata server or STS + impersonation; curl reference section |
| D-PERM | Least privilege with function-scoped service accounts (your decision) | Permissions-to-request section and email |

## Business tree

Environment management exists so many environments can run at once, across regions, without any of them reaching data or permissions it was not explicitly granted.

```text
ENVIRONMENT MANAGEMENT — BUSINESS TREE
│
├── 1. PURPOSE & VALUE
│   ├── Every environment isolated by default: identity, network, data, keys
│   ├── Environments created and retired only through APIs, never by hand
│   ├── Many environments at once, in several regions, with no cross-talk unless registered
│   ├── Nothing hardcoded: types, regions, approvers, flows all come from the registry
│   └── Every grant, flow and promotion is attributable for audit
│
├── 2. ACTORS & WHAT THEY OWN
│   ├── Tenant / service owner → requests environments; owns what runs in them
│   ├── Approvers (per env class, from registry) → promotions and cross-env flows
│   ├── Platform team (core developer) → environment API, project factory, registry
│   ├── Security → perimeters, deny policies, cross-env flow approval, JIT policy
│   ├── Org administrators → org node, folders, billing accounts (outside platform)
│   └── Compliance → allowed regions, data rules for nonprod (B-1, Q-06)
│
├── 3. OFFERINGS
│   ├── Static environments (types from registry: dev, test, staging, prod, DR …)
│   ├── Ephemeral previews with hard TTL
│   ├── New project from scratch, or adoption of an existing project
│   ├── Registered cross-environment flows (e.g. promotion, shared registry, DR replication)
│   ├── Promotion of one artifact digest across environments with gates
│   └── Just-in-time elevated access per environment
│
├── 4. BUSINESS RULES
│   ├── Default deny between environments; only registered flows open
│   ├── Nonprod never holds production data (pending Q-06)
│   ├── Regions allowed per environment class are enforced, not advised
│   ├── No standing production access for humans
│   ├── No long-lived keys anywhere
│   ├── Ephemeral environments always expire; static ones are never auto-deleted
│   └── Every value an environment needs is resolved at runtime from the registry
│
├── 5. LIFECYCLE
│   ├── Request → validated against registry (type, region, quota, approvers)
│   ├── Provision → project created or adopted; guardrails applied before workloads
│   ├── Operate → workloads, promotions, JIT access, registered flows
│   ├── Change → flow or region changes go through approval
│   └── Retire → ordered teardown; data per retention; project deletion window tracked
│
├── 6. BUSINESS RISKS
│   ├── Nonprod reaching production data or credentials
│   ├── Data created in a disallowed region
│   ├── Platform identity holding Owner on every project it created
│   ├── Adopted project bringing unknown IAM or public access
│   ├── Abandoned environments costing money and widening attack surface
│   └── Hardcoded values making an environment silently point at another
│
└── 7. KPIs
    ├── Time to a ready environment (static, ephemeral)
    ├── Unregistered cross-environment flows detected (target 0)
    ├── Standing privileged bindings in prod (target 0)
    ├── Resources outside allowed regions (target 0)
    ├── Expired ephemeral environments still alive (target 0)
    └── Hardcoded environment values found in repos (target 0)
```

## At a glance

Environment classes are separate folders and separate perimeters; tenants get a project per environment inside them, and the only default path across classes is promotion of an image digest.

&#91;embedded content: org, environment classes, perimeters and the one default cross-class path\]

Any other path — shared services, replication, agency-to-agency sharing — exists only as a registered, approved, expiring flow, rendered into perimeter rules, IAM and mesh policy together.

## Environment model

An environment is a registry record first and infrastructure second: every project, network, identity and policy is derived from that record at request time, so no environment name, region, CIDR or approver appears in code.

```text
ENVIRONMENT REGISTRY — WHAT IS STORED (nothing hardcoded)
│
├── EnvironmentClass   (prod · nonprod · preview … — rows, not code)
│   ├── folder_id                      ── where its projects live
│   ├── allowed_regions[]              ── enforced by resource-location policy
│   ├── perimeter_id                   ── VPC Service Controls perimeter
│   ├── shared_vpc_host_by_region{}    ── network attachment
│   ├── approver_roles[]               ── for promotion into this class
│   ├── freeze_calendar_ref            ── change windows
│   ├── ttl_max (null for static)      ── ephemeral limit
│   ├── data_policy                    ── synthetic-only, etc.
│   └── guardrail_bundle_version       ── org policies, deny policies, admission rules
│
├── EnvironmentType    (dev, test, staging, prod, dr, preview …)
│   ├── class_ref
│   ├── promotion_from[]               ── allowed source types
│   └── gates[]                        ── tests, approvals, freeze check
│
├── Environment        (one per tenant × app × type × region set)
│   ├── env_uid (generated, opaque)
│   ├── tenant_ref, app_ref, type_ref
│   ├── regions[] (⊆ class.allowed_regions)
│   ├── project_ids{region-set} (generated or adopted)
│   ├── identities{}                   ── per-env service accounts, WIF bindings
│   ├── state (REQUESTED … READY … RETIRED)
│   └── reap_at (ephemeral only)
│
└── CrossEnvFlow       (default: none exist)
    ├── source_env, target_env
    ├── kind: promotion | shared-service | replication | read-only-data
    ├── services[] and methods[] (API-level, not "all")
    ├── identities[] allowed to use it
    ├── direction (ingress / egress per perimeter)
    ├── approver, approved_at, expires_at
    └── rendered to: perimeter ingress/egress rules + mesh authorization + IAM
```

**Naming.** Project IDs are permanent and can never be reused, even after deletion, and they appear in many resource names. So IDs are generated and opaque (prefix from registry + random suffix); readable names go only in display names, labels and tags. Google also warns against putting sensitive data in project IDs.

**Concurrency.** Many environments exist at once per tenant; each is an independent row with its own projects and identities, so creating, promoting or retiring one never locks another.

## Project lifecycle via APIs

One API covers both paths — create a project from scratch or adopt an existing one — and both end in the same verified state before any workload is allowed in.

**Facts that shape it.** Creating a project needs `resourcemanager.projects.create` on the parent folder, and the create call does not attach billing; billing is a separate call that needs billing-association permission on the billing account and billing-assignment permission on the project. Deleted projects stay in a 30-day pending-deletion state, and their IDs can never be reused.

```text
PROJECT FACTORY — DECISION TREE
Trigger: POST /v1/environments (mode = create | adopt)
│
├── 0. VALIDATE (no cloud calls yet)
│   ├── Environment type and class exist in registry?            NO ──> 422
│   ├── Regions ⊆ class.allowed_regions?                          NO ──> 422
│   ├── Tenant quota for this class not exceeded?                NO ──> 409
│   ├── Requester allowed by registry approver rules?             NO ──> 403 / PENDING_APPROVAL
│   └── Write intent to ledger (idempotency key)
│
├── 1A. MODE = CREATE
│   ├── Generate project ID (prefix from registry + random; 6–30 chars; never reused)
│   ├── projects.create under class.folder_id, with tags (env class, tenant)
│   │   └── Factory identity holds create rights ONLY on environment folders
│   ├── Poll long-running operation; record project number in ledger
│   ├── Link billing (billing account from tenant record, not config file)
│   │   └── Lock billing link where supported
│   └── Remove broad creator bindings left by creation (verify none remain)  [verify per org]
│
├── 1B. MODE = ADOPT (existing project)
│   ├── Check: project under an allowed folder?          NO ──> 409 (move requires org admin)
│   ├── QUARANTINE: deny-policy + perimeter dry-run applied; no new grants
│   ├── AUDIT
│   │   ├── IAM: users bound directly, primitive roles, external principals, keys
│   │   ├── Resources: outside allowed regions, public endpoints, external IPs
│   │   ├── Service accounts with keys; default SA with Editor
│   │   └── Billing account matches tenant record
│   ├── Check: findings == 0?
│   │   ├── NO  ──> ADOPTION_BLOCKED with report; owner remediates; re-audit
│   │   └── YES ──> continue
│   └── Existing workloads stay untouched until baseline applied
│
├── 2. BASELINE (both modes, in this order)
│   ├── Enable only the APIs the env type needs (list from registry)
│   ├── Org policies inherited from class folder (verify effective policy, don't assume)
│   ├── Deny policies (class folder) effective on project
│   ├── Attach to Shared VPC host for each region; no external IPs
│   ├── Add project to class perimeter (dry-run first, then enforced)
│   ├── Create per-env identities (no keys); WIF bindings for CI
│   ├── Logging sinks to locked audit buckets; Data Access logs on
│   └── Cluster / namespace via Cluster API + Workload API
│
├── 3. VERIFY
│   ├── Posture scan == baseline?                        NO ──> FAILED_NEEDS_HUMAN
│   └── YES ──> state READY; registry updated; owner notified
│
└── 4. RETIRE
    ├── Ordered teardown (DNS → traffic → workloads → data per retention → identities)
    ├── Project shutdown ──> DELETE_REQUESTED for 30 days (restorable)
    ├── Some services may delete data sooner than 30 days ──> retention decision first
    └── Project ID retired forever in registry
```

## Identity and least privilege

Least privilege is enforced in three layers: allow policies grant the minimum, deny policies remove what must never happen even if someone over-grants, and Privileged Access Manager makes elevated access temporary.

**Facts that shape it.** Deny policies attach to the organization, folder or project and are inherited downward; they apply even if a lower level is more permissive. New organizations enforce the no-service-account-key constraints by default. Privileged Access Manager (generally available) issues time-bound grants with audit logs.

```text
IDENTITY MODEL — PER ENVIRONMENT, NO SHARED SUPER-IDENTITIES
│
├── PLATFORM IDENTITIES (one per function, never one "platform admin")
│   ├── project-factory    → create projects ONLY in environment folders; no data access
│   ├── billing-linker     → link billing for listed billing accounts only
│   ├── network-attacher   → attach service projects to Shared VPC hosts
│   ├── perimeter-manager  → edit VPC Service Controls via Access Context Manager
│   ├── cluster-api        → GKE create/update in env projects
│   └── argocd-<env-class> → one Argo CD writer identity per env class (prod separate)
│
├── PER-ENVIRONMENT IDENTITIES (created by baseline, names derived from env_uid)
│   ├── workload SAs       → one per app per env; Workload Identity Federation for GKE
│   ├── ci-deployer        → WIF from CI; push to this env's registry path only
│   └── no service-account keys anywhere (org policy enforced)
│
├── HUMANS
│   ├── Groups only, never individual bindings
│   ├── Nonprod: read + limited write via group per env class
│   ├── Prod: no standing write; PAM entitlement per env with approver from registry
│   │   └── Grant duration ≤ cfg.jit.max; justification + ticket required
│   └── Break-glass: separate identity, two-person, alert on use
│
├── DENY POLICIES (attached to environment-class folders)
│   ├── Prod folder: deny IAM policy changes, key creation, perimeter changes,
│   │   billing changes — except named platform identities
│   ├── Nonprod folder: deny any principal from prod-only groups using write permissions
│   └── All folders: deny project deletion except retire workflow identity
│
└── CROSS-ENVIRONMENT IDENTITY RULE
    ├── An env's identity has zero roles in any other env's project by default
    ├── A registered CrossEnvFlow grants only: named identity × named service × named methods
    │   × target resource, with expiry
    └── Flow removal revokes the grant automatically (rendered, not hand-made)
```

**Least-privilege loop.** IAM Recommender findings and unused-permission reports are reviewed each cycle; standing roles that go unused become PAM entitlements instead.

## Network, inter-region and cross-environment traffic

Inter-region traffic is safe only while it stays on internal addresses: Google encrypts VM-to-VM traffic within a VPC and across peered VPCs, but traffic between VMs using external IPs is not automatically encrypted. So every inter-region path is internal-only, and mesh mTLS is layered on top regardless.

**Facts that shape it.** A project can sit in only one service perimeter; crossing perimeters needs ingress and egress rules. Dry-run mode logs violations without blocking, so every perimeter change is tested there first. Google recommends keeping perimeter designs simple and avoiding multiple bridges.

```text
TRAFFIC DECISION TREE — EVERY CONNECTION CLASSIFIED
Trigger: workload A wants to reach B
│
├── 1. SAME ENVIRONMENT, SAME REGION
│   ├── Mesh authorization: A's identity allowed to call B's service?   NO ──> deny
│   ├── NetworkPolicy: namespace default-deny with explicit allow?        NO ──> deny
│   └── YES ──> mTLS STRICT; internal IPs only
│
├── 2. SAME ENVIRONMENT, DIFFERENT REGION (inter-region)
│   ├── Region pair ⊆ environment.regions?                               NO ──> deny
│   ├── Path uses internal IPs (same global VPC / Shared VPC)?            NO ──> deny (external IP path)
│   ├── Data class allowed to leave origin region (B-1)?                  NO ──> deny
│   ├── Mesh authorization + mTLS (cross-region service entry)           required
│   └── YES ──> allow; inter-region egress cost attributed to source env
│
├── 3. DIFFERENT ENVIRONMENT (cross-environment)
│   ├── CrossEnvFlow registered, approved, not expired?                   NO ──> deny (default)
│   ├── Flow kind
│   │   ├── promotion      ──> artifact digest only (registry read); no runtime traffic
│   │   ├── shared-service ──> named service + methods (e.g. registry pull, log sink)
│   │   ├── replication    ──> DR only, data-store native replication, same env class
│   │   └── read-only-data ──> forbidden prod→nonprod while Q-06 = synthetic only
│   ├── Rendered controls (all three must exist, none hand-made)
│   │   ├── Perimeter ingress/egress rule: identity × service × method × project
│   │   ├── IAM grant on target resource with expiry
│   │   └── Mesh / firewall allow for that path only
│   └── Direction check: nonprod → prod data plane                         ALWAYS deny
│
├── 4. DIFFERENT TENANT / AGENCY (Q-01)
│   └── Treated as cross-environment + separate perimeter + explicit data-sharing approval
│
└── 5. INTERNET
    ├── Egress: through egress gateway with allowlist from registry; no external IPs on nodes
    └── Ingress: global load balancer → TLS → mesh ingress; previews behind identity-aware access
```

```text
NETWORK LAYOUT (values from registry, shown here as roles)
│
├── Org
│   ├── Folder: prod class      ── perimeter P-prod   ── Shared VPC host per region set
│   ├── Folder: nonprod class   ── perimeter P-nonprod ── Shared VPC host per region set
│   └── Folder: preview class   ── perimeter P-preview ── shared nonprod network, namespace isolation
├── No VPC peering between classes; no route from nonprod to prod ranges
├── Private Google Access / restricted VIP inside perimeters; no route to the non-restricted VIP
└── CIDRs allocated by an IP-address service from registry ranges (never typed by hand)
```

## Promotion between environments

Promotion moves one immutable image digest and a Git change between environments; it never copies data, credentials or runtime traffic, which is why it is the one cross-environment flow every tenant gets by default.

```text
PROMOTION — DECISION TREE
Trigger: POST /v1/environments/{target}/promotions {artifact_digest, source_env}
│
├── 1. PATH
│   ├── source.type ∈ target.type.promotion_from (registry)?        NO ──> 422
│   └── Same tenant and app?                                         NO ──> 403
│
├── 2. ARTIFACT
│   ├── Digest (not tag) deployed and healthy in source for ≥ cfg.promo.soak?   NO ──> 422
│   ├── Verifier attestation for this digest valid for target env class?        NO ──> 422
│   └── No open PRIO-0/1 vulnerability without exception?                        NO ──> 422
│
├── 3. GATES (list read from target.type.gates)
│   ├── Required test suites passed in source (results by digest)?
│   ├── Approvals: roles from registry, approver ≠ requester, bound to plan hash
│   └── Freeze calendar (from registry) open?          FREEZE ──> 403 unless emergency path
│
├── 4. EMERGENCY PATH (security hotfix with failed source gates)
│   ├── Flag + incident link present?                                     NO ──> 403
│   ├── Two approvals from break-glass approver roles (registry), via PAM grant
│   ├── Image still must pass admission (attestation is never bypassed)
│   └── Audit event + mandatory review within cfg.emergency.review
│
├── 5. EXECUTE
│   ├── Bot opens signed PR updating target env's manifest to the digest
│   ├── Merge ──> Argo CD (target env class writer) ──> canary in target
│   └── Rollback per Automated Rollback doc
│
└── 6. RECORD
    └── Promotion record: digest, source, target, gates, approvers, timings ──> audit sink
```

**Why digest-only.** The same digest runs in every environment; only configuration differs, and configuration is resolved from the registry at deploy time. That is what makes "tested in staging" mean something in production.

## Configuration and secrets — nothing hardcoded

Every environment-specific value is resolved from the registry when manifests are rendered, so the image, the template and the manifest source contain no environment names, project IDs, regions, endpoints or secrets.

```text
CONFIGURATION RESOLUTION — HOW A VALUE REACHES A POD
│
├── 1. SOURCES (in precedence order, lowest first)
│   ├── Template defaults          ── safe, environment-agnostic (no hosts, no IDs)
│   ├── EnvironmentClass values    ── e.g. log level policy, guardrail versions
│   ├── EnvironmentType values     ── e.g. replicas floor, feature defaults
│   ├── Environment record         ── project IDs, regions, endpoints, identities
│   └── App overrides (in app repo, validated against schema; cannot set identity or endpoints)
│
├── 2. RENDERING (platform renderer, not the app)
│   ├── Inputs: env_uid + app ref + digest
│   ├── Resolve placeholders from registry API (signed response, versioned)
│   ├── Check: any unresolved placeholder?                       YES ──> fail render
│   ├── Check: any literal matching another env's IDs/ranges?    YES ──> fail render
│   └── Output committed to the env's GitOps path (signed bot commit)
│
├── 3. SECRETS (values never pass through Git or the renderer)
│   ├── Manifests carry references only: secret store path derived from env_uid
│   ├── In-cluster controller (D-SEC) reads with the env's own identity
│   │   └── That identity can read only its own env's secret paths
│   ├── Encryption keys per env class, located in allowed regions
│   └── Rotation per Secrets section of the platform tree
│
└── 4. GUARDS AGAINST HARDCODING
    ├── CI scan: project IDs, CIDRs, hostnames, region names, emails in app repos ──> fail
    ├── Admission: workload env vars / config referencing another env's endpoints ──> deny
    └── Runtime: egress to another env's ranges without a registered flow ──> blocked + alert
```

**What "dynamic" means here.** Adding a new region, environment type, approver role or allowed flow is a registry change through the API, reviewed and audited — never a code change, never a redeploy of the platform.

## Ephemeral environments

Previews live as namespaces inside the preview class project, never as new projects, because project IDs can't be reused and deleted projects linger for 30 days — a per-PR project would burn IDs and leave a trail of pending deletions.

```text
EPHEMERAL LIFECYCLE — DECISION TREE
│
├── CREATE (PR opened / API request)
│   ├── Tenant active previews < class quota (registry)?          NO ──> 409 with list to reap
│   ├── reap_at = now + min(requested, class.ttl_max)             (clamped, never extended past max)
│   ├── Key: (tenant, app, pr_ref) ── one preview per key; idempotent
│   ├── Namespace + quota + default-deny + preview identity (no access outside preview class)
│   ├── Data: synthetic seed only; no clone of any other env's data
│   ├── DNS + TLS under preview domain from registry; identity-aware access in front
│   └── State READY
│
├── UPDATE (new commit on PR)
│   └── Re-render + redeploy same namespace; reap_at unchanged
│
├── EXTEND
│   ├── Allowed only up to class.ttl_max from creation
│   └── Beyond max ──> must become a static env (different class, approvals)
│
├── TEARDOWN (PR closed/merged, reap_at reached, or API)
│   ├── State TEARING_DOWN (blocks recreate for same key until done)
│   ├── 1. Remove DNS record          (first: no dangling names)
│   ├── 2. Remove ingress / identity-aware access entry
│   ├── 3. Delete workloads and namespace via Argo CD (Application removal)
│   ├── 4. Delete preview-only cloud resources (none data-bearing by class rule)
│   ├── 5. Revoke preview identity bindings
│   ├── 6. Release quota; record audit event
│   └── State RETIRED
│
└── REAPER (independent of webhooks)
    ├── Runs every cfg.reaper.interval; finds READY previews past reap_at
    ├── Also finds orphans: preview namespaces with no registry row ──> report, then teardown
    └── Never touches static classes (class.ttl_max = null)
```


## Split Reference Documents

- [Permissions & Terraform Integration](./iac-and-permissions.md)
- [API & REST Call Reference](./api-reference.md)
- [Invariants, Edge Cases & Failure Points](./invariants-and-edge-cases.md)
- [Production Handling & Go-Live Gates](./production-runbook.md)
