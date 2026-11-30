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

## Terraform integration

Terraform is the single writer for long-lived cloud infrastructure; the Environment API never changes those resources directly. Instead it writes Terraform configuration through the Git host's API, a pipeline plans and applies it, and the API verifies the result through read-only Google API calls. Direct write calls to Google are reserved for the few runtime actions Terraform should not own.

```text
WRITER OWNERSHIP — ONE WRITER PER RESOURCE TYPE (never two)
│
├── Org administrators' Terraform stack (they apply)
│   └── folders, org policies, deny policies, scoped access policies
│
├── Platform Terraform stacks (generated by Environment API, applied by pipeline)
│   ├── stack: env-<env_uid>
│   │   ├── project (create) + billing link + labels/tags
│   │   ├── API enablement (list from registry)
│   │   ├── project IAM (additive members only — never authoritative project policy)
│   │   ├── per-env service accounts + WIF bindings
│   │   ├── Shared VPC service-project attachment + subnet user grants
│   │   ├── log sinks
│   │   └── GKE clusters (Cluster API renders this stack)
│   ├── stack: perimeter-<class>   (security approves every apply)
│   │   └── service perimeter membership + ingress/egress rules from CrossEnvFlows
│   └── stack: pam-<class>
│       └── PAM entitlements per env
│
├── Argo CD (in-cluster only)
│   └── namespaces, workloads, mesh policy, network policy, preview namespaces
│
└── Direct REST calls by the Environment API (runtime only, never Terraform-owned resources)
    ├── READ: verification, posture, operations polling, asset inventory
    ├── PAM grant requests at runtime (entitlements themselves are Terraform-owned)
    ├── Git host API: commit generated config, open PR
    └── CI API: trigger plan/apply, read results
```

```text
API → TERRAFORM → VERIFY — DECISION TREE
Trigger: POST /v1/environments (any create/adopt/patch that changes cloud infra)
│
├── 1. GENERATE
│   ├── Resolve all values from registry (no literals typed by humans)
│   ├── Write machine-generated JSON config (*.tf.json + *.auto.tfvars.json) for stack env-<env_uid>
│   ├── Schema-validate generated files; reject unknown fields
│   └── Commit via Git host REST API on a branch; signed bot commit; open PR
│
├── 2. PLAN (pipeline, triggered by REST)
│   ├── Runner gets a short-lived token via WIF → STS → impersonate sa-terraform-<stack>
│   ├── terraform init (GCS backend, state per stack, locking, versioning, CMEK)
│   ├── terraform plan -out=plan.bin; render plan JSON
│   ├── Policy checks on plan JSON
│   │   ├── Any destroy of data-bearing resource?       YES ──> block, needs retention decision
│   │   ├── Any region outside class.allowed_regions?   YES ──> block
│   │   ├── Any authoritative IAM policy resource?      YES ──> block
│   │   ├── Any primitive role (owner/editor)?          YES ──> block
│   │   └── Changes outside this env's projects?        YES ──> block
│   └── Post plan summary to PR + Environment API
│
├── 3. APPROVE
│   ├── Approvers from registry (class-specific); approver ≠ requester
│   └── Approval bound to plan hash (a new plan needs a new approval)
│
├── 4. APPLY
│   ├── terraform apply plan.bin (exact approved plan, never re-plan at apply)
│   ├── State lock held; concurrent applies on same stack queued
│   └── Outputs (project number, SA emails) posted back to Environment API
│
├── 5. VERIFY (direct read-only REST calls)
│   ├── Project exists, billing linked, APIs enabled, IAM as expected, perimeter membership
│   └── Mismatch ──> FAILED_NEEDS_HUMAN (never patch around Terraform)
│
└── 6. DRIFT (scheduled)
    ├── terraform plan -detailed-exitcode, read-only identity
    └── Exit code 2 (changes) ──> alert; find writer from audit logs; revert or re-apply
```

**Adopting an existing project with Terraform.** After the adoption audit passes, the API generates `import` blocks for the project and the resources the baseline will manage, plans with zero expected changes beyond the baseline, and only then applies. Resources the platform will not manage are listed in the adoption report, not imported.

**State is sensitive.** Terraform state holds resource attributes and can hold secrets. Each stack has its own state object in a dedicated bucket with versioning, locking and your KMS key; only that stack's Terraform identity can read or write it. The GCS backend can take a short-lived access token, so no service-account key file is ever needed.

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

