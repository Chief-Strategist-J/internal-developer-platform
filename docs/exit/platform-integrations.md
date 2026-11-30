# Platform Integrations Exit & Contingency Plan (Integration Contract v1.0 Part XVI)

## Scope
Covers all active cross-feature X-03 bridges (`src/app/bridges/`) and infrastructure adapters registered in `integrations.yml` across the 11 active Go features (`cost-allocation`, `deployment-strategies`, `gitops-reconciliation`, `role-based-access-control`, `kubernetes-workload-provisioning`, `self-service-provisioning`, `disaster-recovery`, `policy-as-code`, `autoscaling`, `service-catalog`, `platform-regime`, `health-checks`).

## 1. Bridges (`#bridges`)
- **Kill Switches**: Every bridge exposes `SetDisabled(bool)` and fails closed (`errors.NewDownstreamUnavailableError`) when disabled, `nil`, or out of deadline budget (`resilience.ValidateDeadlineBudget`).
- **Telemetry**: Every call emits an OTel client span and `integration_calls_total` / `integration_duration_seconds` via `observability.RecordIntegrationCall`.

## 2. Control Plane & Runtime Infra (`#gitops`, `#rbac`, `#workload`, `#self-service`, `#autoscaling`)
- **ArgoCD / K8s / CNRM / GKE / Redis**:
  - `degradation: fail-closed` prevents unverified mutations from progressing during control-plane outages.
  - Exiting or swapping an adapter requires updating only the port adapter behind `internal/infrastructure/adapters/` without altering domain or service layers.

## 3. Data Tier (`#data`)
- **Per-Feature Postgres Roles**: Each feature connects with its dedicated least-privilege role (`svc_<feature>`) and RLS tenant isolation.
- **Rollback**: Schema changes are reversible via paired `*.up.sql` / `*.down.sql` migrations in `scripts/migrate/`.
