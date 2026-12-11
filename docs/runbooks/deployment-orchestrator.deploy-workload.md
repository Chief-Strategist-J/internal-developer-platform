# Runbook: `deployment-orchestrator.deploy-workload` (`O-113`, `I-123`)

## 1. Overview & Ownership
- **Process ID:** `deployment-orchestrator.deploy-workload` (`v1`)
- **Owner Feature:** `deployment-orchestrator` (`@platform-core`)
- **On-Call:** `platform-core-oncall` -> `platform-engineering-lead`
- **Security Contact:** `platform-security-oncall`
- **Engine:** Temporal (`go.temporal.io/sdk`), priority queue `idp-orchestration-critical`

## 2. Stages & Pivot
1. `predeploy-gates` (parallel): `verify-identity` (optional), `assess-image`, `check-policy`, `evaluate-predeploy`
2. `provision-and-rollout`: `provision-workload` (**PIVOT**, compensation `compensate-workload`, lookup `lookup-workload`)
3. `postdeploy-governance`: `evaluate-postdeploy`
4. `outcome`: `record-outcome` (`H-50` transactional `process_outcome` + `outbox`)

## 3. Triage & Recovery Playbooks

### Gate Blocked (`rejected` / HTTP 422 or 403)
- Cause: `identity-integration`, `image-security`, `policy-as-code`, or `platform-regime` / `disaster-recovery` denied admission.
- Action: Inspect `stages` in `deployment_orchestrator.deployment_runs` and `process_outcome`. Do not bypass gates; resolve CVE, policy exception, CI trust approval, or DR fencing first.

### Provisioning Timeout / `unknown` Outcome
- Temporal runs `lookup-workload` with the same step idempotency key `<tenant>:deployment-orchestrator.deploy-workload:<id>:provision-workload`.
- If Kubernetes cluster client is unavailable (`503` / `unavailable` `attemptsExhausted: true`), workflow fails closed and runs `compensate-workload` if pre-pivot.

### Stuck in `completing` (`record-outcome` failure)
- Instance holds no locks. Check PostgreSQL connectivity for `deployment_orchestrator` schema and `svc_deployment_orchestrator` role.
- Verify `FlowCheckProcessOutcomesWithoutOutbox` returns zero rows.

### Operator Signals
- **Pause:** `ProcessControl.Pause` / signal `pause`
- **Resume:** `ProcessControl.Resume` / signal `resume`
- **Cancel:** `ProcessControl.Cancel` / signal `cancel` (triggers `compensate-workload` before pivot)