## Permissions to request

You will not hold organization-wide admin. You ask three owners — org administrators, billing administrators and security — for narrow roles on narrow scopes, each granted to a separate platform service account, never to you personally. Two delivery options follow; option A is the safer default.

- **Option A — granted per role (default):** owners grant each role below to each named service account. You can't widen it yourself.
- **Option B — delegated environment folders:** owners make your platform group folder administrator on the environment folders only, and you grant the roles below inside them. Faster, but every grant then rests on your own discipline, so the deny policies in the identity section become mandatory.

```text
PERMISSION REQUEST TREE — WHO GRANTS WHAT, TO WHICH IDENTITY, ON WHICH SCOPE
│
├── A. ORGANIZATION ADMINISTRATORS
│   ├── One-time setup they perform (not delegated)
│   │   ├── Create folders: <org> › prod-class · nonprod-class · preview-class · platform
│   │   ├── Org policies on class folders (allowed regions, no SA keys, no external IPs)
│   │   └── Create the platform project (holds platform service accounts, WIF pool, state bucket)
│   │
│   ├── sa-project-factory
│   │   ├── roles/resourcemanager.projectCreator     ON each env-class folder (not org)
│   │   └── roles/resourcemanager.folderViewer       ON each env-class folder
│   ├── sa-iam-binder
│   │   └── roles/resourcemanager.projectIamAdmin    ON env-class folders
│   │       └── ask: restrict which roles it may grant with a conditional binding [verify]
│   ├── sa-api-enabler
│   │   └── roles/serviceusage.serviceUsageAdmin     ON env-class folders
│   ├── sa-network-attacher
│   │   └── roles/compute.xpnAdmin (Shared VPC Admin) ON the folder holding host projects
│   ├── sa-logging
│   │   └── roles/logging.configWriter               ON env-class folders
│   ├── sa-verifier (read-only, used by posture checks)
│   │   ├── roles/orgpolicy.policyViewer            ON org
│   │   ├── roles/iam.securityReviewer              ON env-class folders
│   │   └── roles/cloudasset.viewer                 ON env-class folders
│   └── NOT requested: organizationAdmin, owner, editor, orgpolicy.policyAdmin, iam.denyAdmin
│
├── B. BILLING ADMINISTRATORS
│   └── sa-billing-linker
│       ├── roles/billing.user                       ON each billing account listed in tenant records
│       └── roles/billing.projectManager             ON env-class folders (project side of the link)
│           └── NOT requested: billing.admin
│
├── C. SECURITY TEAM
│   ├── They keep (not delegated): deny policies, org policies, perimeter enforcement approval
│   ├── sa-perimeter-manager
│   │   └── roles/accesscontextmanager.policyEditor  ON scoped access policy per class folder
│   │       └── changes still need security approval in the pipeline
│   ├── sa-pam-manager
│   │   └── Privileged Access Manager admin role       ON env-class folders [verify role name]
│   └── sa-kms (if keys are platform-created)
│       └── key admin on the key project only; never on workload projects
│
└── D. INSIDE THE PLATFORM PROJECT (you manage)
    ├── Workload Identity Federation pool + provider for your CI / API runtime
    ├── roles/iam.serviceAccountTokenCreator: CI principal → each sa-* above (impersonation)
    ├── Terraform state bucket: roles/storage.objectAdmin for sa-terraform-* only
    └── No service-account keys, ever
```

| Service account | Role | Scope | Granted by | Why |
| --- | --- | --- | --- | --- |
| sa-project-factory | Project Creator | Each env-class folder | Org admin | Create projects without org-wide rights |
| sa-iam-binder | Project IAM Admin | Env-class folders | Org admin | Apply baseline IAM in new projects |
| sa-api-enabler | Service Usage Admin | Env-class folders | Org admin | Enable only the APIs an env type needs |
| sa-network-attacher | Shared VPC Admin | Host-project folder | Org admin | Attach service projects to Shared VPC |
| sa-logging | Logs Configuration Writer | Env-class folders | Org admin | Audit sinks to locked buckets |
| sa-verifier | Org Policy Viewer, Security Reviewer, Cloud Asset Viewer | Org / folders | Org admin | Posture checks, read-only |
| sa-billing-linker | Billing Account User + Project Billing Manager | Billing accounts + folders | Billing admin | Link billing per tenant record |
| sa-perimeter-manager | Access Context Manager Editor | Scoped access policies | Security | Render approved perimeter rules |
| sa-pam-manager | PAM admin | Env-class folders | Security | Create JIT entitlements |

