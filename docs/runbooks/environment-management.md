# Environment Management Runbook (Integration Contract v1.0, I-123)

## Scope
Covers all `environment-management` integrations declared in `integrations.yml`:
- `environment-management-gcp-resourcemanager`
- `environment-management-gcp-serviceusage`
- `environment-management-gcp-billing`
- `environment-management-gcp-iam-sts`
- `environment-management-gcp-orgpolicy-acm-pam`
- `environment-management-git-host`
- `environment-management-ci-runner`
- `environment-management-postgres-store`
- `environment-management-postgres-registry`

## 1. Confirming Root Cause ("Us or Them")
1. Inspect `integration_calls_total` / `integration_duration_seconds` / `integration_circuit_state` metrics for `environment-management-*`.
2. Check open OTel spans (`environment_management.*`) and `error.type` / `app.error.origin_span_id`.
3. Cross-check Google Cloud Status (`status.cloud.google.com`) and Git/CI runner status endpoints.

## 2. Degradation Modes & Kill Switches
Every external boundary defaults to `degradation: fail-closed` (I-06).
- Disable a specific integration via its kill switch in runtime configuration or `SetDisabled(true)` on the HTTP adapter.
- Failed/timed-out mutations remain recorded in `environment_management.operation_ledger` for safe idempotent resume without creating duplicate projects or Terraform stacks.

## 3. Runbooks

### Drift Detected (`EM-26`, `EC-E20`)
1. Identify the changed control (perimeter rule, IAM binding, mesh policy, org policy) and the audit-log principal.
2. If security-relevant (IAM, perimeter, firewall, org policy) by an unexpected principal: page security, revert via Terraform `plan.bin` / re-apply, and rotate exposed credentials.
3. If legitimate change: codify through the Environment API → generated `*.tf.json` PR → approved plan → apply.

### Environment Stuck in Provisioning (`EC-E23`)
1. Query `environment_management.operation_ledger` for the last completed step (`operation_type`, `external_op_name`, `step`).
2. Fix quota, billing, or API enablement blockers and resume idempotently from the recorded operation step.
3. Re-run posture verification (`POST /v1/environments/{env_uid}/posture:verify`); never manually mark `READY`.

### Adoption Blocked (`EC-E03`, `EC-E25`)
1. Retrieve `GET /v1/environments/{env_uid}/audit` to list IAM findings (primitive roles, individual user bindings, external principals, SA keys) and resource findings (disallowed regions, external IPs, public endpoints).
2. Remediate findings in the source project, then re-trigger adoption audit; keep quarantine deny-policy active until `findings == 0`.

### Preview Reaper & Teardown (`EC-E07`, `EC-E12`)
1. Verify `preview-reaper` lifecycle readiness (`Lifecycle.Ready()`).
2. Confirm DNS → ingress/IAP → Argo CD workload/namespace → identity revoke ordered teardown completes before releasing quota and transitioning `TEARING_DOWN` → `RETIRED`.

## 4. Credential Rotation & Escalation
- Zero static service-account keys (`EM-07`, `EM-22`): access uses WIF → STS → short-lived impersonated tokens (`cfg.token.lifetime` <= 1h).
- On credential or token compromise: revoke active impersonation grants, rotate WIF provider bindings, and audit `environment_management.outbox` + Cloud Audit Logs.
- Escalation: `@platform-core` (`platform-core-oncall`), security approvals: `@platform-security`.
