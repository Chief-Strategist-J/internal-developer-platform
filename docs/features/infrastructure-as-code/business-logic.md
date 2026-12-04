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

## Permissions to request

AWS has the same shape as Google: you ask the organization's management-account owners for narrow, delegated pieces and never for the management account itself. The Google side is already covered in the Environment Management doc; this section adds AWS and the cost-specific asks.

```text
AWS PERMISSION REQUEST TREE
│
├── A. AWS ORGANIZATION OWNERS (management account)
│   ├── One-time setup they perform
│   │   ├── OUs: prod-class · nonprod-class · preview-class · platform
│   │   ├── SCPs on those OUs (regions, no IAM users/keys, protect logging, require tags)
│   │   ├── Platform accounts: runners/identity, state, security tooling, log archive
│   │   └── Activate cost allocation tag keys + account tags (management account only)
│   ├── Account vending: a role that may create accounts ONLY into the env-class OUs
│   │   └── or: they vend accounts on our API request (if they won't delegate)
│   ├── In every vended account (via StackSets / baseline they own):
│   │   ├── IAM OIDC trust for accounts.google.com
│   │   ├── Roles tf-network / tf-data / tf-compute / tf-iam / tf-readonly
│   │   │   └── trust: our runner GSA unique ID only; permissions boundary attached
│   │   └── Billing/cost read role for the cost engine
│   └── NOT requested: management-account access, OrganizationAccountAccessRole, AdministratorAccess
│
├── B. AWS BILLING / FINANCE
│   ├── Read access to Cost Explorer / cost and usage data for cost engine (read-only role)
│   ├── Budgets per account with notifications to platform
│   └── Commitments (savings plans) decided by finance, not by the platform
│
└── C. GOOGLE CLOUD (see Environment Management doc) + cost asks
    ├── Billing export to BigQuery (detailed) in allowed region
    └── Billing viewer on billing accounts for cost engine (read-only)
```

| Request | From | Scope | Why |
| --- | --- | --- | --- |
| OUs + SCPs per environment class | AWS org owners | Organization | Guardrails that hold even if the platform is bypassed |
| Account vending limited to env-class OUs | AWS org owners | Organization | Account per tenant per env, created via API |
| Baseline roles + Google OIDC trust in each account | AWS org owners | Each vended account | Keyless runner access, one role per stack kind |
| Permissions boundary on every platform-created role | AWS org owners | Each vended account | Caps what generated IAM can ever do |
| Cost allocation tags + account tags activated | AWS org owners | Management account | Per-tenant cost attribution |
| Cost read role | AWS billing | Management or billing account | Cost gate and reports |
| Billing export + billing viewer | Google billing admins | Billing accounts | Same for Google |

### Email to AWS organization owners

```text
Subject: AWS access request — [platform name] multi-cloud IaC (least privilege)

Hi [AWS org owners],

I'm the core developer of [platform name] for [project/agency]. The platform will
create tenant infrastructure in AWS through Terraform/OpenTofu, run from our GKE
runners with no stored AWS keys (Google workload identity → AWS STS web identity).

Requested (no management-account or administrator access):
1. OUs: [prod-class, nonprod-class, preview-class, platform] with SCPs:
   allowed regions [from B-1], deny IAM users/access keys, protect CloudTrail/Config,
   require tags [owner, cost-center, env, tenant, request-id].
2. Account vending into those OUs only, by a role we can call — or you vend on request.
3. In each vended account: IAM OIDC trust for accounts.google.com and roles
   [tf-network, tf-data, tf-compute, tf-iam, tf-readonly], each trusting only our
   runner identity [Google SA unique ID], with permissions boundary [name].
4. Activate cost allocation tag keys [list] and account tags in the management account.
5. Read-only access to cost data for our cost engine.

All changes go through reviewed plans with cost estimates and policy checks;
state is encrypted with our KMS key; every run is logged with a run ID.

Could you confirm by [date], or tell me what needs a different scope?

Thanks,
[name], [role], [contact]
```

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

