# Automated Rollback — Production Handling & Go-Live Gates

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
