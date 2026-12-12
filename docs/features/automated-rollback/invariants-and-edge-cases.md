# Automated Rollback — Invariants, Edge Cases & Failure Points

## Invariants

Fourteen invariants; RB-01 to RB-04 are the ones whose breach turns a rollback into a second incident.

| ID | Invariant | Why | Enforce | Detect | Production handling |
| --- | --- | --- | --- | --- | --- |
| RB-01 | Traffic leaves the canary before its pods are removed | Removing pods first sends users to dead endpoints | Abort sets weight 0 first; abort delay ≥ mesh drain time | Requests to canary after scale-down | PAGE platform; raise abort delay |
| RB-02 | Rollback never runs a destructive migration | Data loss or corruption | Forward-only expand/contract; contract releases not canary-eligible | Release with contract step on canary path | Block release in CI |
| RB-03 | A missing or erroring signal is never treated as healthy | Silent promotion of a bad release | Error and Inconclusive never promote; consecutive-error limit set explicitly | Promotions with errored measurements | PAGE platform; review template |
| RB-04 | After an abort, Git is reverted within `cfg.rb.git_sync` | Degraded Rollout and stale Git invite a re-deploy of the bad SHA | Revert bot opens signed PR on abort | Aborted Rollout without revert PR | PAGE on-call |
| RB-05 | A rolled-back SHA is not redeployed without a new commit | Same failure repeats | Freeze per service until a new SHA; Argo CD won't retry a failed SHA anyway | Deploy of a SHA marked rolled back | Block in CI |
| RB-06 | Repeat rollbacks open a breaker | Rollback loops during shared outages | Breaker after `cfg.rb.max_per_window`; human required | Rollback count per window | PAGE on-call |
| RB-07 | Canary and stable are compared under the same dependencies | Dependency blips look like regressions | Canary-vs-stable analysis, not absolute thresholds | Rollbacks where stable degraded equally | Review threshold; suppress |
| RB-08 | Every tier-critical release has analysis on every step | A step without analysis promotes blind | GIT-04 admission rule | Rollout step without analysis | Reject at admission |
| RB-09 | Rollback target is the stable ReplicaSet, verified healthy | Rolling back to something that no longer boots | Fast-track only to stable or rollback window; config compatibility tested | Stable pods not Ready after abort | PAGE; RB edge case EC-R06 |
| RB-10 | Forensic data follows its data class | Heap dumps and logs carry citizen data | Capture into restricted store; heap dumps need security approval | Dump outside restricted store | PAGE security |
| RB-11 | Quarantined pods receive no traffic and reach nothing | A live failing pod can still act | Label removal from Service plus deny-all network policy | Quarantined pod with traffic | PAGE platform |
| RB-12 | Every abort, revert and approval is attributable | Audit trail for releases | Events + PR history to audit sink | Abort without linked revert record | TICKET platform |
| RB-13 | Analysis templates are versioned and reviewed like code | A loosened threshold disables rollback quietly | Templates in platform repo with security/owner review | Threshold change without review | Revert |
| RB-14 | Rollback time counts against RTO | Slow rollback breaches tier targets | Measured per tier in drills | Drill time vs B-2 | TICKET owner |

### Invariant enforcement trees

One tree per invariant whose breach turns a rollback into a second incident.

```text
RB-01 — TRAFFIC BEFORE PODS
Trigger: abort (automatic or manual)
├── Action 1: set canary weight 0 in the mesh route (Argo Rollouts is sole writer)
├── Action 2: wait cfg.rb.drain
├── Check: requests reaching canary == 0?
│   ├── NO  ──> hold canary pods; PAGE platform; never scale down early
│   └── YES ──> continue
├── Check: stable available replicas == desired?
│   ├── NO  ──> wait; scale-down blocked until stable is full
│   └── YES ──> continue
└── Action 3: scale canary down after abortScaleDownDelaySeconds (≥ drain)
```

```text
RB-02 — NO DESTRUCTIVE MIGRATION ON ROLLBACK
Trigger: release PR (CI)
├── Parse migration metadata
├── Check: any contract step (drop column/table, rename, type narrowing, NOT NULL on existing)?
│   ├── YES ──> mark release NOT_CANARY_ELIGIBLE
│   │   ├── Check: previous release already stopped using the old shape (expand shipped)?
│   │   │   ├── NO  ──> [CI FAIL: ship expand first]
│   │   │   └── YES ──> manual release path; rollback = fix-forward only
│   └── NO  ──> expand-only: both versions run on the new schema ──> canary allowed
└── Rule: no down-migration ever runs automatically in production
```