## Invariants

Fifteen invariants; IAC-01 to IAC-05 protect against the irreversible failures (data loss, state loss, credential theft across clouds).

| ID | Invariant | Enforce | Detect | Production handling |
| --- | --- | --- | --- | --- |
| IAC-01 | No destroy or replace of a data-bearing resource without data owner + security approval and a retention decision | Plan policy classifies; deletion protection in modules; two approvers | Destroy events on data types in audit logs | PAGE security; restore per DR doc |
| IAC-02 | State is versioned, encrypted with your key, locked, and only its stack can write it | Backend config generated; bucket policies | State writes by other principals; versioning off | PAGE platform |
| IAC-03 | No long-lived cloud credentials anywhere (both clouds) | WIF + AWS web identity; SCP denies IAM users/keys; org policy no SA keys | Key inventories (target 0) | PAGE security |
| IAC-04 | AWS role trust pins the exact runner identity (sub + aud + oaud) | Baseline template; trust-policy checker | Trust policy missing a condition | PAGE security; disable role |
| IAC-05 | One stack never spans clouds, tenants or env classes | Stack key generator; plan check on resource scope | Resources outside stack's account/project in plan | Block plan |
| IAC-06 | Tenants supply module inputs only; no raw resources or providers | API accepts module requests only | Generated config with non-catalog resources | Block |
| IAC-07 | Apply executes exactly the approved plan | Saved plan + hash-bound approval | Apply without matching plan hash | Block |
| IAC-08 | Every resource carries required tags/labels | Plan policy + SCP / org policy backstop | Untagged spend | TICKET; platform cost center |
| IAC-09 | Cost gate runs on every plan; over-headroom needs approval | Pipeline stage cannot be skipped | Applies without cost record | Block |
| IAC-10 | Provider and module versions pinned; fetched from checksummed internal mirror | Lock file + mirror config | Provider download from internet | Block run |
| IAC-11 | Runners are ephemeral, isolated, egress-restricted | Pod per run; network policy | Long-lived runner or shared disk | PAGE platform |
| IAC-12 | Plan and state artifacts are treated as sensitive | Encrypted storage; short retention for plans; access logs | Artifact read by non-pipeline principal | PAGE security |
| IAC-13 | Lock force-release only after confirming runner death and last apply status | Runbook-only path | Force-unlock without record | TICKET |
| IAC-14 | Savings actions never remove encryption, backups, HA or data | Savings proposals go through full pipeline | Savings run touching those settings | Block |
| IAC-15 | Every run is attributable: requester, approvers, run ID in cloud session names | Session name = run ID; ledger | Cloud API calls without run ID | TICKET |

## Critical edge cases

Sixteen cases, then trees for the five that cause the most damage.

| # | Edge case | Handling |
| --- | --- | --- |
| EC-C01 | Module refactor renames a resource address | Plan shows destroy + create → data-destructive block; ship `moved` blocks in the module release |
| EC-C02 | Provider upgrade forces replacement of a database | Module release tested against snapshot plans; replace on data types blocked |
| EC-C03 | Apply fails half-way | Run PARTIAL; state saved; next run re-plans; destroys never auto-retried |
| EC-C04 | Runner dies holding the lock | Force-unlock only after confirming death + apply status (IAC-13) |
| EC-C05 | Two requests for the same stack | API queues per stack; one run at a time |
| EC-C06 | State object overwritten with empty or older content | Versioning restore; post-apply sanity check pages |
| EC-C07 | Cost estimate wrong for usage-based resources (egress, requests) | Estimate shows assumptions; actuals reconciled; module defaults updated |
| EC-C08 | Tenant budget exhausted mid-month | New plans blocked by cost gate; running resources untouched; approval path |
| EC-C09 | Spot capacity reclaimed for a tolerant workload | Retry on spot; fallback class from registry; never moves to prod classes silently |
| EC-C10 | Commitment bought on a spike, usage drops | Commitments only on 3-month steady baseline; quarterly review |
| EC-C11 | Tag keys not activated yet in AWS | Spend unallocated up to 48 h+; activate before first tenant; backfill request if missed |
| EC-C12 | Cloud API throttling during many runs | Per-cloud concurrency limits; backoff; runs stay queued |
| EC-C13 | Global name already taken (bucket names) | Generated names with random suffix; never retry the same name |
| EC-C14 | AWS region or Google location newly disallowed | Plan policy blocks new resources; migration plan for existing |
| EC-C15 | Resource created in console | Drift / inventory sweep → import or remove after owner decision |
| EC-C16 | Cross-cloud data transfer slipped into a design | Cost gate flags egress; registered flow required (Q-C13) |

