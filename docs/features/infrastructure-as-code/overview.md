# Infrastructure as Code — Multi-Cloud (AWS + Google Cloud), Cost-First

Dec 4, 2026 · @Chief

## Doubts I need answered

Fourteen doubts. Q-C01 to Q-C04 change the shape of the whole system; the rest change defaults.

| # | Doubt | Why it matters | Provisional default used in this doc |
| --- | --- | --- | --- |
| Q-C01 | "For users" — do we create cloud resources in **our** AWS/Google accounts for tenants, or in **the tenant's own** accounts? | Decides who pays, who owns data, and what access we need in someone else's account | Our accounts by default; tenant-owned accounts supported as an adopt mode with a narrow cross-account role |
| Q-C02 | Is AWS allowed by the government regime (B-1), and in which regions? | Two clouds double the residency and audit surface | AWS regions read from registry; nothing created until B-1 names them |
| Q-C03 | Terraform or OpenTofu? | Licensing and features differ since 2023; government procurement may care | Engine pinned per stack in registry; design works for both |
| Q-C04 | Does AWS Organizations exist with an organization management account we can request from? | Account vending and guardrails (SCPs/RCPs) need it | Organization exists; we get one OU per environment class |
| Q-C05 | Who pays: one billing per cloud for the platform, or per tenant? | Cost allocation and chargeback | Per tenant account/project, linked to the tenant record |
| Q-C06 | Which resource types may tenants request in phase 1? | Module catalog size, policy work, cost risk | Small catalog: networks, buckets, managed databases, queues, clusters |
| Q-C07 | Are cost targets fixed (budget per tenant) or advisory? | Decides if a cost gate blocks or warns | Blocks above budget headroom; approval to exceed |
| Q-C08 | May we use spot/preemptible capacity and committed-use discounts? | Big savings, but risk and long commitments | Spot only for tolerant classes; commitments decided centrally, quarterly |
| Q-C09 | Is a cost-estimation tool (e.g. Infracost) allowed, or must estimates come from cloud pricing APIs only? | Accuracy vs dependency | Pricing APIs as source of truth; an estimator optional |
| Q-C10 | Who approves destructive plans on data-bearing resources? | Data loss prevention | Data owner + security, two people, never the requester |
| Q-C11 | Can resources be created in the console at all, or API only? | Drift volume and import work | API only; console read-only except break-glass |
| Q-C12 | How long must state history and plan logs be kept? | State and plans contain sensitive values and are evidence | Versioned, encrypted, retained per B-1 |
| Q-C13 | Is cross-cloud networking needed (AWS ↔ Google private links)? | Expensive egress and security boundary | No; each cloud self-contained unless a registered flow says otherwise |
| Q-C14 | Will tenants write their own Terraform, or only fill our module inputs? | Free-form code is the largest security and cost risk | Module inputs only; no tenant-written providers or code |

## Pending selections

Fourteen decisions. D-IAC-OWNER and D-IAC-ENGINE set the frame; D-COST-GATE decides whether cost saving is enforced or merely reported.