```text
RB-03 — NO SILENT PASS
Trigger: AnalysisTemplate created or changed
├── Check: successCondition AND failureCondition both defined?
│   ├── NO  ──> [CI FAIL: undefined result band]
│   └── YES ──> continue
├── Check: empty / NaN query result handled explicitly?
│   ├── NO  ──> [CI FAIL: empty result must map to Inconclusive or Error]
│   └── YES ──> continue
├── Check: failureLimit, inconclusiveLimit, consecutiveErrorLimit set explicitly?
│   ├── NO  ──> [CI FAIL: defaults are 0 / 0 / 4 and must be a decision]
│   └── YES ──> continue
└── Check: threshold loosened vs previous version?
    ├── YES ──> requires service owner + platform review
    └── NO  ──> merge
```

```text
RB-04 / RB-05 — GIT CATCHES UP; SAME SHA NEVER RETURNS
Trigger: Rollout enters ABORTED
├── Action: mark SHA as rolled_back in release ledger
├── Action: bot opens signed revert PR to last good SHA
├── Action: service frozen (only the revert PR may merge)
├── Check: revert merged within cfg.rb.git_sync?
│   ├── NO  ──> PAGE on-call; escalate approver
│   └── YES ──> Argo CD sync ──> Rollout Healthy
└── Later: CI rejects any deploy of a SHA marked rolled_back; freeze lifts on new approved SHA
```

```text
RB-06 — ROLLBACK BREAKER
Trigger: rollback recorded for a service
├── Count rollbacks for this service in cfg.rb.window
├── Check: count > cfg.rb.max_per_window?
│   ├── YES ──> BREAKER OPEN
│   │   ├── Freeze all deploys for the service (and dependants if shared cause suspected)
│   │   ├── PAGE on-call + platform
│   │   └── Reset only by human with recorded cause
│   └── NO  ──> normal freeze rules
└── Check: several services rolled back in the same window?
    └── YES ──> suspect platform or dependency cause; open platform incident
```

```text
RB-10 / RB-11 — FORENSICS WITHOUT EXPOSURE
Trigger: abort, forensic capture requested
├── Capture: logs, traces, profiles, AnalysisRun ──> restricted store (data class of service)
├── Check: keep a live pod?
│   ├── YES ──> remove Service labels; apply deny-all network policy; expiry cfg.rb.quarantine
│   └── NO  ──> scale down with canary
├── Check: heap / core dump needed?
│   ├── YES ──> security approval ──> dump to restricted store ──> access audited
│   └── NO  ──> skip
└── Expiry: quarantined pod deleted; forensic data retained per B-1
```

## Critical edge cases

Fifteen cases where a rollback engine either fires wrongly, fails to fire, or fires and makes things worse.

| # | Edge case | What goes wrong | Handling |
| --- | --- | --- | --- |
| EC-R01 | Low-traffic canary returns empty metrics | Treated as error → abort with no evidence of regression | Minimum sample rule; synthetic probes; empty result handled explicitly in the query |
| EC-R02 | Dependency outage hits canary and stable together | Rollback of a healthy release | Canary-vs-stable comparison (RB-07); peer check as second signal |
| EC-R03 | Metrics backend down during canary | Errors pile up; abort or stall | Consecutive-error limit aborts safely to stable; platform PAGE for the backend |
| EC-R04 | Inconclusive result at night | Rollout paused indefinitely at partial traffic | Inconclusive pages on-call; pause timeout `cfg.rb.inconclusive_max` then abort |
| EC-R05 | Abort completed, Git still has bad SHA | Next sync or a careless promote redeploys it | Revert PR within `cfg.rb.git_sync` (RB-04); freeze (RB-05) |
| EC-R06 | Stable can't boot (config or secret removed by the new release) | Both versions down | Config and secrets versioned with releases; removals only in a later contract release; Sev-1 path |
| EC-R07 | Release included a contract migration | Rollback breaks against the new schema | Contract releases not canary-eligible (RB-02); fix-forward only |
| EC-R08 | Bad release already fully promoted | No canary to abort | Git revert; fast-track via rollback window |
| EC-R09 | Autoscaler hides the regression by adding pods | CPU regression looks healthy | Analysis judges per revision, not HPA totals |
| EC-R10 | Abort during a cluster upgrade or node drain | Stable short of capacity | Abort restores stable capacity before scale-down; PDBs respected |
| EC-R11 | Regression only for one region, tenant or cohort | Aggregate metrics stay green | Segmented analysis for tier-critical (region, tenant class) |
| EC-R12 | Slow-burn regression (memory leak, cache drift) | Passes canary steps, fails hours later | Background analysis through soak window; post-promotion SLO burn alert triggers human rollback |
| EC-R13 | Two services released together depend on each other | Rolling one back breaks the other | Contract compatibility both directions; coordinated releases flagged |
| EC-R14 | Argo CD down when revert is needed | Git revert can't sync | Abort already protects users; break-glass path; sync once Argo CD returns |
| EC-R15 | Forensic pod kept running holds sensitive data | Data exposure, cost | Isolation + expiry `cfg.rb.quarantine`; captured data in restricted store |

