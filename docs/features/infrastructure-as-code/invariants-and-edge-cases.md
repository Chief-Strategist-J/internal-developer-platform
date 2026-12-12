# Infrastructure as Code — Invariants, Edge Cases & Failure Points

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