### Email to request permissions

One email per owner group; send each the part that applies. Replace the bracketed values from your registry before sending.

```text
Subject: Access request — environment platform service accounts (least privilege)

Hi [owner group],

I'm the core developer of the [platform name] environment platform for [project/agency].
The platform creates and manages Google Cloud environments through APIs only, using
separate service accounts per function. I'm requesting narrow roles on specific folders
and billing accounts — no organization-wide admin, owner or editor roles.

Requested grants (identity → role → scope):
[paste the rows for your group from the table]

What we will not request: Organization Administrator, Owner, Editor, Billing Account
Administrator, Organization Policy Administrator, Deny Admin.

Controls on our side:
- No service-account keys; access via Workload Identity Federation and impersonation
- All changes through reviewed Terraform and audited API calls
- Deny policies and org policies remain owned by your team
- Every action logged to [audit bucket]; quarterly access review with you

Also needed from your side (one-time):
- Folders: [prod-class, nonprod-class, preview-class, platform] under [org]
- Org policies on those folders: allowed regions [from B-1], no SA keys, no external IPs
- Confirmation of billing accounts per tenant

Could you confirm by [date], or tell me which grants need a different scope?

Thanks,
[name], [role], [contact]
```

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

## Invariants

Fifteen invariants; EM-01 to EM-05 are the security boundary, and a breach of any of them is a SEV-1.

| ID | Invariant | Enforce | Detect | Production handling |
| --- | --- | --- | --- | --- |
| EM-01 | No path from nonprod to prod data planes | No peering or routes between classes; separate perimeters; deny egress rules | Flow logs and perimeter logs for cross-class attempts | PAGE security; block; investigate source identity |
| EM-02 | Cross-env access exists only as a registered, approved, unexpired flow | Flows rendered from registry into perimeter rules, IAM and mesh policy | Rendered controls diffed against live config | PAGE security on unregistered rule; remove |
| EM-03 | Inter-region traffic uses internal addresses and mTLS | No external IPs (org policy); mesh STRICT; cross-region service entries only | External-IP VMs or plaintext connections | PAGE platform |
| EM-04 | Resources exist only in regions allowed for their env class | Resource-location org policy per class folder | Asset inventory location scan | PAGE security; remediate |
| EM-05 | No standing prod write for humans; elevated access is PAM-time-bound | Deny policy on prod folder + PAM entitlements | Standing privileged bindings report | TICKET security; convert to PAM |
| EM-06 | Factory and platform identities hold only function-scoped rights | Separate identities per function; no Owner | IAM scan of platform identities | PAGE security if Owner or org-wide roles found |
| EM-07 | No service-account keys | Org policy constraints | Key inventory (target 0) | PAGE security |
| EM-08 | No environment value is hardcoded | Renderer resolves from registry; CI scan; admission check | Scan findings | Block merge; TICKET owner |
| EM-09 | An adopted project runs nothing new until audit passes | Quarantine state + deny policy | Workloads deployed in ADOPTING state | Block; re-audit |
| EM-10 | Every project ID is generated, never reused, never sensitive | ID generator; registry of retired IDs | Duplicate or meaningful IDs | Reject at API |
| EM-11 | Nonprod holds no production data (pending Q-06) | Synthetic seeds only; no prod→nonprod flow kind | Data classification scan in nonprod | PAGE security |
| EM-12 | Ephemeral environments always expire; static never auto-delete | TTL clamp; reaper; class.ttl\_max | Previews past reap\_at (target 0) | Reaper retry; PAGE if stuck |
| EM-13 | Perimeter changes are tested in dry-run before enforcement | Change pipeline requires dry-run soak | Enforced change without dry-run record | Revert |
| EM-14 | Promotion moves digests only, with registry-defined gates | Promotion API | Deploys to a class not via promotion | Block; audit |
| EM-15 | Every create, adopt, flow, grant and promotion is attributable | User identity carried end to end; audit sink | Actions attributed only to service identity | TICKET platform |

### Invariants — permissions, Terraform and REST

Twelve more invariants added with the Terraform and REST-only design; EM-16 and EM-17 prevent the most common way IaC platforms lose control: two writers on one resource.

