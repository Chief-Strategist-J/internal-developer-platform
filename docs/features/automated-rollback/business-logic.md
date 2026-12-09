# Automated Rollback — Detect, Decide, Revert, Confirm

Nov 28, 2026 · @Chief

> **Implementation status (`2026-12-09`)**: see the section "Implementation status notes" at the end of this file. `D-RB-QUARANTINE`, `D-RB-EXTERNAL` and `D-RB-FLAGS` are decided in [adr.md](./adr.md) (ADR-001 to ADR-003); the other items below still carry their provisional defaults.

## Pending selections

Ten choices are open. D-RB-MIGRATE and D-RB-QUARANTINE carry the most risk: one decides whether rollback can lose data, the other whether forensic capture leaks government data.

| ID | Decision | Options | Provisional default | Decider |
| --- | --- | --- | --- | --- |
| D-RB-AUTO | Which tiers abort automatically | All tiers · stateless only · human gate everywhere | Auto-abort during canary for every tier; after promotion, automatic only for stateless | Core developer + business owner |
| D-RB-SIGNALS | Rollback signals per tier | Error ratio, latency, saturation, business SLO; absolute vs canary-vs-stable | Canary compared with stable on error ratio and latency; business SLO for tier-critical | Core developer + service owner |
| D-RB-REVERT | How Git catches up after an abort | Bot opens signed revert PR · bot auto-merges · human writes it | Bot opens signed revert PR; on-call approves | Core developer |
| D-RB-POSTPROMO | Rollback after full promotion | Git revert only · Git revert with rollback window fast-track | Git revert; rollback window of `cfg.rb.window` revisions for fast-track | Core developer |
| D-RB-MIGRATE | Schema changes vs rollback | Forward-only expand/contract · tested down-migrations | Forward-only expand/contract; no automatic down-migrations in production | Core developer + data owners |
| D-RB-QUARANTINE | Forensic capture of the failing version | Keep one isolated pod · capture logs and profiles then delete · heap dumps | Logs, traces and profiles captured; one pod isolated by network policy for `cfg.rb.quarantine`; heap dumps only with security approval | Escalate (security) |
| D-RB-FREEZE | Deploy freeze after a rollback | Per service until fix · per service + breaker after repeats · platform-wide | Per-service freeze until a new SHA; breaker after `cfg.rb.max_per_window` rollbacks | Core developer |
| D-RB-EXTERNAL | Separating dependency outages from regressions | Peer-service comparison · canary-vs-stable comparison · both | Canary vs stable first (same dependencies); peer check as a second signal | Core developer |
| D-RB-FLAGS | Feature flags as a faster rollback for behaviour changes | None · platform flag service · per-team | None until a flag system is chosen | Core developer |
| B-2 | RTO per tier | From decision register | Rollback time counts against it | Escalate |

## Business tree

Automated rollback exists to shrink the time citizens see a bad release, without ever trading that speed for lost data or a hidden failure.

```text
AUTOMATED ROLLBACK — BUSINESS TREE
│
├── 1. PURPOSE & VALUE
│   ├── A bad release reaches as few users as possible, for as short a time as possible
│   ├── Recovery is automatic during canary, deliberate after promotion
│   ├── Rollback never loses or corrupts data
│   └── Every rollback leaves evidence: what failed, what was reverted, who approved
│
├── 2. ACTORS & WHAT THEY OWN
│   ├── Service owner → rollback signals and thresholds for their service; fix-forward
│   ├── On-call → approves the revert PR; decides on post-promotion rollbacks
│   ├── Platform team → Rollouts, analysis templates, revert bot, freeze breaker
│   ├── Data owners → schema change policy (D-RB-MIGRATE)
│   ├── Security → forensic capture rules (D-RB-QUARANTINE)
│   └── Business owner → tier and RTO (B-2) that rollback time counts against
│
├── 3. OFFERINGS
│   ├── Automatic canary abort on failed analysis (traffic back to stable)
│   ├── Revert PR opened automatically so Git matches what is running
│   ├── Post-promotion rollback via Git revert with fast-track
│   ├── Per-service deploy freeze and repeat-rollback breaker
│   └── Forensic bundle: logs, traces, profiles, analysis results
│
├── 4. BUSINESS RULES
│   ├── Traffic moves before pods are removed
│   ├── A missing or erroring signal never counts as healthy
│   ├── Schema changes are forward-only; rollback never runs a destructive migration
│   ├── Git is the source of truth; a live abort is followed by a Git revert
│   ├── The same SHA is not redeployed after rollback without a new decision
│   └── Forensic data follows the data class of what it captured
│
├── 5. LIFECYCLE
│   ├── Release → canary steps with analysis
│   ├── Detect → canary vs stable comparison fails, errors or is inconclusive
│   ├── Decide → abort (auto) or pause for human (inconclusive)
│   ├── Revert → traffic to stable, canary scaled down, revert PR opened
│   ├── Confirm → stable healthy, Git reconciled, Rollout Healthy
│   └── Learn → forensic bundle, incident review, fix-forward
│
├── 6. BUSINESS RISKS
│   ├── Rollback that corrupts or loses data (destructive migration)
│   ├── False rollbacks from dependency blips eroding trust in releases
│   ├── Abort that looks finished while Git still holds the bad version
│   ├── Rollback loops during a shared outage
│   └── Forensic capture exposing citizen data
│
└── 7. KPIs
    ├── Time from regression to traffic on stable
    ├── Users exposed to a bad canary (traffic share × duration)
    ├── False rollback rate
    ├── Time from abort to Git reconciled
    └── Rollbacks with data impact (target: 0)
```

