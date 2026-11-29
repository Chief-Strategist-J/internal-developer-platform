# Exit Plan — Deployment Strategies Integrations (I-48)

## Owned Ports & Replacement Strategy

| Integration ID | Port Interface | Replacement Path | Feature Impact Outside Owning Adapters |
|---|---|---|---|
| `deployment-strategies-disaster-recovery-fencing` | `ports.DRGuardPort` (`index.DRGuardBridge`) | Swap `src/app/bridges/deployment__dr.bridge.go` with another fencing authority | Zero — domain workflow depends only on `ports.DRGuardPort` |
| `deployment-strategies-k8s-argo-rollouts` | `ports.OrchestratorPort` | Replace `argo_rollouts.adapter.go` (e.g. Flagger / native Deployment adapter) | Zero — domain workflow depends only on `ports.OrchestratorPort` |
| `deployment-strategies-istio-mesh-traffic` | `ports.TrafficPort` | Replace `mesh_traffic.adapter.go` with Gateway API `HTTPRoute` adapter | Zero — domain workflow depends only on `ports.TrafficPort` |
| `deployment-strategies-prometheus-analysis` | `ports.AnalysisPort` | Replace `prometheus_analysis.adapter.go` with Cloud Monitoring / Thanos adapter | Zero — domain workflow depends only on `ports.AnalysisPort` |

## Decommissioning Sequence
1. Disable integration at runtime via `integrations.yml` declared `kill_switch` in `config/feature-flags.yaml`.
2. Switch adapter binding inside `deployment-strategies.module.go` behind port conformance suite (`I-110`).
3. Keep `deployment_strategies.*` PostgreSQL ledger untouched during adapter swap.