| ID | Invariant | Enforce | Detect | Production handling |
| --- | --- | --- | --- | --- |
| EM-16 | One writer per resource type (Terraform, Argo CD, or runtime API — never two) | Ownership table in registry; plan checks reject resources owned elsewhere | Audit-log writes to Terraform-owned resources by non-Terraform identities | PAGE platform; revert or codify in Terraform |
| EM-17 | No direct write calls to Terraform-owned resources outside break-glass | API identities lack write roles on those types; break-glass identity separate | Write calls without incident ID | PAGE security |
| EM-18 | Terraform applies exactly the approved plan | Saved plan file; approval bound to plan hash | Apply without matching approved plan | Block pipeline |
| EM-19 | Project IAM is additive in Terraform, never authoritative | Plan check rejects authoritative project IAM policy resources | Plan JSON scan | Block plan |
| EM-20 | One state per stack; locked; versioned; encrypted with your key | Backend config generated from registry | State bucket config scan | PAGE platform on change |
| EM-21 | Only the stack's own Terraform identity can read its state | Bucket IAM per prefix | State read by other principals | PAGE security |
| EM-22 | No service-account keys in any runner, script or pipeline | Org policy + WIF + impersonation only | Key inventory; key-shaped strings in repos | PAGE security |
| EM-23 | Every function service account holds only its listed roles on its listed scopes | Grants from the permission table, reviewed quarterly | IAM diff vs permission table | TICKET security |
| EM-24 | Tokens are short-lived and never logged or written to argv | Header-file / stdin pattern; log scrubbing | Token patterns in logs | PAGE security; rotate |
| EM-25 | Generated Terraform is never hand-edited | Bot-only CODEOWNERS on generated paths | Human commits on generated paths | Block merge |
| EM-26 | Drift between state and reality is found within `cfg.drift.interval` | Scheduled read-only plan | Plan exit code 2 | TICKET; PAGE if security-relevant |
| EM-27 | Every requested permission has an owner, a reason and a review date | Permission table in registry | Grants missing from table | TICKET security |

## Critical edge cases

Fifteen cases, then trees for the six that most often break isolation.

| # | Edge case | Handling |
| --- | --- | --- |
| EC-E01 | Project create succeeds, billing link fails | Project exists unbilled; retry billing link idempotently; never deploy until linked |
| EC-E02 | Generated project ID collides or was used before | Regenerate; ID can never be reused even after deletion |
| EC-E03 | Adopted project has users bound directly or keys | ADOPTION\_BLOCKED; owner remediates; re-audit |
| EC-E04 | Adopted project already in another perimeter | A project can be in only one perimeter; move needs security approval and dry-run |
| EC-E05 | Region added to an environment later | Must be in class.allowed\_regions; new network attachment and keys in that region; data class check |
| EC-E06 | Cross-env flow expires during a running job | Requests fail closed; owner warned before expiry `cfg.flow.warn` |
| EC-E07 | PR reopened while teardown runs | Same key blocked in TEARING\_DOWN; recreate queued after RETIRED |
| EC-E08 | Preview extension beyond max TTL | Refused; promote to static class with approvals |
| EC-E09 | Two environments request overlapping CIDRs | IP service allocates from registry ranges atomically; conflict impossible by construction |
| EC-E10 | Promotion during a freeze | Rejected unless emergency path with two PAM approvals |
| EC-E11 | Workload config points at another env's endpoint | Renderer and admission reject; egress blocked at runtime |
| EC-E12 | Perimeter change blocks a legitimate service | Caught in dry-run; if enforced already, revert via pipeline |
| EC-E13 | Org policy inherited differently than expected (override at project) | Verify effective policy per project at baseline; deny project-level overrides by deny policy |
| EC-E14 | Project deletion requested by mistake | 30-day restore window; deny policy limits who can delete |
| EC-E15 | Agency-to-agency data sharing request (Q-01) | Separate perimeters; flow kind needs data-sharing approval and named data class |

```text
EC-E03 — ADOPTING AN EXISTING PROJECT WITH UNKNOWN IAM
Trigger: POST /v1/environments mode=adopt
├── Quarantine: deny policy blocks IAM changes except platform; perimeter dry-run on
├── Audit IAM
│   ├── Primitive roles (Owner/Editor) on any principal?            ──> finding
│   ├── Individual users bound (not groups)?                        ──> finding
│   ├── External / non-org principals?                              ──> finding
│   └── Service-account keys present?                               ──> finding
├── Audit resources
│   ├── Outside allowed regions?  public buckets?  external IPs?   ──> findings
├── Findings == 0?
│   ├── YES ──> baseline ──> verify ──> READY
│   └── NO  ──> ADOPTION_BLOCKED + report to owner ──> remediate ──> re-audit
└── Never: silently delete existing resources or bindings during adoption
```