| ID | Decision | Options | Provisional default | Decider |
| --- | --- | --- | --- | --- |
| D-IAC-OWNER | Whose cloud accounts hold tenant resources | Our accounts · tenant accounts · both | Our accounts; tenant-owned accounts as adopt mode | Escalate (Q-C01) |
| D-IAC-ENGINE | Engine | Terraform (BSL licence since 2023) · OpenTofu (open licence) | Pinned per stack in registry; one engine fleet-wide to start | Escalate (procurement) |
| D-IAC-RUNNER | Where plans/applies run | CI runners · dedicated runner service on GKE · managed service | Dedicated runner service on GKE, ephemeral pod per run | Core developer |
| D-IAC-AWSORG | AWS account structure | One account per tenant per env · shared accounts with tags | Account per tenant per env class, vended into an OU per class | Core developer (after Q-C04) |
| D-IAC-GCPORG | Google project structure | From Environment Management doc | Project per tenant per env | Settled |
| D-IAC-STATE | State backend per cloud | Each cloud's own object store · one store for both | S3 for AWS stacks, GCS for Google stacks; state never crosses clouds | Core developer |
| D-IAC-MODULES | What tenants can request | Free-form Terraform · platform modules with inputs only | Platform modules only, versioned, inputs validated (Q-C14) | Core developer |
| D-COST-GATE | Cost gate behaviour | Report only · block above budget headroom · block above per-change threshold | Block above tenant headroom; approval to exceed; per-change threshold from registry | Escalate (budget role) |
| D-COST-EST | Cost estimate source | Cloud pricing APIs · estimator tool · both | Pricing APIs authoritative; estimator for usage-based guesses | Core developer |
| D-COST-DEFAULTS | Default sizes and classes | Generous · smallest viable with upgrade path | Smallest viable per module; upgrades need justification | Core developer + budget role |
| D-COST-SPOT | Spot / preemptible use | Never · tolerant classes · everywhere | Tolerant classes only (batch, CI, dev) | Core developer |
| D-COST-COMMIT | Commitments (savings plans, CUDs, reservations) | None · central, quarterly · per tenant | Central, reviewed quarterly on steady baseline only | Escalate (finance) |
| D-COST-TTL | Auto-expiry of nonprod resources | None · TTL on nonprod · schedules | TTL on preview/dev; office-hours schedules for nonprod compute | Core developer + tenant |
| D-IAC-POLICY | Plan policy engine | Built-in checks · OPA/Conftest · Sentinel | Policy as code on plan JSON, engine-neutral (OPA-style) | Core developer |

## Business tree

The IaC engine exists to give tenants cloud resources in AWS and Google Cloud without them touching either cloud, at the lowest cost that still meets their tier — and never at the expense of security or data.

```text
MULTI-CLOUD IaC — BUSINESS TREE
│
├── 1. PURPOSE & VALUE
│   ├── Tenants ask for outcomes (a database, a bucket, a queue); the platform builds them
│   ├── Same request shape for AWS and Google Cloud; cloud chosen by policy or tenant
│   ├── Cheapest compliant option by default; more only with justification
│   ├── Every change reviewed as a plan with its cost before it happens
│   └── Nothing created outside code; nothing destroyed by accident
│
├── 2. ACTORS & WHAT THEY OWN
│   ├── Tenant / service owner → requests via API; approves own non-destructive changes
│   ├── Budget role → tenant budgets, cost gate thresholds, overrun approvals
│   ├── Data owner + security → approve destructive changes to data-bearing resources
│   ├── Platform team (core developer) → modules, runners, state, policies, cost engine
│   ├── Cloud org admins (AWS + Google) → accounts/projects, guardrails, billing
│   └── Finance → commitments (savings plans, committed use), invoices
│
├── 3. OFFERINGS
│   ├── Module catalog: network, bucket, managed database, queue, cluster, cache …
│   ├── Plan preview with cost delta and policy result (no change made)
│   ├── Approved apply with audit trail
│   ├── Savings: right-size proposals, nonprod schedules, idle cleanup, spot for tolerant work
│   └── Drift detection and import of unmanaged resources
│
├── 4. BUSINESS RULES
│   ├── Tenants fill module inputs; they never write providers or raw resources
│   ├── Every resource tagged/labelled with owner, cost center, env, request ID
│   ├── No change applies without a plan, a cost estimate and policy pass
│   ├── Above budget headroom → approval; destructive on data → two approvers
│   ├── No long-lived cloud credentials anywhere
│   └── Savings actions never delete data or weaken security
│
├── 5. LIFECYCLE
│   ├── Request → validate inputs → generate config → plan → policy + cost gate
│   ├── Approve → apply saved plan → verify → tag/label checks
│   ├── Operate → drift checks, cost tracking, right-size and schedule proposals
│   └── Retire → data retention decision → destroy plan → approvals → apply
│
├── 6. BUSINESS RISKS
│   ├── Plan destroys a production database (rename, refactor, provider upgrade)
│   ├── State loss or corruption → platform forgets what it owns
│   ├── Runner credentials stolen → attacker owns both clouds
│   ├── Cost blowout from defaults, forgotten nonprod, or cross-cloud egress
│   └── Untagged spend nobody can attribute
│
└── 7. KPIs
    ├── Spend per tenant vs budget; realised savings vs proposed
    ├── Untagged / unlabelled spend (target 0)
    ├── Plans blocked by policy or cost gate (and why)
    ├── Destructive changes on data without two approvals (target 0)
    └── Drift findings open longer than cfg.drift.sla (target 0)
```

