# Deployment Strategies & Workload Provisioning — Invariants, Edge Cases & Failure Points

## 2. Invariants, Rationale & Enforcement Trees

### Invariant P0-01: READY Means Observed Availability, Never "Apply Succeeded"
- **Failure mechanism:** A Deployment is accepted, but pods are rejected by quota. The rejection only appears in a ReplicaFailure condition, so a service reports "deployed" while zero pods run. [C V-03]
- **Rationale:** An API accepting an object is not the same as a working service. The tenant's contract is about availability.
- **Enforcement:**
```
INVARIANT ENFORCEMENT: OBSERVED READINESS (P0-01)
Trigger: Workload applied by Argo CD
├── Action: Watch Rollout status + ReplicaSet conditions
├── Check: available == desired within cfg.ready.timeout?
│   ├── YES ──> State: READY
│   └── NO ──> Classify: quota | image | admission | scheduling | crash
│       └── [FAIL with classified reason; never report READY]
```

### Invariant P0-02: One Writer Per Object, One Owner Per Field
- **Failure mechanism:** Two writers set the same field, such as Git and the autoscaler on `replicas`, or Argo CD and Argo Rollouts on mesh weights. They overwrite each other continuously. [C V-12]
- **Rationale:** With your design, Argo CD owns desired state, Argo Rollouts owns traffic weights and the autoscaler owns replicas. Any field without a declared owner is a future flapping incident.
- **Enforcement:**
```
INVARIANT ENFORCEMENT: FIELD OWNERSHIP (P0-02)
Trigger: Manifest change in Git OR runtime write
├── Check: Field listed in ownership map for this kind?
│   ├── NO ──> [CI FAIL: undeclared field ownership]
│   └── YES ──> Check: Writer == declared owner?
│       ├── YES ──> allow
│       └── NO ──> [REJECT at admission / ignore-diff in Argo CD for owned fields] [L]
```

### Invariant P0-03: Safe Canary Abort — Traffic Before Pods
- **Failure mechanism:** If canary pods are removed while the mesh still routes traffic to them, requests hit dead endpoints.
- **Rationale:** The weight must return to stable first, connections must drain, and only then do pods scale down. [L] Verify the abort delay and scale-down behaviour of your Argo Rollouts version and set it explicitly rather than relying on the default.
- **Enforcement:**
```
INVARIANT ENFORCEMENT: SAFE CANARY ABORT (P0-03)
Trigger: Analysis failure OR manual abort
├── Action 1: Canary weight ──> 0 (Argo Rollouts, mesh route)
├── Action 2: Wait cfg.canary.abort_drain
├── Action 3: Check canary request rate == 0?
│   ├── NO ──> keep waiting up to cfg.canary.abort_max, then page
│   └── YES ──> Action 4: scale down canary ReplicaSet
```

### Invariant P0-04: Guardrails Fail Closed, Admission Never Blocks Itself
- **Failure mechanism:** A webhook with fail-closed policy goes down, so every matching create is rejected. With fail-open policy, unvetted workloads land silently. If the webhook's own namespace is matched, it can't restart itself. [C V-01, V-02]
- **Rationale:** For a government platform, a security bypass is worse than a deploy outage. But the outage must be survivable.
- **Enforcement:**
```
INVARIANT ENFORCEMENT: ADMISSION SAFETY (P0-04)
Trigger: Policy added or changed
├── Check: Rule expressible as in-process CEL?
│   ├── YES ──> CEL policy (no network failure domain)                   [C V-02]
│   └── NO ──> webhook engine, failurePolicy Fail for prod scopes        [C V-01]
├── Check: Admission system + kube-system excluded from webhook scope?
│   ├── NO ──> [CI FAIL]
│   └── YES ──> continue
└── Check: Rollout mode warn ──> audit ──> enforce, ring by ring?
    ├── NO ──> [CI FAIL]
    └── YES ──> allow
```