```text
EC-E05 — ADDING A REGION TO A RUNNING ENVIRONMENT
Trigger: PATCH /v1/environments/{id} regions += R
├── R ∈ class.allowed_regions?                                  NO ──> 422
├── Data classes in this env allowed to be stored/processed in R?  NO ──> 422
├── Keys exist in R (regional keys can't be moved later)?        NO ──> create first
├── Network: subnet allocated in R from registry ranges; Shared VPC attach
├── Perimeter: same project, no change needed (perimeter is per project)
├── Mesh: cross-region service entries; mTLS STRICT
└── Cluster API creates regional cluster in R ──> verify ──> READY
```

```text
EC-E06 — CROSS-ENVIRONMENT FLOW LIFECYCLE
Trigger: POST /v1/flows {source, target, kind, services, methods, identities, expires_at}
├── Kind allowed for this class pair?                            NO ──> 422
│   └── nonprod → prod data plane is never allowed
├── Approvals: target owner + security (registry roles)
├── Render: perimeter rule (dry-run) → soak → enforce; IAM with expiry; mesh allow
├── Before expiry: warn owner at cfg.flow.warn
└── Expiry or revoke: remove all three rendered controls together; verify removed
```

```text
EC-E07 — PREVIEW REOPEN DURING TEARDOWN
Trigger: PR reopened
├── Preview key state == TEARING_DOWN?
│   ├── YES ──> queue create; wait for RETIRED (no namespace reuse mid-delete)
│   └── NO  ──> create normally
└── Uses ledger state + fencing, not a TTL lock
```

```text
EC-E11 — CONFIG POINTING AT ANOTHER ENVIRONMENT
Trigger: render or admission
├── Value matches a project ID, CIDR or hostname owned by a different env?
│   ├── YES ──> registered CrossEnvFlow covers it?
│   │   ├── YES ──> allow
│   │   └── NO  ──> fail render / deny admission + alert
│   └── NO  ──> allow
└── Runtime backstop: egress to other env ranges blocked without flow
```

```text
EC-E12 — PERIMETER CHANGE BREAKS A SERVICE
Trigger: perimeter config change
├── Apply in dry-run ──> soak cfg.perimeter.soak ──> read violation logs
├── Violations from legitimate callers?
│   ├── YES ──> add precise ingress/egress rule or register a flow ──> re-soak
│   └── NO  ──> enforce
└── Enforced change causing outage ──> revert via pipeline; post-review
```

### Edge cases — permissions, Terraform and REST

| # | Edge case | Handling |
| --- | --- | --- |
| EC-E16 | A requested role is granted at org level instead of folder | Verifier flags scope mismatch; ask owner to move it; don't use it until fixed |
| EC-E17 | IAM change takes minutes to propagate after a grant | Retries on 403 with bounded backoff during bootstrap only; never loop forever |
| EC-E18 | Two pipelines plan the same stack | State lock: second waits or fails; plans are per stack, never shared |
| EC-E19 | Approved plan is stale (state changed since plan) | Apply fails on saved plan; re-plan and re-approve |
| EC-E20 | Someone changes a Terraform-owned resource in the console | Drift detected; writer identified; revert by apply or codify |
| EC-E21 | setIamPolicy returns 409 (etag mismatch) | Re-read, re-apply change, retry; never resend the stale policy |
| EC-E22 | batchEnable includes one invalid service | Whole batch fails, nothing enabled; fix list from registry; retry |
| EC-E23 | Project creation operation never completes | Poll with deadline; ledger holds operation name; resume polling after restart |
| EC-E24 | Terraform state bucket unavailable | No plans or applies; environments keep running; incident; never fall back to local state |
| EC-E25 | Adopted project has resources Terraform would delete on import | Plan shows destroy → blocked; adjust import scope or leave resource unmanaged and documented |
| EC-E26 | Token expires mid-apply | Lifetime set above apply deadline but below `cfg.token.lifetime` max; job fails cleanly; state lock released or force-unlocked by runbook |
| EC-E27 | Permission owner leaves organization | Grants are to service accounts, not people; owner group updated in registry |