## At a glance

One pipeline serves both clouds; the cloud only matters at apply time, and each apply touches exactly one account or project.

&#91;embedded content: request to apply, across both clouds\]

The cost gate sits before approval on purpose: approvers see the price of the change, not just its shape.

## Multi-cloud architecture

Each cloud is a separate blast radius: separate stacks, separate state stores, separate runner identities. A single stack never spans both clouds, so one bad plan or one stolen credential can only ever touch one cloud and one tenant environment.

```text
MULTI-CLOUD IaC — STRUCTURE (all names and IDs from registry)
│
├── MODULE CATALOG (platform-owned, versioned, signed tags)
│   ├── Abstract module: e.g. "postgres-database" with inputs {size_class, ha, backup_class, data_class}
│   ├── Cloud implementation: aws/postgres (RDS / Aurora) · gcp/postgres (Cloud SQL / AlloyDB)
│   ├── Size classes map to cheapest instance types meeting the class (table in registry)
│   ├── Secure defaults baked in: encryption with your key, private networking, deletion protection,
│   │   backups on, tags/labels required, no public endpoints
│   └── Provider versions pinned per module version; upgrades are module releases
│
├── STACKS (one state each)
│   ├── Key: cloud × tenant × env × stack-kind (e.g. aws/<tenant>/<env>/data)
│   ├── Stack kinds separate fast-changing from dangerous: network · data · compute · iam
│   │   └── "data" stacks have the strictest approvals and destroy guards
│   └── Generated as JSON config by the IaC API; never hand-edited
│
├── ACCOUNTS / PROJECTS
│   ├── AWS: account per tenant per env class, in an OU per class (vended via Organizations API)
│   ├── Google: project per tenant per env (Environment Management doc)
│   └── Platform accounts/projects hold runners, state, identity — no tenant workloads
│
├── STATE
│   ├── AWS stacks → S3 in a state account (versioned, KMS, native lockfile)
│   ├── Google stacks → GCS in the platform project (versioned, CMEK, locking)
│   └── Each stack's runner identity can read/write only its own state key/prefix
│
└── RUNNERS
    ├── Ephemeral pod per run on GKE; no shared filesystem between runs
    ├── Egress only to cloud APIs, state stores, module/provider mirrors
    ├── Provider binaries from an internal mirror with checksums (no internet fetch at run time)
    └── One runner identity per cloud × stack-kind × env class (never one god identity)
```

## Execution pipeline

Every change follows the same path in both clouds. Static scans on source catch obvious mistakes, but the real gate is policy evaluated on the plan JSON: it sees resolved values, the actual actions, and the cost.