```text
EC-C01 / EC-C02 — PLAN WANTS TO REPLACE A DATABASE
Trigger: plan JSON shows delete or create-before-destroy on a data-bearing type
├── Cause: address change (rename/refactor)?
│   └── YES ──> module release must include moved blocks ──> re-plan shows no replace
├── Cause: provider upgrade or forced-new attribute?
│   └── YES ──> pin previous provider for this stack; fix module; never apply the replace
├── Cause: tenant really wants a new database?
│   └── YES ──> retention decision + data owner + security approval + snapshot verified
└── Deletion protection in module stops the apply even if all else failed
```

```text
EC-C03 — APPLY FAILS HALF-WAY
Trigger: engine exits non-zero during apply
├── State persisted by engine?                    NO ──> PAGE (state at risk); restore check
├── Classify error: quota, permissions, provider bug, throttling, conflict
├── Run state PARTIAL; lock released by engine (or runbook)
├── Next action = fresh plan (never re-apply the old plan file)
└── Plan includes destroys of partially created data resources? ──> human review
```

```text
EC-C06 — STATE CORRUPTION OR LOSS
Trigger: post-apply sanity check fails, or init reports unreadable state
├── Freeze the stack (queue rejects new runs)
├── Identify last good version (ledger hash ↔ object version)
├── Restore that version; run read-only plan
│   ├── Plan shows only changes made by the failed run ──> reconcile those
│   └── Plan wants to create existing resources ──> import, never apply
└── Never rebuild state from scratch over live resources without an import plan
```

```text
EC-C08 — BUDGET EXHAUSTED
Trigger: projected tenant spend > budget headroom at plan time
├── Run blocked with COST_GATE; cheaper options attached
├── Existing resources keep running (no automatic shutdown of prod)
├── Nonprod schedules / TTLs suggested
└── Budget role approves overrun or tenant reduces scope
```

```text
EC-C11 — COST TAGS NOT ACTIVE
Trigger: new tenant account spending, tag keys not yet active
├── Spend shows unallocated (tags count from activation)
├── Account tags provide per-account allocation meanwhile (account per tenant)
├── Activate missing keys (management account) ──> wait up to 24 h + 24 h
└── Request backfill for the gap if needed (management account, periodic limit)
```

## Critical failure points

Twelve failures, ordered by blast radius.

| # | Failure | Impact | Handling | Detection |
| --- | --- | --- | --- | --- |
| CF-C01 | Runner identity compromised | Attacker changes infrastructure in one cloud × stack kind × env class | Role matrix limits scope; boundaries; SCP/org-policy backstop; revoke trust | Calls outside run windows; unknown session names |
| CF-C02 | AWS trust policy missing sub/aud pinning | Any Google identity could assume the role | Trust-policy checker in baseline; IAC-04 | Policy scan |
| CF-C03 | Database destroyed by plan | Data loss | IAC-01, deletion protection, moved blocks | Destroy event alert |
| CF-C04 | State lost or corrupted | Platform forgets ownership; orphaned spend; risky re-creates | Versioning, sanity checks, restore runbook | Sanity-check failure |
| CF-C05 | Malicious or tampered provider/module | Arbitrary code in runner with cloud credentials | Internal mirror with checksums; signed module tags | Checksum mismatch |
| CF-C06 | Cost gate bypassed or broken | Unapproved spend | Gate as mandatory stage; applies without cost record blocked | Ledger audit |
| CF-C07 | Mass drift from console use | Code no longer matches reality | Console read-only by guardrails; drift SLA | Drift count |
| CF-C08 | Cloud API outage in one cloud | Runs for that cloud stall | Per-cloud queues; other cloud unaffected | Cloud error rates |
| CF-C09 | Untagged spend grows | Unattributable cost; chargeback fails | Tag policy + SCP + plan policy | Unallocated spend report |
| CF-C10 | Plan artifacts leak | Exposure of resource details and secrets | Encrypted, short-lived, access-logged | Artifact access alerts |
| CF-C11 | Lock stuck | Stack frozen | Runbook with death + status confirmation | Lock age alert |
| CF-C12 | Commitments mis-sized | Paying for unused capacity | Central, baseline-only, quarterly review | Utilisation reports |

