# Mesh runbook

Feature: `src/features/mesh` (integrations `mesh-kubernetes`, `mesh-prometheus`).

| Symptom | Check | Action |
|---|---|---|
| 409 "mesh settings are not saved yet" | `GET /api/v1/mesh/settings` shows `configured:false` | A PlatformAdmin saves them on the portal Mesh, Settings tab |
| 409 "Istio is not installed" | `scripts/run/dev.sh mesh-status` | Install Istio, then reload |
| 503 on every mesh read | API server reachable and the service account has the mesh RBAC rules | Fix access; to shed load set `feature_flags.integrations.mesh-kubernetes=false` |
| Telemetry "not collected" | Prometheus URL configured and `istio_requests_total` scraped | Fix scraping; set `feature_flags.integrations.mesh-prometheus=false` if Prometheus itself is failing |
| Enrollment returns 422 in production | Expected: approval environments need a network change | Use the network change flow |
| Pods lack sidecars after enroll | `restartRequiredPods` above zero | Restart the workloads |

Audit: every enrollment and settings change is a row in `mesh.outbox`.