```text
IaC RUN — DECISION TREE
Trigger: POST /v1/iac/requests {cloud, tenant, env, module, version, inputs}
│
├── 1. VALIDATE (no cloud calls)
│   ├── Module + version ACTIVE in catalog?                     NO ──> 422
│   ├── Inputs pass module schema (types, enums, size class)?   NO ──> 422 with field errors
│   ├── Cloud + region allowed for env class (B-1)?             NO ──> 422
│   ├── Requester owns tenant/env?                              NO ──> 403
│   └── Write intent to ledger (idempotency key)
│
├── 2. GENERATE
│   ├── Render stack JSON: module call + backend + provider config (all from registry)
│   ├── Commit to Git via API on branch; signed bot commit; PR opened
│   └── Static scan on generated config (misconfig rules) ── fail ──> block
│
├── 3. PLAN (ephemeral runner, short-lived cloud credentials)
│   ├── init (state backend for this stack only) → plan -out=plan.bin → show -json
│   ├── Plan failed? ──> classify (auth, quota, provider, config) ──> report; no retry storm
│   └── Store plan.bin + plan.json encrypted; hash recorded
│
├── 4. POLICY ON PLAN JSON
│   ├── Destroy or replace of data-bearing resource?          ──> DATA_DESTRUCTIVE (two approvers)
│   ├── Public exposure (public IP, 0.0.0.0/0, public bucket)? ──> block
│   ├── Encryption off or provider-managed key where your key is required? ──> block
│   ├── Missing owner / cost-center / env / request-ID tags or labels?     ──> block
│   ├── Region outside allowed list?                          ──> block
│   ├── IAM: wildcard actions/resources, admin roles, primitive roles? ──> block
│   └── Resources outside this stack's account/project?       ──> block
│
├── 5. COST GATE
│   ├── Monthly delta from pricing APIs (+ usage assumptions from module class)
│   ├── Delta > cfg.cost.change_threshold?                    ──> budget role approval
│   ├── Tenant projected spend > budget headroom?             ──> blocked until approved
│   ├── Cheaper equivalent exists (size class, storage tier, spot-eligible)? ──> suggestion attached
│   └── Cross-cloud or cross-region egress implied?           ──> flagged with estimate
│
├── 6. APPROVE
│   ├── Approvers from registry by change class (normal · cost · data-destructive · IAM)
│   ├── Approver ≠ requester; approval bound to plan hash; expires cfg.plan.max_age
│   └── Plan older than cfg.plan.max_age ──> re-plan
│
├── 7. APPLY
│   ├── Apply plan.bin exactly (never re-plan at apply)
│   ├── Error mid-apply ──> state saved by engine; run marked PARTIAL; no auto-retry of destroys
│   └── Success ──> outputs to API
│
└── 8. VERIFY
    ├── REST reads: resource exists, tags/labels present, encryption key correct, not public
    └── Cost tracking starts (tag keys active, labels exported)
```

## State management

State is the platform's memory of what it owns; losing or corrupting it is worse than an outage. Since Terraform 1.10 (and OpenTofu 1.10) the S3 backend can lock with a lock file using S3 conditional writes, and the DynamoDB lock option was deprecated in Terraform 1.11 — so new AWS stacks need no lock table. The GCS backend locks natively.

```text
STATE — PROTECTION TREE
│
├── STORAGE
│   ├── AWS: S3 bucket in state account · versioning ON · SSE-KMS with your key · use_lockfile = true
│   ├── Google: GCS bucket in platform project · versioning ON · CMEK
│   ├── Public access blocked; bucket policy denies non-TLS and other principals
│   └── Retention: object versions kept per B-1; deletion of versions needs break-glass
│
├── ACCESS
│   ├── Each runner identity: read/write only its stack's key (+ its .tflock)
│   ├── Drift checker: read-only on all state keys
│   └── Humans: no access; break-glass only
│
├── WRITE SAFETY (engine + platform checks)
│   ├── Engine refuses stale serial / different lineage on push
│   ├── Platform post-apply check:
│   │   ├── New state parses as JSON and is not empty?            NO ──> restore previous version, PAGE
│   │   ├── Resource count dropped by > cfg.state.max_drop without a destroy in plan? ──> PAGE
│   │   └── Lineage unchanged?                                   NO ──> PAGE
│   └── Every version's hash recorded in ledger with run ID
│
├── LOCKING
│   ├── One run per stack at a time; others queued by the API (not by racing for the lock)
│   ├── Lock held by a dead runner?
│   │   ├── Runner pod confirmed gone AND last apply status known? ──> force-unlock via runbook, audited
│   │   └── Status unknown ──> human review first (an apply may have half-finished)
│   └── Never force-unlock automatically on timeout alone
│
└── SENSITIVITY
    ├── State and plan files can contain secrets and resource details
    ├── Plan artifacts encrypted, short-retained, access-logged
    └── Secrets generated by modules go to secret stores, outputs marked sensitive
```

## Runner identity in AWS and Google Cloud