## At a glance

Analysis at each canary step decides one of three paths; only the failure path is automatic, and it is not finished until Git matches what is running.

&#91;embedded content: rollback flow · analysis to healthy\]

The gap between Abort and Healthy is where most rollback incidents happen: users are safe, but Git still points at the version that failed.

## How it works with Argo Rollouts and Argo CD

An abort and a rollback are different operations. An abort returns traffic to stable but leaves the Rollout Degraded, because its desired template — and Git — still describe the rejected version. Rollback is only complete when Git is reverted and everything converges.

### 1. Detect (during canary)

- **Analysis runs** at each canary step and in the background, comparing canary with stable.
- **Outcomes:** Successful continues; Failed aborts; Error aborts after the consecutive-error limit (default 4); Inconclusive pauses for a human.
- **Failure limit** defaults to 0, so a single failed measurement fails the metric unless raised.
- **Empty query results:** some providers treat "no values" as an error, so a low-traffic canary can abort for lack of data.
- **Progress deadline:** exceeding it marks the Rollout failed, but does not abort unless `progressDeadlineAbort` is set (default false).

### 2. Abort (automatic)

1. Traffic weight to canary set to 0; stable receives everything.
2. Canary ReplicaSet scaled down after the abort delay — 30 seconds by default with traffic routing; 0 keeps it running indefinitely.
3. Rollout status becomes Degraded; the bad revision cannot progress.

### 3. Reconcile Git (bot + on-call)

- Argo CD still holds the bad SHA. Under automated sync, Argo CD refuses an imperative rollback, and it won't retry a failed sync of the same SHA.
- The revert bot opens a signed revert PR; on-call approves; Argo CD syncs the reverted manifest; the Rollout fast-tracks back to the stable ReplicaSet and becomes Healthy.

### 4. After full promotion

- No canary is left to abort. Rollback is a Git revert.
- With `rollbackWindow` set, returning to one of the last N revisions skips steps and analysis (fast-track). Without it, the revert goes through the full canary again.

### 5. Schema migrations

- Forward-only, expand/contract: every release must run against both the old and new schema.
- A release containing a contract step (drop, rename, type narrowing) is not canary-eligible and is never auto-rolled back past its migration.

### 6. Forensics

- Logs, traces, profiles and the AnalysisRun results are captured automatically into the incident record.
- One aborted pod can be kept isolated (network policy deny-all) for `cfg.rb.quarantine`; heap dumps only with security approval because they contain citizen data.

## Rollback engine decision tree

The whole engine in one tree, from supervision to freeze. Tier numbers match the sections above; `cfg.*` values are owned per tier.

