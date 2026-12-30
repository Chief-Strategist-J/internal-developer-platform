# Operational Runbooks Index

Operator runbooks and troubleshooting playbooks for `internal-developer-platform`.

## Available Runbooks

| Area | Runbook | Notes |
|---|---|---|
| Workload deployment | [`deployment-orchestrator.deploy-workload.md`](deployment-orchestrator.deploy-workload.md) | Workload orchestration troubleshooting and verification |
| Environments & previews | [`environment-management.md`](environment-management.md) | Environment provisioning, preview teardown, and dual-control checks |
| Service mesh | [`mesh.md`](mesh.md) | Istio enrollment, telemetry, and mesh-kubernetes/mesh-prometheus triage |
| Local Kubernetes stack | [`../setup/local-kubernetes-setup-and-decisions.md`](../setup/local-kubernetes-setup-and-decisions.md) | Kind setup, Postgres/Redis/Observability port-forwards |

For all other docs, see [`../README.md`](../README.md).

## Feature Failure Catalogs

Each feature directory under [`../features/`](../features/) includes a dedicated `failure-cases.md` (and `automated-rollback` also provides [`production-runbook.md`](../features/automated-rollback/production-runbook.md)) detailing degraded modes, fail-closed errors, and remediation steps.

## Quick Local Triage

```bash
bash scripts/run/dev.sh debug app logs --tail=200
bash scripts/run/dev.sh debug postgres shell
bash scripts/run/dev.sh replay-dead-letters
```