```text
EC-E20 — CONSOLE / MANUAL CHANGE ON A TERRAFORM-OWNED RESOURCE
Trigger: drift plan exit code 2, or audit log write by non-Terraform principal
├── Identify principal and change (audit log)
├── Security-relevant (IAM, perimeter, firewall, org policy)?
│   ├── YES ──> PAGE security; treat as potential intrusion until explained
│   └── NO  ──> TICKET owner
├── Change should stay?
│   ├── YES ──> codify via Environment API → generated Terraform → plan shows no change
│   └── NO  ──> apply current Terraform to revert
└── Remove the write permission that allowed it
```

```text
EC-E21 — CONCURRENT IAM CHANGE (etag conflict)
Trigger: setIamPolicy returns 409 ABORTED
├── Re-read policy (getIamPolicy, version 3) ──> new etag
├── Re-apply only our intended delta (add/remove specific members)
├── Retry with backoff + jitter, up to cfg.rest.max_attempts
└── Still conflicting ──> stop; alert (someone else is writing this policy → EM-16 breach)
```

```text
EC-E24 — TERRAFORM STATE UNAVAILABLE
Trigger: init / plan fails reading backend
├── Running environments unaffected (state is not in the data path)
├── Block all plans/applies for affected stacks
├── Check: bucket deleted, IAM changed, KMS key disabled?
│   ├── KMS key disabled ──> state unreadable until re-enabled (keys must never be destroyed)
│   ├── Object deleted   ──> restore previous version (versioning on)
│   └── IAM changed      ──> restore stack identity's access
└── Never: local state, or recreating state from scratch over live resources
```

```text
EC-E25 — ADOPTION IMPORT WOULD DESTROY
Trigger: adoption plan shows destroy or replace
├── Block apply
├── Resource needed by tenant?
│   ├── YES ──> adjust generated config to match reality, or exclude from management
│   └── NO  ──> retention decision first; only then a destroy plan with approvals
└── Re-plan until only baseline additions remain
```

## Critical failure points

Twelve failures, ordered by blast radius.

| # | Failure | Impact | Handling | Detection |
| --- | --- | --- | --- | --- |
| CF-E01 | Factory identity compromised | Attacker creates projects or reaches every env | Function-scoped identities; no Owner; deny policies on prod folder; PAM for factory admins | Factory actions outside registry requests |
| CF-E02 | Unregistered cross-env rule added by hand | Silent path between envs | Rendered-vs-live diff; deny policy on perimeter edits except perimeter-manager | Diff alert |
| CF-E03 | Org policy not inherited as expected | Resources in wrong region, external IPs allowed | Effective-policy check at baseline and daily | Posture scan |
| CF-E04 | Registry returns wrong values (bug or tampering) | Env wired to another env's resources | Signed, versioned registry responses; renderer cross-checks ownership | Render failures; ownership mismatch alerts |
| CF-E05 | Perimeter enforced without dry-run | Production services blocked | EM-13 pipeline rule | Violation spike after change |
| CF-E06 | External IP path used between regions | Unencrypted inter-region traffic | No external IPs; internal routing only | External IP inventory (target 0) |
| CF-E07 | Reaper down | Expired previews keep running | Reaper HA; alert on previews past reap\_at | Count past reap\_at |
| CF-E08 | Adopted project activated before audit | Unknown IAM inside the boundary | Quarantine state enforced by deny policy | Workloads in ADOPTING |
| CF-E09 | Project deleted with data still needed | Data loss after 30 days, or sooner for some services | Retention decision before shutdown; deny policy on delete | Shutdown without retention record |
| CF-E10 | Billing link missing or wrong account | Spend on wrong account; possible service suspension | Billing account from tenant record; lock link | Billing association audit |
| CF-E11 | PAM unavailable during incident | No elevated access | Break-glass identity with two-person rule | Break-glass use alert |
| CF-E12 | Flow expiry breaks a production dependency | Outage at expiry | Warnings before expiry; renewal path | Flows expiring within `cfg.flow.warn` |

## Production handling

The security boundary is checked continuously, not only at creation: drift in IAM, perimeters, regions or flows is treated as an incident.

### SLIs (targets are `cfg.*`)