Runners live on GKE and hold no keys for either cloud. For Google they impersonate a stack-specific service account; for AWS they present a Google-signed ID token to AWS STS `AssumeRoleWithWebIdentity`, which needs no AWS credentials and no request signing. The AWS trust policy must pin the exact Google service account, because `accounts.google.com` is one issuer for every Google customer — the same multi-tenant trap as CI federation.

&#91;embedded content: runner credential paths to Google and AWS\]

```text
RUNNER CREDENTIALS — DECISION TREE
│
├── GOOGLE STACK
│   ├── Runner pod KSA → Workload Identity for GKE → runner GSA
│   ├── runner GSA has Token Creator on sa-tf-<cloud>-<kind>-<envclass> only
│   └── Access token ≤ 1 h → provider + GCS backend (access token, no key file)
│
└── AWS STACK
    ├── Runner pod gets a Google ID token from metadata server (audience from registry)
    ├── POST AssumeRoleWithWebIdentity (unsigned) → role tf-<kind>-<envclass> in target account
    │   └── Trust policy conditions (ALL required)
    │       ├── accounts.google.com:sub  == runner GSA unique ID (numeric, immutable)
    │       ├── accounts.google.com:aud  == runner GSA's authorized party
    │       └── accounts.google.com:oaud == audience from registry
    ├── Session duration ≤ cfg.aws.session_max; session name = run ID (shows in CloudTrail)
    ├── Session tags: tenant, env, run ID (usable in policy conditions)
    └── Role permissions boundary caps what the role can ever do in that account
```

```text
ROLE MATRIX (per cloud × stack kind × env class — never one shared admin role)
├── network  → VPC/subnets/routes/firewalls only
├── data     → databases, buckets, keys usage; no IAM writes
├── compute  → clusters, node groups/pools, instance templates
├── iam      → roles/bindings within the account/project, capped by boundary + deny
└── readonly → drift checks, cost reads, verification
```

## Cost-saving controls

Saving money is built into four points: what gets created (cheap defaults), whether it gets created (cost gate), how long it lives (TTL and schedules), and how it is paid for (commitments and spot). Attribution must work first, and it has a catch on AWS: user-defined cost allocation tags must be activated from the management account, can take up to 24 hours to appear and another 24 to activate, and count from activation onward unless a backfill is requested.

&#91;embedded content: cost levers and the attribution foundation\]

```text
COST CONTROLS — TREE
│
├── 1. ATTRIBUTION (prerequisite)
│   ├── AWS: tags owner, cost-center, env, tenant, request-id on every resource (policy-enforced)
│   │   ├── Tag keys activated in management account BEFORE first tenant (24 h + 24 h)
│   │   ├── Account tags also activated (account-per-tenant makes allocation exact)
│   │   └── Tag policies standardise values; SCP denies create without required tags
│   ├── Google: same keys as labels; GKE cost allocation on (Cost Allocation doc)
│   └── Untagged spend → platform cost center + ticket; target 0
│
├── 2. CHEAP BY DEFAULT (module design)
│   ├── Size classes map to smallest instance types meeting the class; registry table per cloud
│   ├── Storage: lifecycle rules to colder tiers by default; versions expire per data class
│   ├── Databases: HA only for tiers that need it; storage autoscaling with a cap
│   ├── Logs: retention per data class, not infinite by default (except audit, per B-1)
│   ├── Networking: private endpoints; avoid NAT/egress-heavy paths; no cross-cloud by default
│   └── ARM/efficient instance families where the workload supports them
│
├── 3. COST GATE (every plan)
│   ├── Estimated monthly delta + projected tenant total vs budget
│   ├── Over headroom → approval; over change threshold → approval
│   └── Cheaper equivalent shown with the plan
│
├── 4. LIFETIME
│   ├── Preview/dev: TTL from registry; expiry = destroy plan for non-data resources
│   ├── Nonprod compute: office-hours schedules (scale to zero / stop) owned by tenant
│   ├── Idle detection (low utilisation for cfg.idle.window) → proposal, not auto-delete
│   └── Orphans (unattached disks, IPs, snapshots, load balancers) → ledger-driven cleanup
│
├── 5. PRICING MODELS
│   ├── Spot / preemptible for tolerant classes (batch, CI, dev)
│   ├── Commitments (savings plans, committed use) bought centrally on steady baseline only
│   └── Coverage and utilisation reviewed quarterly; never commit for a tenant's spike
│
└── 6. RIGHT-SIZING LOOP
    ├── Utilisation from monitoring → proposal as a module input change (PR)
    ├── Owner approves → normal pipeline (plan, policy, cost gate shows savings)
    └── Realised savings tracked against proposals
```