## Production handling

Two numbers run the IaC service: whether changes are safe (no unapproved destroys, no drift) and whether spend is under control (budget variance, realised savings).

### SLIs (targets are `cfg.*`)

| SLI | Target |
| --- | --- |
| Request → applied (non-approval time) p95 | ≤ `cfg.iac.lead_time` |
| Runs failing for platform reasons | ≤ `cfg.iac.platform_fail` |
| Data-destructive applies without two approvals | 0 |
| Static cloud credentials | 0 |
| Drift findings older than `cfg.drift.sla` | 0 |
| Unallocated spend share | ≤ `cfg.cost.unallocated_max` |
| Budget variance per tenant | within `cfg.cost.variance` |
| Realised / proposed savings | ≥ `cfg.cost.realised_ratio` |

### Alerts

- **PAGE security:** destroy on data-bearing resource; trust policy without pinning; credential creation; plan artifact accessed outside pipeline; unknown principal drift.
- **PAGE platform:** state sanity check failed; lock stuck past `cfg.lock.max_age`; provider checksum mismatch; runner fleet unhealthy.
- **TICKET:** cost gate blocks; budget at `cfg.cost.warn_ratio`; untagged spend; savings proposals ageing; drift (non-security).

```text
RUNBOOK TREE — UNEXPECTED SPEND SPIKE
Trigger: daily spend > cfg.cost.spike × baseline for a tenant/account
├── Which cloud, account/project, service, tag?
├── Created by a platform run?
│   ├── YES ──> run's cost estimate vs actual ──> estimate gap? fix module assumptions
│   └── NO  ──> drift / console / workload behaviour (autoscaling, egress)
├── Runaway (scaling loop, data transfer)? ──> owner mitigates; platform caps via module input
└── Record in cost incident log; update gate thresholds if needed
```

```text
RUNBOOK TREE — STUCK STATE LOCK
Trigger: lock older than cfg.lock.max_age
├── Runner pod for that run alive?
│   ├── YES ──> run still working; check progress; wait or cancel properly
│   └── NO  ──> last ledger status of the run?
│       ├── plan only       ──> force-unlock (audited)
│       ├── apply completed ──> force-unlock (audited)
│       └── apply unknown   ──> read state version + cloud inventory first; then unlock + fresh plan
```

### Cadence and ownership

- **Daily:** spend vs budget per tenant; drift; failed runs.
- **Weekly:** savings proposals review; untagged spend; lock and queue health.
- **Monthly:** module release with provider upgrades (snapshot-plan tested); state restore drill.
- **Quarterly:** commitment coverage/utilisation; guardrail bypass test (Layer 2 must block); permission review in both clouds.
- **Owners:** platform (runners, state, modules, policy, cost engine), budget role (gates, budgets), finance (commitments), security (destructive approvals, trust policies), tenants (their inputs and schedules).

## Roadmap and go-live gates

Google Cloud first (the platform already lives there), AWS second once its organization guardrails exist; the template's Kubernetes-native claims phase is left out because Terraform is the single writer for cloud infrastructure.