### Edge case decision trees

The seven edge cases most likely to cause a wrong decision, drawn out step by step.

```text
EC-R01 — LOW-TRAFFIC CANARY
Trigger: analysis window ends
├── Check: canary requests in window ≥ cfg.rb.min_sample?
│   ├── YES ──> normal comparison with stable
│   └── NO
│       ├── Check: synthetic probe job configured for this service?
│       │   ├── YES ──> run probes against canary + stable ──> compare
│       │   └── NO  ──> INCONCLUSIVE ──> pause ──> PAGE (never auto-promote)
│       └── Check: query returned empty?
│           └── Treated as Inconclusive by template, not Error (avoids abort on no data)
```

```text
EC-R02 — DEPENDENCY OUTAGE VS REGRESSION
Trigger: error spike during canary
├── Check: stable error ratio rose by a similar amount in the same window?
│   ├── YES ──> shared cause (dependency, platform)
│   │   ├── Pause canary (don't abort a healthy release)
│   │   ├── Check: peer services also degraded?
│   │   │   ├── YES ──> open platform / dependency incident
│   │   │   └── NO  ──> investigate dependency used by this service only
│   │   └── Resume when stable recovers; analysis restarts the step
│   └── NO  ──> regression isolated to canary ──> abort
└── Note: canary-vs-stable comparison makes this automatic; peer check is the second signal
```

```text
EC-R04 — INCONCLUSIVE AT NIGHT
Trigger: AnalysisRun Inconclusive ──> Rollout paused at partial weight
├── PAGE on-call with measurements and current weight
├── Check: on-call decides within cfg.rb.inconclusive_max?
│   ├── PROMOTE ──> record reason (why safe) ──> resume
│   ├── ABORT   ──> Tier 3 abort
│   └── NO DECISION ──> automatic abort (partial traffic never left indefinitely)
└── Review: repeated Inconclusive ──> fix template band or sample size
```

```text
EC-R06 — STABLE CANNOT BOOT AFTER ABORT
Trigger: stable pods not Ready after abort
├── SEV-1: both versions failing
├── Check: did the new release remove or change config, secrets, schema the stable reads?
│   ├── CONFIG/SECRET ──> restore previous version from secret store / Git ──> restart stable
│   ├── SCHEMA        ──> fix-forward on new version (rollback impossible) ──> data owners
│   └── OTHER (node, image, registry) ──> platform incident runbooks
├── Check: Argo CD available for the fix?
│   ├── YES ──> signed fix commit
│   └── NO  ──> break-glass path; commit to Git before sync resumes
└── Prevent: Tier 2 pre-flight blocks removals the stable version still needs
```

```text
EC-R08 — REGRESSION AFTER FULL PROMOTION
Trigger: SLO burn alert during soak, or owner report
├── Check: burn rate confirms regression (not dependency)?
│   ├── NO  ──> dependency incident path
│   └── YES ──> continue
├── Check: new version wrote data the old version can't read?
│   ├── YES ──> fix-forward only
│   └── NO  ──> continue
├── Action: on-call opens Git revert
├── Check: target within rollbackWindow?
│   ├── YES ──> fast-track, minutes
│   └── NO  ──> full canary back to old version
└── Freeze + incident record as for an abort
```

