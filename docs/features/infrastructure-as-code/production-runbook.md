# Infrastructure as Code — Production Handling & Go-Live Gates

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

## SCM configuration

The generate stage commits the rendered stack config through the SCM port. GitHub and GitLab are real adapters driven by the tenant's own source-control data, entered in the frontend and stored by source-control-integration; no provider value is server configuration:

- A tenant registers a source-control connection (GitHub or GitLab, token credential held in secrets management) and a repository with service ref `infrastructure-as-code` and the `write-branch` purpose. The repository's default branch is the commit branch; the connection's base URL (or the provider default) is the host.
- At call time the bridge `src/app/bridges/iac__source_control.bridge.go` resolves the calling tenant's usable connections and active repositories. A tenant with a GitHub repository commits to GitHub, with a GitLab repository to GitLab, with both to both (the returned source ref is the first target's). With none, or with `iac.kill_switch.scm` set, the port answers 503 (dependency not configured).
- The only server settings are the repository layout `iac.stack_root_path` and `iac.stack_file_name`; the file path is `<stack_root_path>/<tenantId>/<stackKey>/<stack_file_name>` and an empty `stack_file_name` keeps the port fail-closed.
- The commit message ends with an `Idempotency-Key: <key>` trailer. A retry finds that trailer in the file's branch history and returns the existing commit without writing. Call deadlines come from the caller's context (pipeline step timeout) and the shared resilience executor.

## Wired Cross-Feature Bridges

In addition to `iac__source_control.bridge.go`, `src/app/compose.go` wires:
- `src/app/bridges/iac__secrets.bridge.go` (`NewIaCSecretsBridge`): resolves and revokes tenant-scoped cloud connector tokens via `secrets-management` (fail-closed when nil; zeroizes retrieved secret values).
- `src/app/bridges/iac__policy.bridge.go` (`NewPolicyTerraformPlanBridge`, `NewIaCPolicyCheckBridge`): exposes Terraform plans to `policy-as-code` for evaluation and invokes `CheckPlanPolicies` back from `infrastructure-as-code` (fail-closed on nil/disabled/deadline exhaustion).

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