```text
MULTI-CLOUD IaC — ROADMAP TREE (exit gates, no dates)
│
├── PHASE 0 — SAFE ENGINE ON GOOGLE [P0]
│   ├── Ephemeral runners; GCS state (versioned, CMEK, locking); provider mirror
│   ├── Plan policy on JSON; data-destructive classification; saved-plan applies
│   └── EXIT: rename-refactor drill blocked; state restore drill passes
│
├── PHASE 1 — COST FOUNDATION [P0]
│   ├── Labels/tags enforced; billing exports; pricing API estimator; cost gate
│   ├── Cheap-by-default module size classes
│   └── EXIT: every plan shows a cost delta; over-headroom plan blocked in drill
│
├── PHASE 2 — AWS ONBOARDING [P0]
│   ├── OUs, SCPs, account vending, baseline roles with pinned trust (via owners)
│   ├── S3 state with native lockfile; AWS module implementations
│   ├── Cost allocation tags + account tags activated before first tenant
│   └── EXIT: keyless AWS run from GKE; foreign Google identity cannot assume role (drill)
│
├── PHASE 3 — SAVINGS LOOP [P1]
│   ├── Right-size proposals; nonprod schedules; TTLs; orphan cleanup
│   ├── Spot for tolerant classes; central commitment review
│   └── EXIT: realised savings tracked; no savings run touched encryption/backups/HA
│
└── PHASE 4 — DRIFT & IMPORT [P1]
    ├── Scheduled read-only plans; writer attribution; import generation
    └── EXIT: console change detected and resolved within cfg.drift.sla in drill
```

**Go-live gates**

- [ ] Q-C01 to Q-C04 answered in writing; D-IAC-ENGINE decided
- [ ] IAC-01 to IAC-15 enforced with detection
- [ ] AWS and Google permission emails answered
- [ ] Destroy-protection, state-restore and foreign-identity drills passed

## Sources checked

| Claim used in this doc | Source |
| --- | --- |
| S3 native state locking with `use_lockfile` from Terraform 1.10; DynamoDB option deprecated in 1.11 | [AWS Builder Center: S3 native locking](https://builder.aws.com/content/3GnYu0rItuyytaiMh5Ss2UQjx4V/terraform-state-locking-without-dynamodb-s3-native-locking-explained) |
| OpenTofu 1.10 also supports S3 native locking | [OpenTofu v1.10.0 release notes](https://github.com/opentofu/opentofu/releases/tag/v1.10.0-beta1) |
| AssumeRoleWithWebIdentity requests aren't signed and need no AWS credentials | [AWS STS: Requesting temporary credentials](https://docs.aws.amazon.com/STS/latest/UsingSTS/CreatingFedTokens.html) |
| Google-to-AWS federation: OIDC principal without condition is overly permissive; pin accounts.google.com aud, oaud, sub | [AWS Security Blog: Google workload identity to AWS](https://aws.amazon.com/blogs/security/access-aws-using-a-google-cloud-platform-native-workload-identity) |
| Cost allocation tags: up to 24 h to appear, up to 24 h to activate; management account only | [AWS Billing: Activating user-defined tags](https://docs.aws.amazon.com/awsaccountbilling/latest/aboutv2/activating-tags.html) |
| Only management account can manage cost allocation tags | [AWS Billing: User-defined cost allocation tags](https://docs.aws.amazon.com/awsaccountbilling/latest/aboutv2/custom-tags.html) |
| Tags count from activation; backfill up to 12 months | [AWS Builder Center: Cost allocation tags](https://builder.aws.com/content/3KSMElvHpsq6GN1muBBWI3JEqUe/cost-allocation-tags-on-aws-standalone-account-vs-aws-organizations) |
| Tag policies standardise values; SCPs enforce presence | [AWS Cloud Financial Management blog](https://aws.amazon.com/blogs/aws-cloud-financial-management/gs-create-and-enforce-your-tagging-strategy-for-more-granular-cost-visibility) |