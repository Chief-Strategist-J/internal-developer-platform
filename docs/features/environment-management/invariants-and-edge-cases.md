# Environment Management — Invariants, Edge Cases & Failure Points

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