### Invariant P0-05: Intent Before Side Effect, Across All Three APIs
- **Failure mechanism:** The provisioner crashes between creating a cloud resource and recording it. The resource then exists with no record, which leaks cost and access. Load balancers and volumes can outlive their Kubernetes objects. [C V-07, V-08]
- **Rationale:** The ledger is the only way to tear down what you created, and to prove it to an auditor.
- **Enforcement:**
```
INVARIANT ENFORCEMENT: INTENT-FIRST LEDGER (P0-05)
Trigger: Any create / update / delete side effect
├── Action 1: Write intent {request ID, target, action} to ledger
├── Action 2: Perform side effect (idempotent by request ID)
├── Action 3: Write outcome to ledger
└── Background: two-way sweep (ledger ↔ cluster ↔ cloud) every cfg.gc.interval
    ├── Resource without ledger entry ──> flag owner, never auto-delete
    └── Ledger entry without resource ──> resume or mark FAILED
```

### Invariant P0-06: Secrets Encrypted With Your Key, Rotated Without Downtime
- **Failure mechanism:** GKE's default encryption doesn't use your key; application-layer encryption with your KMS key is off by default. [C V-34] Separately, consumers that read secrets as env vars or subPath mounts never see a rotation. [C V-15]
- **Rationale:** Government key custody, plus rotation that can't break consumers.
- **Enforcement:**
```
INVARIANT ENFORCEMENT: SECRET LIFECYCLE (P0-06)
Trigger: Cluster creation OR secret rotation
├── Check: Application-layer encryption ON with key in separate project?   [C V-34]
│   ├── NO ──> [BLOCK cluster READY]
│   └── YES ──> continue
└── Rotation:
    ├── Action 1: Add new value; old value stays valid (dual-valid window cfg.rotation.overlap)
    ├── Action 2: Restart consumers listed in inventory (env-var / subPath)   [C V-15]
    ├── Check: All consumers report new version?
    │   ├── NO ──> hold old value valid; page owner
    │   └── YES ──> Action 3: revoke old value
```

### Invariant P0-07: Audit Evidence Is Complete and Tamper-Resistant
- **Failure mechanism:** Data Access audit logs are disabled by default. When enabled, they land in a bucket with 30-day default retention, while Admin Activity logs are fixed at 400 days. [C V-32]
- **Rationale:** You said all logs must be retained. That is only true if routing, retention and locks are enforced, not assumed.
- **Enforcement:**
```
INVARIANT ENFORCEMENT: AUDIT COMPLETENESS (P0-07)
Trigger: Project / cluster creation; daily verification
├── Check: Data Access audit logs enabled for all in-scope services?       [C V-32]
├── Check: Logs routed to user-defined bucket, CMEK, retention locked?     [C V-32]
├── Check: Retention ≥ regime requirement?                                 [BLOCKER B-1]
├── Check: If requirement > 400 days ──> Admin Activity also exported?      [C V-32]
│   ├── ANY NO ──> [BLOCK READY / page platform on-call]
│   └── ALL YES ──> evidence pipeline healthy
```

### Invariant P0-08: Only Attested Images Run — At Deploy Time and After
- **Failure mechanism:** Tightening the image policy doesn't re-check running pods, and breakglass deploys bypass enforcement. Only continuous validation still reports them. [C V-29]
- **Enforcement:**
```
INVARIANT ENFORCEMENT: IMAGE TRUST (P0-08)
├── Deploy time: Binary Authorization enforcement (attestation required)  [C V-29]
├── Runtime: continuous validation with matching platform policy          [C V-29]
└── Breakglass used?
    ├── YES ──> audit event ──> mandatory review within cfg.breakglass.review
    └── NO ──> normal path
```

### Invariant P0-09: No Data Deleted Without a Recorded Decision
- **Failure mechanism:** Default retention behaviour differs by object. StatefulSet claims are retained by default, a Delete reclaim policy removes the disk, and locked backups can't be deleted early. [C V-07, V-33]
- **Enforcement:** Decommission Step 3 in Section 1 blocks deletion until a retention decision is recorded for every volume.