**Rules that keep savings safe.** A saving never deletes data, never removes encryption, backups or HA from a tier that needs them, and never bypasses the plan → policy → approval path.

## Guardrails

Plan policy is the platform's own check; cloud-native guardrails are the backstop that holds even if the platform is bypassed or compromised. Both layers express the same rules.

```text
GUARDRAILS — TWO LAYERS, SAME RULES
│
├── LAYER 1 — PLAN POLICY (platform, every run)
│   ├── Data-destructive actions classified; two approvers
│   ├── No public exposure; encryption with your key; required tags/labels
│   ├── Allowed regions; allowed resource types per module
│   ├── IAM: no wildcards, no admin, no primitive roles; boundary attached to every new role
│   └── Cost gate
│
├── LAYER 2 — AWS ORGANIZATIONS (management account owns)
│   ├── SCPs on env-class OUs: region allowlist; deny leaving org; deny disabling CloudTrail,
│   │   Config, GuardDuty; deny creating IAM users/access keys; require tags on create
│   ├── Resource control policies (where supported): deny access from outside the org
│   ├── Tag policies: allowed keys/values
│   └── Delegated admin for security services in a security account
│
├── LAYER 2 — GOOGLE CLOUD (org admins own)
│   ├── Org policies: resource locations, no SA keys, no external IPs, uniform bucket access
│   ├── Deny policies on env-class folders
│   └── VPC Service Controls perimeters (Environment Management doc)
│
└── CONSISTENCY CHECK
    ├── Every plan-policy rule mapped to its cloud guardrail (or marked platform-only)
    └── Quarterly: try a violating change directly with a test identity ──> must fail at Layer 2
```

## Drift, import and out-of-band changes

Drift is either an attack, a mistake, or a missing feature in the modules; the handling differs, so every drift finding is classified before anything is changed.

```text
DRIFT — DECISION TREE
Trigger: scheduled read-only plan per stack (every cfg.drift.interval) shows changes
│
├── Identify writer (CloudTrail / Cloud Audit Logs for the changed resource)
│   ├── Platform runner identity ──> engine bug or concurrent run ──> investigate pipeline
│   ├── Cloud service itself (auto-upgrade, default added) ──> ignore rule or module update
│   ├── Human / break-glass                ──> check incident record
│   └── Unknown principal                  ──> SEV security; freeze stack; investigate
│
├── Security-relevant (IAM, network exposure, encryption, logging)?
│   ├── YES ──> revert by applying code (after review) within cfg.drift.security_sla
│   └── NO  ──> owner decides: codify (module input change) or revert
│
└── Data-bearing resource changed (size, class, retention)?
    └── Never auto-revert; plan reviewed by data owner (revert could cause downtime or loss)
```

```text
UNMANAGED RESOURCE FOUND (inventory sweep or ResourceAlreadyExists on create)
├── In one of our accounts/projects?
│   ├── YES ──> owner known (tags/labels/audit)?
│   │   ├── YES ──> import via generated import blocks into the right stack ──> plan must show no change
│   │   └── NO  ──> quarantine report; cost attributed to platform; investigate
│   └── NO (global name owned elsewhere) ──> pick another generated name; never reuse squatted names
└── Import never changes the resource in the same run
```


## Split Reference Documents

- [Permissions & Terraform Integration](./iac-and-permissions.md)
- [API & REST Call Reference](./api-reference.md)
- [Invariants, Edge Cases & Failure Points](./invariants-and-edge-cases.md)
- [Production Handling & Go-Live Gates](./production-runbook.md)