```text
AUTOMATED ROLLBACK ENGINE — DECISION TREE (Argo Rollouts + Argo CD, GKE)
│
├── TIER 1 — SUPERVISION [P0]
│   └── Trigger: Rollout enters a canary step, background analysis, or soak window
│       ├── Signals (canary compared with stable, same dependencies)
│       │   ├── S1 Pod health: CrashLoopBackOff, OOMKilled, not Ready
│       │   ├── S2 Error ratio delta (canary − stable) > cfg.rb.err_delta
│       │   ├── S3 Latency ratio p99(canary) / p99(stable) > cfg.rb.lat_ratio
│       │   ├── S4 Saturation (CPU throttling, memory) per revision, not HPA totals
│       │   └── S5 Business SLO for tier-critical (segmented by region / tenant class)
│       ├── Check: sample size ≥ cfg.rb.min_sample?
│       │   ├── NO ──> synthetic probes configured?
│       │   │   ├── YES ──> evaluate synthetic + organic
│       │   │   └── NO  ──> INCONCLUSIVE (never PASS)
│       │   └── YES ──> evaluate conditions
│       └── Measurement outcome
│           ├── SUCCESSFUL   ──> continue step
│           ├── FAILED       ──> failures > failureLimit (default 0)? ──> TIER 3 abort
│           ├── ERROR        ──> consecutive errors > limit (default 4)? ──> TIER 3 abort
│           └── INCONCLUSIVE ──> Rollout pauses ──> PAGE on-call ──> timeout ──> abort
│
├── TIER 2 — ELIGIBILITY & SAFETY PRE-FLIGHT [P0]  (evaluated in CI, before canary starts)
│   ├── Check: release contains a contract migration (drop, rename, narrow)?
│   │   ├── YES ──> [NOT CANARY-ELIGIBLE: fix-forward only; manual release path]
│   │   └── NO  ──> continue
│   ├── Check: release removes config keys or secrets the stable version reads?
│   │   ├── YES ──> [BLOCK: removals only in a later release, after stable is retired]
│   │   └── NO  ──> continue
│   ├── Check: every canary step has analysis (GIT-04)?
│   │   ├── NO  ──> [REJECT at admission]
│   │   └── YES ──> continue
│   ├── Check: service frozen or breaker open?
│   │   ├── YES ──> [BLOCK until new SHA + approval]
│   │   └── NO  ──> continue
│   └── Check: stable ReplicaSet exists and is Healthy?
│       ├── NO (first deploy) ──> [no automatic rollback target: manual gate on first release]
│       └── YES ──> canary may start
│
├── TIER 3 — ABORT EXECUTION [P0]  (automatic, Argo Rollouts)
│   ├── Step 1  Traffic: canary weight ──> 0; stable receives 100%
│   ├── Step 2  Verify: canary request rate == 0 for cfg.rb.drain
│   │   ├── NO  ──> keep canary up; PAGE platform (mesh route not applied)
│   │   └── YES ──> continue
│   ├── Step 3  Capacity: stable at full replicas before canary scale-down
│   ├── Step 4  Forensics: capture logs, traces, profiles, AnalysisRun results
│   │   └── Optional: isolate one pod (no Service, deny-all network policy) for cfg.rb.quarantine
│   ├── Step 5  Scale down canary after abortScaleDownDelaySeconds (default 30 s)
│   └── State: ABORTED (Rollout Degraded; users safe; Git still on bad SHA)
│
├── TIER 4 — GIT RECONCILIATION [P0]  (bot + on-call)
│   ├── Bot opens signed revert PR to last good SHA within seconds of abort
│   ├── Check: on-call approves within cfg.rb.git_sync?
│   │   ├── NO  ──> escalate; break-glass approver
│   │   └── YES ──> merge ──> Argo CD syncs ──> Rollout fast-tracks to stable RS
│   ├── Check: Rollout Healthy AND Git SHA == running revision?
│   │   ├── NO  ──> PAGE on-call (drift between Git and cluster)
│   │   └── YES ──> State: ROLLED_BACK
│   └── Never: argocd app rollback under auto-sync (refused); kubectl undo (reverted by sync)
│
├── TIER 5 — POST-PROMOTION ROLLBACK [P1]  (human-initiated)
│   ├── Trigger: SLO burn alert during soak, or owner report
│   ├── Check: target within rollbackWindow revisions?
│   │   ├── YES ──> Git revert ──> fast-track (steps and analysis skipped)
│   │   └── NO  ──> Git revert ──> full canary with analysis
│   └── Check: data written by the new version readable by the old one?
│       ├── NO  ──> [STOP: fix-forward; rollback would corrupt reads]
│       └── YES ──> proceed
│
└── TIER 6 — FREEZE, NOTIFY, LEARN [P0 / P1]
    ├── Freeze: service locked to stable until a new SHA is approved
    ├── Breaker: rollbacks in window > cfg.rb.max_per_window ──> freeze + PAGE
    ├── Notify: on-call with revert PR link, AnalysisRun summary, forensic bundle link
    ├── Record: abort, approvals, SHAs, timings ──> audit sink (B-1 retention)
    └── Learn: incident review; false rollback? ──> template change via reviewed PR
```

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