### Invariant P0-10: mTLS STRICT Only After Every Client Is in the Mesh
- **Failure mechanism:** Switching a namespace to STRICT while some callers still lack sidecars rejects their traffic. [L]
- **Enforcement:**
```
INVARIANT ENFORCEMENT: MTLS CUTOVER (P0-10)
├── New namespaces: STRICT from creation (no legacy callers exist)         [C V-30]
└── Existing namespaces:
    ├── PERMISSIVE ──> measure plaintext connections
    ├── Check: plaintext count == 0 for cfg.mtls.observe?
    │   ├── NO ──> list callers, onboard them; stay PERMISSIVE
    │   └── YES ──> STRICT
```

### Invariant P0-11: No Standing Production Access
- **Failure mechanism:** Access granted to individuals outlives role changes, and "read-only" roles holding nodes/proxy can execute in any pod. [C V-25, V-28]
- **Enforcement:**
```
INVARIANT ENFORCEMENT: ACCESS (P0-11)
├── Access granted only through IdP groups                                 [C V-28]
├── Prod exec/debug only via JIT grant, ≤ cfg.access.max_session           [YOU]
├── Check: any binding to a user, or nodes/proxy for humans/monitoring?   [C V-25]
│   ├── YES ──> [REJECT at admission]
│   └── NO ──> allow
└── Grant expiry enforced by controller, not by humans
```

---

## 3. Edge Cases & Decision Trees

### Case 01: Idempotency Key Reused With a Different Payload
```
EDGE CASE 01: KEY REUSE
Trigger: Request with existing key
├── Check: Payload hash matches stored hash?
│   ├── YES ──> return stored result (no new side effects)
│   └── NO ──> [REJECT 422; log as possible client bug or replay]          [L]
```

### Case 02: Partial Cross-API Failure
- **Mechanism:** The cluster is READY and the IAM binding succeeds, but DNS creation fails, leaving the tenant half-provisioned. [L]
```
EDGE CASE 02: PARTIAL PROVISIONING
Trigger: Step N fails after steps 1..N-1 succeeded
├── Check: Error retryable (quota wait, transient API)?
│   ├── YES ──> retry with backoff ≤ cfg.retry.max (idempotent by request ID)
│   └── NO ──> COMPENSATING: undo steps N-1..1 in reverse, from ledger
│       ├── Compensation succeeds ──> FAILED (clean)
│       └── Compensation fails ──> FAILED_NEEDS_HUMAN + page platform on-call
```

### Case 03: Low-Traffic Canary
- **Mechanism:** Too few requests make error ratios statistically meaningless, which causes both false aborts and false passes. [L]
```
EDGE CASE 03: LOW-SAMPLE ANALYSIS
Trigger: Analysis window ends
├── Check: requests ≥ cfg.canary.min_sample?
│   ├── YES ──> normal metric evaluation
│   └── NO ──> Check: synthetic probes configured for this service?
│       ├── YES ──> evaluate on synthetic + organic
│       └── NO ──> INCONCLUSIVE ──> treat as FAIL (never auto-promote)
```

### Case 04: Non-Expandable Schema Change
```
EDGE CASE 04: BREAKING MIGRATION
Trigger: Release pre-flight
├── Check: Migration marked drop / rename / type-narrowing?
│   ├── YES ──> [HARD BLOCK: split into expand ──> migrate ──> contract releases]
│   └── NO ──> canary allowed (both versions safe on one schema)
```

### Case 05: Mesh Feature Unsupported in Managed Mode
- **Mechanism:** The managed Cloud Service Mesh doesn't support EnvoyFilter or WasmPlugin, and can't coexist with in-cluster Istio. [C V-30]
```
EDGE CASE 05: UNSUPPORTED MESH API
Trigger: Tenant manifest contains EnvoyFilter / WasmPlugin
├── [REJECT at admission with documented alternative]
└── Platform request to run in-cluster Istio ──> [REJECT: conflicts with managed mesh]
```

