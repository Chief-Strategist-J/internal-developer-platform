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


## Split Reference Documents

- [Invariants, Edge Cases & Failure Points](./invariants-and-edge-cases.md)
- [Production Handling & Go-Live Gates](./production-runbook.md)