## Production handling

The automatic part ends when traffic is back on stable; everything after that is a human-approved, Git-driven process with its own clock.

### SLIs (targets are `cfg.*`)

| SLI | Target |
| --- | --- |
| Regression detected → traffic on stable | ≤ `cfg.rb.detect_to_stable` |
| Abort → revert PR merged and Rollout Healthy | ≤ `cfg.rb.git_sync` |
| False rollback rate (aborts later judged healthy) | ≤ `cfg.rb.false_rate` |
| Rollbacks with data impact | 0 |
| Inconclusive pauses older than `cfg.rb.inconclusive_max` | 0 |

### Alerts

- **PAGE on-call:** abort occurred (with revert PR link); inconclusive pause; breaker opened; stable not Ready after abort.
- **PAGE platform:** Rollouts controller unhealthy; metrics provider errors on tier-critical analysis; quarantined pod receiving traffic.
- **PAGE security:** forensic data outside restricted store.
- **TICKET:** analysis template changed; false rollback recorded; revert PR older than `cfg.rb.git_sync`.

### Runbooks

1. **Automatic abort:** confirm traffic on stable → confirm stable Healthy → approve revert PR → watch Argo CD sync and Rollout become Healthy → open incident with forensic bundle.
2. **Inconclusive pause:** read AnalysisRun measurements → decide promote or abort → record why.
3. **Post-promotion regression:** confirm with SLO burn → revert in Git → fast-track if within rollback window → verify.
4. **Both versions failing:** Sev-1 → check removed config/secrets/schema → restore compatibility → break-glass if Argo CD blocked.
5. **Breaker open:** freeze service → find shared cause (dependency, platform) → reset breaker after fix with approval.

#### Runbook trees

The same five runbooks as on-call decision trees.

```text
RUNBOOK 1 — AUTOMATIC ABORT (on-call paged)
├── Check: traffic on stable 100%?
│   ├── NO  ──> mesh route path in Failure handling tree
│   └── YES ──> continue
├── Check: stable Healthy at full replicas?
│   ├── NO  ──> EC-R06 (Sev-1)
│   └── YES ──> continue
├── Open revert PR (from page link) ──> check diff is exactly the revert ──> approve
├── Watch: Argo CD synced? Rollout Healthy? Git SHA == running?
│   ├── NO  ──> drift investigation (who else wrote?)
│   └── YES ──> close page
└── Open incident record with forensic bundle; assign owner for fix-forward
```

```text
RUNBOOK 2 — INCONCLUSIVE PAUSE
├── Read AnalysisRun: which metric, which values, sample size
├── Check: values inside success band but sample small?
│   ├── YES ──> run synthetic probes ──> re-evaluate
│   └── NO  ──> continue
├── Check: values trending toward failure?
│   ├── YES ──> abort
│   └── NO  ──> promote with written reason
└── Ticket: tune template so this case is decided automatically next time
```

```text
RUNBOOK 3 — POST-PROMOTION REGRESSION
├── Confirm with SLO burn + canary-era comparison
├── Data compatibility check (old version reads new data?)
│   ├── NO  ──> fix-forward
│   └── YES ──> Git revert
├── Within rollbackWindow? ──> fast-track : full canary
└── Verify SLO recovers; freeze; incident record
```

```text
RUNBOOK 4 — BOTH VERSIONS FAILING (Sev-1)
├── Declare Sev-1; incident commander assigned
├── Identify what changed outside the image (config, secrets, schema, dependency)
├── Restore the missing piece for stable ──> restart stable
├── If schema contract caused it ──> fix-forward with data owners
└── Post-incident: Tier 2 pre-flight rule added for this cause
```

```text
RUNBOOK 5 — BREAKER OPEN
├── Confirm freeze in place for the service
├── Check: other services rolled back in same window?
│   ├── YES ──> platform / dependency incident
│   └── NO  ──> service-level cause
├── Fix cause ──> new SHA ──> approval with cause recorded
└── Reset breaker (human, audited)
```