| SLI | Target |
| --- | --- |
| Request → READY (static env) | ≤ `cfg.env.ready_static` |
| Request → READY (preview) | ≤ `cfg.env.ready_preview` |
| Rendered-vs-live drift (flows, perimeters, IAM) | 0 |
| Resources outside allowed regions | 0 |
| Standing privileged prod bindings | 0 |
| Service-account keys | 0 |
| Previews past reap\_at | 0 |
| Adoptions blocked with open findings older than `cfg.adopt.sla` | 0 |

### Alerts

- **PAGE security:** cross-class traffic attempt; unregistered perimeter or IAM rule; resource in disallowed region; key created; break-glass used; factory identity acting outside a request.
- **PAGE platform:** env creation stuck past `cfg.env.stuck`; reaper failing; external-IP resource found; registry signature failure.
- **TICKET:** flow expiring within `cfg.flow.warn`; IAM Recommender excess-permission findings; adoption findings.

```text
RUNBOOK TREE — DRIFT DETECTED
Trigger: rendered config ≠ live config
├── Which control? (perimeter rule · IAM binding · mesh policy · org policy)
├── Who changed it? (audit log principal)
│   ├── Platform identity via pipeline ──> registry bug; fix registry, re-render
│   ├── Human with PAM grant           ──> check justification; revert unless registered
│   └── Unknown / unexpected principal  ──> SEV-1 security; revert; rotate; investigate
├── Did the drift open a cross-env or cross-class path?
│   ├── YES ──> review flow logs for use during drift window; evidence record
│   └── NO  ──> revert and close
└── Re-render and verify zero drift
```

```text
RUNBOOK TREE — ENVIRONMENT STUCK IN PROVISIONING
Trigger: state not READY after cfg.env.stuck
├── Read ledger: last completed step
├── Step failed on quota / billing / API enablement?
│   ├── YES ──> fix cause; resume from that step (idempotent)
│   └── NO  ──> continue
├── Posture verify failed?
│   └── YES ──> show diff; fix baseline; re-verify (never mark READY manually)
└── Unrecoverable ──> retire cleanly; new request
```

### Cadence and ownership

- **Daily:** drift, region, key and external-IP scans; reaper report.
- **Weekly:** flow expiry review; adoption backlog.
- **Monthly:** IAM Recommender review; PAM entitlement review; perimeter dry-run review.
- **Quarterly:** cross-env penetration test (nonprod → prod attempts); break-glass drill.
- **Owners:** platform (API, factory, registry, reaper), security (perimeters, deny policies, flows, PAM), tenants (their environments and flow requests).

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

## Roadmap and go-live gates

The security boundary ships before any self-service; the template's "virtual environments via header routing" phase is left out, because sharing one runtime between environments weakens exactly the isolation this design depends on.

```text
ENVIRONMENT MANAGEMENT — ROADMAP TREE (exit gates, no dates)
│
├── PHASE 0 — BOUNDARY FIRST [P0]
│   ├── Folders per env class; org policies (regions, no keys, no external IPs)
│   ├── Deny policies on prod and nonprod folders; PAM entitlements
│   ├── Perimeters per class in dry-run, then enforced
│   ├── Shared VPC hosts per class and region set; no inter-class routes
│   └── EXIT: nonprod → prod penetration test fails at network, perimeter and IAM layers
│
├── PHASE 1 — REGISTRY & FACTORY [P0]
│   ├── Registry API (classes, types, environments) with versioning
│   ├── Project factory: create + adopt (quarantine, audit), billing link, baseline, verify
│   ├── Function-scoped platform identities; no Owner anywhere
│   └── EXIT: static env from scratch and an adopted project both reach READY with zero posture findings
│
├── PHASE 2 — DYNAMIC CONFIG & PROMOTION [P0]
│   ├── Renderer resolving all env values; hardcoding scans in CI and admission
│   ├── Promotion API with registry-defined gates and emergency path
│   └── EXIT: same digest promoted dev → staging → prod with zero env-specific literals in repos
│
├── PHASE 3 — CROSS-ENV FLOWS & MULTI-REGION [P1]
│   ├── Flow API rendering perimeter rules, IAM and mesh policy together, with expiry
│   ├── Add-region workflow (keys, subnets, clusters, cross-region mTLS)
│   └── EXIT: flow revoke removes all three controls; inter-region traffic verified internal + mTLS
│
└── PHASE 4 — PREVIEWS [P1]
    ├── Preview namespaces with TTL clamp, reaper, DNS-first teardown, identity-aware access
    └── EXIT: reopen-during-teardown drill and reaper-down drill pass
```