```text
EC-R11 — REGRESSION IN ONE SEGMENT ONLY
Trigger: aggregate canary metrics green
├── Tier-critical services: analysis also split by region and tenant class
├── Check: any segment breaches its threshold with sample ≥ cfg.rb.min_sample?
│   ├── YES ──> abort (one broken segment is a broken release)
│   └── NO  ──> continue
└── Segments too small ──> synthetic probes per segment
```

```text
EC-R12 — SLOW-BURN REGRESSION (leak, cache drift)
Trigger: canary steps passed
├── Background analysis continues through soak window cfg.rb.soak
│   ├── Memory growth slope per pod vs stable
│   ├── Restart count, GC pause, connection pool saturation
│   └── Error budget burn rate
├── Check: trend breaches during soak?
│   ├── YES ──> abort (still in rollout) or EC-R08 path (after promotion)
│   └── NO  ──> promotion final
```

## Critical failure points

Ten failures of the rollback system itself, ordered by impact.

| # | Failure | Impact | Handling | Detection |
| --- | --- | --- | --- | --- |
| CF-R01 | Rollback executes a destructive down-migration | Data loss | Forward-only policy (RB-02); no down-migrations in production | Migration audit |
| CF-R02 | Analysis silently passes (loosened threshold, wrong query, errors ignored) | Bad release fully promoted | Reviewed templates (RB-13); Error/Inconclusive never promote (RB-03) | Post-promotion SLO burn |
| CF-R03 | Pods removed before traffic moved | User-facing errors during rollback | Weight first, abort delay ≥ drain (RB-01) | Errors on canary endpoints after abort |
| CF-R04 | Rollback loop during a shared outage | Release churn, prolonged outage | Breaker (RB-06); canary-vs-stable comparison | Rollbacks per window |
| CF-R05 | Git left on the bad SHA | Redeploy of the failed release | Revert bot + freeze (RB-04, RB-05) | Aborted Rollouts without revert PR |
| CF-R06 | Stable version can't run anymore | Both versions down | Compatible config/secrets; contract changes delayed | Stable not Ready after abort |
| CF-R07 | Rollouts controller down | No aborts, no progression | Controller HA; Rollouts already paused stay safe | Controller health alert |
| CF-R08 | Metrics provider down | Analysis errors; aborts or pauses | Error limit aborts to stable; provider HA | Provider error rate |
| CF-R09 | Forensic data leaked | Citizen data exposure | Restricted store, approval for dumps (RB-10) | Access audit on forensic store |
| CF-R10 | Revert PR blocked by approvals at night | Degraded state persists | On-call is an approver; break-glass approval path | Revert PR age |

### Failure handling tree

When the rollback machinery itself breaks, users must still end up on a safe version; this tree shows the fallback at each layer.

```text
ROLLBACK SYSTEM FAILURES — HANDLING TREE
│
├── Rollouts controller down (CF-R07)
│   ├── Effect: no new steps, no aborts; mesh weights stay where they are
│   ├── Check: a canary is mid-step with traffic?
│   │   ├── YES ──> on-call sets mesh weight to stable via break-glass route change
│   │   └── NO  ──> safe; restore controller (HA replicas, leader election)
│   └── After restore: controller resumes from Rollout status; verify each in-flight Rollout
│
├── Metrics provider down (CF-R08)
│   ├── Effect: measurements Error
│   ├── consecutiveErrorLimit reached ──> abort to stable (safe default)
│   └── PAGE platform; freeze new releases until provider healthy
│
├── Argo CD down during revert (EC-R14)
│   ├── Effect: users already on stable (abort done); Git revert can't sync
│   └── Wait for Argo CD; if a fix is urgent ──> break-glass apply + commit before sync resumes
│
├── Revert bot fails (CF-R05)
│   ├── Detect: aborted Rollout without revert PR after cfg.rb.bot_timeout
│   └── On-call opens revert manually (signed); bot incident ticket
│
├── Analysis passed a bad release (CF-R02)
│   ├── Detect: SLO burn after promotion
│   ├── Handle: EC-R08 path
│   └── Learn: template gap fixed via reviewed PR; add failing case to template tests
│
├── Both versions failing (CF-R06)
│   └── EC-R06 path; Sev-1
│
└── Mesh route not applied (traffic still on canary after abort)
    ├── Detect: Tier 3 step 2 check fails
    ├── Keep canary pods up (never scale down with traffic on them)
    └── PAGE platform; fix route; then scale down
```