### Cadence and ownership

- **Per release:** analysis on every step; contract-migration check in CI.
- **Weekly:** false rollbacks and inconclusive pauses reviewed per service.
- **Monthly:** rollback game day per tier-critical service (inject regression, measure detect-to-stable and git-sync).
- **Owners:** platform (controller, templates, bot, breaker), service owners (signals, thresholds, fixes), on-call (approvals), security (forensics).

## Roadmap and go-live gates

Exit gates, not dates; the template's ML-predictive phase is left out until the basic loop has a measured false-rollback rate.

| Phase | Scope | Exit gate |
| --- | --- | --- |
| 0 — Safe abort | Canary-vs-stable analysis on every step; explicit error, failure and inconclusive limits; abort delay ≥ drain | Injected regression returns traffic to stable within `cfg.rb.detect_to_stable` with no user errors during abort |
| 1 — Git reconciliation | Revert bot, signed PRs, on-call approval, per-service freeze | Abort → Healthy via Git within `cfg.rb.git_sync` in a drill |
| 2 — Data safety | Expand/contract policy in CI; contract releases off the canary path | No release with a contract step reaches canary in a month |
| 3 — Breaker and forensics | Repeat-rollback breaker; isolated pod; restricted forensic store | Shared-outage drill opens breaker without a loop; forensic data stays in restricted store |
| 4 — Post-promotion | Rollback window fast-track; SLO burn alerts during soak | Fast-track revert drill meets B-2 for tier-critical |

```text
AUTOMATED ROLLBACK — DELIVERY ROADMAP TREE (exit gates, no dates)
│
├── PHASE 0 — SAFE ABORT [P0]
│   ├── Canary-vs-stable AnalysisTemplates per tier (error ratio, latency, saturation)
│   ├── Explicit failureLimit / inconclusiveLimit / consecutiveErrorLimit
│   ├── Empty-result handling; minimum sample; synthetic probes for low traffic
│   ├── abortScaleDownDelaySeconds ≥ mesh drain time
│   └── EXIT: injected regression ──> traffic on stable within cfg.rb.detect_to_stable, no user errors
│
├── PHASE 1 — GIT RECONCILIATION [P0]
│   ├── Revert bot with signing key listed in the Argo CD project
│   ├── Release ledger marks rolled_back SHAs; CI blocks redeploy
│   ├── Per-service freeze until new approved SHA
│   └── EXIT: abort ──> Healthy via Git within cfg.rb.git_sync in a drill
│
├── PHASE 2 — DATA SAFETY [P0]
│   ├── Migration metadata parser in CI (expand vs contract)
│   ├── Contract releases routed off the canary path
│   ├── Config / secret removal check against stable's needs
│   └── EXIT: zero contract steps reach canary for a month
│
├── PHASE 3 — BREAKER & FORENSICS [P1]
│   ├── Rollback breaker per service + cross-service correlation
│   ├── Isolated pod + deny-all policy + expiry
│   ├── Restricted forensic store; dump approval workflow
│   └── EXIT: shared-outage drill opens breaker without a loop; no forensic data outside store
│
└── PHASE 4 — POST-PROMOTION & SEGMENTS [P1]
    ├── rollbackWindow fast-track; SLO burn alerts through soak
    ├── Segmented analysis (region, tenant class) for tier-critical
    └── EXIT: fast-track revert drill meets B-2; segment-only regression caught in drill
```

**Go-live gates**

- [ ] D-RB-MIGRATE and D-RB-QUARANTINE decided with data owners and security
- [ ] RB-01 to RB-14 enforced with detection
- [ ] Rollback game day passed for every tier-critical service
- [ ] On-call trained on runbooks 1–5

## Sources checked

