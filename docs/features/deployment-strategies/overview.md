The template you pasted contains things your platform can't copy as-is. It hard-codes thresholds nobody decided (0.5% errors, 250 ms p99, 100 requests, 15 s drain). It presents "real-life incidents" with no source. And it falls back to a degraded rollout when the mesh is missing, which contradicts your decision that the mesh is required.

I disagree with mirroring it literally because invented numbers become someone's production SLO by accident. Here's what I'd do instead:

- Every threshold is a named configurable value (`cfg.*`) with a floor, a default and a ceiling owned by a named person.
- Every "incident" is a failure mechanism tagged to the sources already verified in this thread (V-01 to V-34).
- Every fallback in your platform is a rejection, never a silent downgrade.

The risk in copying the template is a document that reads as production-grade while carrying assumptions nobody signed off.

Same structure and depth as your template, applied to `kubernetes-workload-provisioning`:

---

# Deployment Strategies & Workload Provisioning — Overview & Decision Trees

Tags: `[C V-xx]` verified earlier in this thread · `[L]` strong inference, verify in your environment · `cfg.*` configurable value (floor/default/ceiling, owner required) · `BLOCKER` = B-1 to B-4 from v4.

## 1. Architectural Overview & Request Dispatch Decision Tree

```
WORKLOAD PROVISIONING ENGINE (REQUEST DISPATCH & LIFECYCLE DECISION TREE)
│
├── 1. REQUEST INGESTION & IDEMPOTENCY TIER [P0]
│   └── Scenario: Team submits a request to the Cluster, Cloud Resource, or Workload API
│       └── Trigger: Inbound API request
│           ├── Check: Caller authenticated via IdP; member of an authorized group?      [C V-28]
│           │   ├── NO ──> [REJECT: 401 / 403 — never reveal whether target exists]
│           │   └── YES ──> Check: Idempotency key present?
│           │       ├── NO ──> [REJECT: 400 — key mandatory on all mutating calls]   [L]
│           │       └── YES ──> Check: Key seen before?
│           │           ├── SAME KEY + SAME PAYLOAD HASH ──> [RETURN: original result / status]
│           │           ├── SAME KEY + DIFFERENT PAYLOAD ──> [REJECT: 422 — key reuse]   [L]
│           │           ├── SAME KEY + ORIGINAL STILL RUNNING ──> [REJECT: 409 — in flight] [L]
│           │           └── NEW KEY ──> Check: Schema valid for this API + workload class?
│           │               ├── NO ──> [REJECT: 422 — field-level errors returned]
│           │               └── YES ──> Write intent to ledger ──> State: REQUESTED
│
├── 2. OWNERSHIP, NAMING & POLICY RESOLUTION TIER [P0]
│   └── State: REQUESTED
│       ├── Check: Owner group exists in IdP AND cost center valid in catalog?
│       │   ├── NO ──> [REJECT: 422 — unowned requests never proceed]
│       │   └── YES ──> continue
│       ├── Check: Generated names valid DNS labels (≤63) after normalization?          [C V-11]
│       │   ├── NO ──> [REJECT: 422 — before any cloud or cluster call]
│       │   └── YES ──> Check: Normalized name unique across all tenants?
│       │       ├── NO ──> [REJECT: 409 — collision]
│       │       └── YES ──> continue
│       ├── Check: Request violates a platform floor (cfg.* below floor)?
│       │   ├── YES ──> [REJECT: 422 — names the floor and its owner]
│       │   └── NO ──> State: VALIDATED
│       └── Check: Approval required for this role + change type?                      [YOU]
│           ├── YES ──> State: PENDING_APPROVAL (approval bound to spec hash)            [L]
│           │   ├── Spec edited while pending ──> [INVALIDATE approval; re-request]
│           │   ├── Rejected ──> State: REJECTED (terminal, reason recorded)
│           │   └── Approved ──> State: APPROVED
│           └── NO ──> State: APPROVED (auto, approver = policy ID, audited)
│
├── 3. CROSS-API DEPENDENCY & ORDERING TIER [P0]
│   └── State: APPROVED
│       ├── Check: Target cluster exists AND passes hardened baseline?                 [C V-28]
│       │   ├── NO, Cluster API request pending ──> [WAIT: dependency edge in ledger]
│       │   ├── NO, cluster non-compliant ──> [BLOCK: 409 — target not READY]
│       │   └── YES ──> continue
│       ├── Check: Required cloud resources (IAM binding, DNS, LB, disk) READY?
│       │   ├── NO ──> [WAIT or FAIL per dependency timeout cfg.dependency.timeout]
│       │   └── YES ──> continue
│       └── Order enforced: cluster ──> cloud resources ──> namespace ──> workload
│           Teardown enforced in exact reverse order                                    [L]
│
├── 4. CLUSTER PROVISIONING TIER — Cluster API [P0]
│   └── State: PROVISIONING (cluster)
│       ├── Action: Create GKE cluster to baseline: private nodes, private endpoint, Shielded
│       │   nodes, Workload Identity Federation, release channel, Google Groups RBAC,
│       │   application-layer secrets encryption, Binary Authorization, Backup agent
│       │                                                       [C V-28, V-29, V-33, V-34]
│       ├── Action: Install platform components via Argo CD (mesh, Rollouts, policies, agents)
│       ├── Check: Every baseline control verified by posture scan?
│       │   ├── NO ──> State: FAILED_RETRYABLE ──> retry ≤ cfg.retry.max ──> FAILED_NEEDS_HUMAN
│       │   └── YES ──> State: READY (cluster)
│       └── Never: hand a cluster to tenants before READY
│
├── 5. CLOUD RESOURCE PROVISIONING TIER — Cloud Resource API [P0]
│   └── State: PROVISIONING (cloud resource)
│       ├── Action: Record intent in ledger BEFORE the cloud call                       [L]
│       ├── Action: Create resource with request-ID, owner, cost-center labels
│       ├── Check: Cloud quota available?
│       │   ├── NO ──> [FAIL: 409 quota — surfaced to requester, no partial resource]
│       │   └── YES ──> continue
│       ├── Check: IAM grant targets a workload identity (never a key, never a person)? [C V-28]
│       │   ├── NO ──> [REJECT: 422]
│       │   └── YES ──> Record outcome in ledger ──> State: READY (resource)
│
├── 6. NAMESPACE & WORKLOAD PROVISIONING TIER — Workload API [P0]
│   └── State: PROVISIONING (workload)
│       ├── Step 1: Namespace per app per env                                         [YOU]
│       ├── Step 2: Quota + LimitRange (before anything else)                         [C V-03]
│       ├── Step 3: Pod Security labels with pinned version                           [C V-04]
│       ├── Step 4: Default-deny NetworkPolicy + mesh injection + mTLS STRICT          [C V-30]
│       ├── Step 5: RBAC bound to IdP groups; workload service account               [C V-28]
│       ├── Step 6: Argo CD Application created (only writer)                          [YOU]
│       ├── Step 7: Rollout object (Argo Rollouts) — replicas owned by autoscaler if any [C V-12]
│       └── Check: Available replicas == desired within cfg.ready.timeout?
│           ├── NO, ReplicaFailure (quota) ──> [FAIL: surfaced as quota error]      [C V-03]
│           ├── NO, ImagePull / admission ──> [FAIL: surfaced with policy reason]
│           └── YES ──> State: READY ──> [CONFIRM: 200 with observed state, not apply result]
│
├── 7. DELIVERY & CANARY TIER [P0 / P1]
│   └── Scenario: New image digest promoted to prod
│       ├── Check: Digest attested and allowed by Binary Authorization?              [C V-29]
│       │   ├── NO ──> [REJECT at admission — no rollout starts]
│       │   └── YES ──> continue
│       ├── Check: Migration metadata marked non-expandable (drop/rename)?           [L]
│       │   ├── YES ──> [HARD BLOCK: canary prohibited without expand/contract]
│       │   └── NO ──> continue
│       ├── Check: Mesh present and healthy in target cluster?                        [YOU]
│       │   ├── NO ──> [REJECT: 409 — no fallback; mesh is a platform requirement]
│       │   └── YES ──> State: CANARY_ACTIVE                                          [C V-31]
│       ├── For each step in cfg.canary.steps:
│       │   ├── Action: Argo Rollouts sets mesh weight (sole owner of weights)        [C V-31]
│       │   ├── Action: Analysis window cfg.canary.window
│       │   │   ├── Check: Sample size ≥ cfg.canary.min_sample?
│       │   │   │   ├── NO ──> synthetic probe traffic, or INCONCLUSIVE ──> treat as FAIL
│       │   │   │   └── YES ──> evaluate cfg.canary.metrics vs stable baseline
│       │   │   ├── ANY METRIC FAILED or MISSING ──> [ABORT: weight 0 to canary, then scale down]
│       │   │   └── ALL PASS ──> next step
│       └── Final: promote ──> stable = new digest ──> State: PROMOTED
│           Rollback outside an active canary = Git revert through Argo CD             [L]
│
└── 8. DECOMMISSION TIER [P0]
    └── Trigger: Approved retire request
        ├── Step 1: Traffic removed (mesh routes, DNS) ──> drain cfg.decom.drain
        ├── Step 2: Workload + Rollout deleted via Git
        ├── Step 3: Check: Data retention decision recorded per volume?               [C V-07]
        │   ├── NO ──> [BLOCK: no storage deletion]
        │   └── YES ──> snapshot | delete | retain-with-owner per decision
        ├── Step 4: Cloud resources (IAM, LB, DNS) removed in reverse order          [C V-08]
        ├── Step 5: Namespace deleted
        │   └── Check: Terminating > cfg.decom.ns_timeout? ──> runbook (finalizers, APIService) [C V-05]
        ├── Step 6: Locked backups retained until lock and regime retention expire  [C V-33, B-1]
        └── State: RETIRED ──> audit record closed
```

---


## Split Reference Documents

- [Invariants, Edge Cases & Failure Points](./invariants-and-edge-cases.md)
- [Production Handling & Go-Live Gates](./production-runbook.md)