### Case 06: Secret Consumed as Env Var During Rotation
```
EDGE CASE 06: FROZEN SECRET CONSUMER
Trigger: Rotation started
├── Check: Consumer reads via env var or subPath?                          [C V-15]
│   ├── YES ──> rolling restart required before old value revoked
│   └── NO (volume) ──> wait for kubelet sync; verify app re-reads file    [L]
```

### Case 07: Certificate Renewal Failing Inside the Renewal Window
- **Mechanism:** Public certificate lifetimes are shrinking on a fixed schedule [C V-18], and renewals retry on backoff without failing loudly. [C V-17]
```
EDGE CASE 07: RENEWAL FAILURE
Trigger: Certificate not renewed at expected time
├── Check: days_to_expiry < cfg.cert.page_threshold?
│   ├── YES ──> page owner + platform on-call
│   └── NO ──> ticket; retry continues
└── Check: issuer reachable? DNS/HTTP challenge passing? CA quota?
```

### Case 08: Exec Breaks After Upgrade
- **Mechanism:** Exec authorization semantics changed between versions: create-only roles broke on newer kubectl, and get-only roles break on newer API servers. [C V-24]
```
EDGE CASE 08: ACCESS REGRESSION
Trigger: Cluster upgrade scheduled
├── Action: Run can-i matrix (every role × exec/debug/port-forward) on target version
├── Check: Matrix equals expected?
│   ├── NO ──> [BLOCK upgrade; fix roles first]
│   └── YES ──> proceed
```

### Case 09: Restore Into a Namespace That Still Exists
- **Mechanism:** Restore tools typically skip objects that already exist, and updating an existing claim object doesn't bring back its data. [C V-27, L for Backup for GKE specifics]
```
EDGE CASE 09: RESTORE CONFLICT
Trigger: Restore requested
├── Check: Target cluster exists (restore never creates it)?               [C V-33]
│   ├── NO ──> provision via Cluster API first
│   └── YES ──> Check: Target namespace already populated?
│       ├── YES ──> conflict policy explicit: fail | delete-and-restore     [L]
│       └── NO ──> restore
├── Post-restore: rotate credentials restored from backup                  [L]
└── Post-restore: block outbound to live dependencies until verified       [L]
```

### Case 10: Namespace Stuck Terminating
```
EDGE CASE 10: STUCK TEARDOWN
Trigger: Namespace Terminating > cfg.decom.ns_timeout
├── Check: Unavailable APIService?                                         [C V-05]
│   ├── YES ──> fix/remove APIService first
│   └── NO ──> Check: Custom resources with finalizers but operator gone?
│       ├── YES ──> reinstall operator to process finalizers (never strip blindly)
│       └── NO ──> PV/PVC protection: pods still referencing claims?
```

### Case 11: Argo CD Is Down During an Incident
```
EDGE CASE 11: WRITER UNAVAILABLE
Trigger: Fix needed, Argo CD unhealthy
├── Check: Fix is traffic-only (abort canary, shift weight)?
│   ├── YES ──> Argo Rollouts abort (separate controller)                  [L]
│   └── NO ──> break-glass write path: time-boxed, audited, two-person    [L]
└── After recovery: commit the change to Git BEFORE Argo CD resumes sync
    (otherwise the next sync reverts the fix)
```

### Case 12: Leaver Holds an Active JIT Grant
```
EDGE CASE 12: IDENTITY REVOKED MID-SESSION
Trigger: IdP group removal
├── Group-based RBAC ──> access ends on next authorization check           [C V-28]
├── Active exec sessions ──> terminate via session controller              [L]
└── Owned workloads ──> ownership transfer task to team lead before group deletion
```

---