| Claim used in this doc | Source |
| --- | --- |
| Canary with traffic routing scales the aborted ReplicaSet down after 30 s by default; 0 keeps it running | [Argo Rollouts: Scaledown on aborted rollout](https://argo-rollouts.readthedocs.io/en/latest/features/scaledown-aborted-rs/) |
| `progressDeadlineAbort` defaults to false; `rollbackWindow` fast-tracks returns to recent revisions | [Argo Rollouts: Rollout specification](https://argoproj.github.io/argo-rollouts/features/specification/) |
| Failure limit defaults to 0, inconclusive limit to 0, consecutive-error limit to 4 | [Argo Rollouts: analysis types (source)](https://github.com/argoproj/argo-rollouts/blob/v1.1.1/pkg/apis/rollouts/v1alpha1/analysis_types.go) |
| Some providers treat an empty result as an error, aborting after the error limit | [Argo Rollouts issue #3503](https://www.Github.com/argoproj/argo-rollouts/issues/3503) |
| An aborted Rollout stays Degraded while Git holds the rejected version; reconciliation needs a revert | [OneUptime: Argo Rollouts abort vs rollback](https://oneuptime.com/blog/post/2026-08-02-argo-rollouts-abort-vs-rollback/view) |
| Inconclusive pauses the Rollout for a human; Error differs from Failed | [OneUptime: AnalysisRun stuck, inconclusive or failing](https://oneuptime.com/blog/post/2026-08-02-argo-rollouts-analysisrun-stuck-inconclusive-failing/view) |
| Argo CD won't retry a failed automated sync of the same SHA and blocks rollback under automated sync | [Argo CD: Automated sync policy](https://argo-cd.readthedocs.io/en/stable/user-guide/auto_sync/) |

## Implementation status notes (`2026-12-09`)

This section records what the code does today against the decisions above. The design tree above is unchanged. Status words: **Implemented**, **Partial**, **Planned**. Details and risks are in [adr.md](./adr.md), [diagrams.md](./diagrams.md) and [failure-cases.md](./failure-cases.md).

| Decision | Provisional default | Status in code |
| --- | --- | --- |
| D-RB-AUTO | Auto-abort during canary for every tier; after promotion automatic only for stateless | **Partial**: the abort is started by `POST /api/v1/automated-rollback/rollbacks` (caller supplies the decision); no component triggers it automatically. Post-promotion rollback is allowed only when the caller asserts `newWritesReadableByOldVersion` (rule `RB-02`) |
| D-RB-SIGNALS | Canary vs stable on error ratio and latency; business SLO for tier-critical | **Implemented in rules** (error delta, latency ratio, pod health, saturation, segment SLO burn, soak) from values the caller sends; the service does not query Prometheus for canary metrics, only for the drain check and the peer check. Synthetic probes (`signals:evaluate`), the first-deploy gate (pre-flight), correlation and notifications are now called by the service, but the probe and notifier are built only when `probe.url` / `notify.routing_key` are set (off by default) |
| D-RB-REVERT | Bot opens signed revert PR; on-call approves | **Partial**: PR is opened through GitHub or GitLab adapters; creating the branch and the signed commit is not done by this feature (known gap) |
| D-RB-POSTPROMO | Git revert; fast-track within `cfg.rb.window` revisions | **Implemented in rules** (`fastTrack` flag); post-promotion workflow lacks a `verify_argocd_converge` handler |
| D-RB-MIGRATE | Forward-only expand/contract | **Implemented as a block**: contract migration blocks canary eligibility and unreadable new writes block post-promotion rollback (`RB-02`) |
| D-RB-QUARANTINE | Logs, traces, profiles captured; one pod isolated; heap dumps need approval | **Decided and implemented** (ADR-001); approver identity comes from the request body |
| D-RB-FREEZE | Per-service freeze plus breaker after `cfg.rb.max_per_window` | **Implemented** (ADR-007); reset approver comes from the request body |
| D-RB-EXTERNAL | Peer check as a second signal | **Decided and implemented** (ADR-002) |
| D-RB-FLAGS | None until a flag system is chosen | **Decided** (ADR-003); an HTTP adapter exists and is used when `rollback.feature_flags.*` is set |
| B-2 | RTO per tier | **Planned**: not verified in code; no per-tier RTO value is read |

Operational notes:

- The status values persisted by the code are `DETECTED`, `PAUSED_INCONCLUSIVE`, `ABORTING`, `ABORTED`, `REVERT_PR_OPENED`, `ROLLED_BACK`, `FAILED`. Names used in older text such as `ABORTED_AWAITING_GIT`, `RECONCILE_TIMED_OUT` or `TRIGGERED` do not exist in code.
- A rollback record is created in `ABORTING`; `DETECTED` and `PAUSED_INCONCLUSIVE` exist in the machine but no service path persists them yet.
- The in-cluster ConfigMap now has the core `rollback:` block; forensics, feature-flag, peer-check, saturation and reaper keys are absent from both the ConfigMap and `config/default.yaml` (known gap, see ADR-011).