**Go-live gates**

- [ ] Q-01 to Q-04 answered in writing; Q-05 to Q-13 confirmed or overridden
- [ ] EM-01 to EM-15 enforced with detection
- [ ] Nonprod → prod penetration test passed
- [ ] Adoption of one real existing project completed end to end

## Sources checked

| Claim used in this doc | Source |
| --- | --- |
| Project IDs are permanent, 6–30 chars, never reusable even after deletion; don't put sensitive data in IDs; create needs `resourcemanager.projects.create` | [Resource Manager: Create projects](https://docs.cloud.google.com/resource-manager/docs/creating-managing-projects) |
| `projects.create` needs permission on the parent and doesn't attach billing | [Resource Manager API: projects.create](https://cloud.google.com/resource-manager/reference/rest/v1/projects/create) |
| Linking billing needs `billing.resourceAssociations.create` on the billing account and billing-assignment permission on the project; links can be locked | [Cloud Billing: Modify project billing](https://support.google.com/cloud/answer/6293499) |
| Shutdown leaves a 30-day DELETE\_REQUESTED window; some services delete data sooner | [Resource Manager: Delete and restore projects](https://docs.cloud.google.com/resource-manager/docs/delete-restore-projects) |
| Deny policies attach to org, folder or project and are inherited | [IAM: Deny policies](https://docs.cloud.google.com/iam/docs/deny-overview) |
| New orgs enforce no-key constraints by default; PAM is GA | [IAM release notes](https://docs.cloud.google.com/iam/docs/release-notes) |
| Deny policies plus PAM for exceptions; org policies as preventive guardrails | [Google Cloud blog: IAM Deny and Org Policies](https://cloud.google.com/blog/products/identity-security/just-say-no-build-defense-in-depth-with-iam-deny-and-org-policies) |
| A project can be in one perimeter; cross-perimeter needs ingress/egress rules; dry-run logs without blocking | [VPC Service Controls: Service perimeters](https://docs.cloud.google.com/vpc-service-controls/docs/service-perimeters) |
| Keep perimeter designs simple; avoid multiple bridges; no route to the non-restricted VIP | [VPC Service Controls: Architect perimeters](https://docs.cloud.google.com/vpc-service-controls/docs/architect-perimeters) |
| VM-to-VM traffic within and across peered VPCs is encrypted; external-IP VM connections aren't automatically encrypted | [Google Cloud: Encryption in transit](https://docs.cloud.google.com/security/encryption-in-transit) |

**Added with the permissions, Terraform and REST sections.**

| Claim used in this doc | Source |
| --- | --- |
| `generateAccessToken` endpoint on iamcredentials.googleapis.com; disabling that API disables IAM API | [IAM Credentials API reference](https://docs.cloud.google.com/iam/docs/reference/credentials/rest) |
| Impersonation needs Service Account Token Creator on the target account | [IAM: Create short-lived credentials](https://docs.cloud.google.com/iam/docs/create-short-lived-credentials-direct) |
| STS token exchange endpoint and request fields for Workload Identity Federation | [Example STS exchange (gist)](https://gist.github.com/wvanderdeijl/28c736b55f7977baae1cf5d3f9aee377) |
| batchEnable is atomic, project-number parent, maximum 20 services, minimum 2 | [Service Usage: services.batchEnable](https://docs.cloud.google.com/service-usage/docs/reference/rest/v1beta1/services/batchEnable) |
| IAM read-modify-write with etag; 409 ABORTED on conflict; re-read rather than resend | [Update IAM policies using optimistic concurrency](https://docs.cloud.google.com/swift/optimistic-concurrency-control-iam) |
| Role names: Project Creator, Billing Account User, Org Policy Admin, Shared VPC Admin, Logs Configuration Writer | [Recommended IAM groups](https://docs.cloud.google.com/docs/security/security-best-practices-genai/recommended-iam-groups) |
| Shared VPC Admin granted at org or folder holding host projects | [IAM roles for networking job functions](https://docs.cloud.google.com/iam/docs/job-functions/networking) |
| Access Context Manager Admin / Editor / Reader roles | [VPC Service Controls: Access control with IAM](https://docs.cloud.google.com/vpc-service-controls/docs/access-control) |
| GCS backend supports state locking, versioning recommended, KMS key option, accepts an access token | [Terraform: gcs backend](https://developer.hashicorp.com/terraform/language/backend/gcs) |