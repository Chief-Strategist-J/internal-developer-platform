```
K8S WORKLOAD PLAN
Workload: ________________  Owner: ________  Date: ________
│
├── 1. WORKLOAD
│   ├── Kind: [ ] Deployment  [ ] StatefulSet  [ ] Job  [ ] CronJob
│   └── Criticality: [ ] Low  [ ] Medium  [ ] High
│
├── 2. RESOURCES
│   ├── CPU request / limit: ______ / ______ (from measurement)
│   ├── Memory request / limit: ______ / ______
│   ├── Runtime memory aligned: [ ] GOMEMLIMIT  [ ] MaxRAMPercentage
│   └── QoS class: ______
│
├── 3. SCALING & AVAILABILITY
│   ├── Replicas min / max: ______ / ______
│   ├── HPA metric: __________________________________________
│   ├── [ ] PodDisruptionBudget
│   └── [ ] Spread across zones (topology spread / anti-affinity)
│
├── 4. HEALTH & SHUTDOWN
│   ├── Readiness probe checks: ______________________________
│   ├── [ ] Liveness does NOT check dependencies
│   ├── Startup probe: ______
│   ├── [ ] SIGTERM handled (drain requests / consumers)
│   └── terminationGracePeriod / preStop: ______ / ______
│
├── 5. CONFIG & SECRETS
│   ├── ConfigMaps: __________________________________________
│   ├── Secrets source (Secret Manager / Workload Identity): __
│   └── Per-environment differences: _________________________
│
├── 6. NETWORKING
│   ├── Service / Ingress: ___________________________________
│   └── [ ] NetworkPolicy (ingress + egress)
│
├── 7. GITOPS (Argo CD)
│   ├── Application: _____________  Sync: [ ] Auto  [ ] Manual
│   ├── Sync waves / hooks (e.g. migrations first): __________
│   └── Rollback = git revert tested: [ ]
│
├── 8. ROLLOUT
│   ├── Strategy: [ ] RollingUpdate (surge __ / unavailable __)  [ ] Canary
│   ├── Success metric during rollout: _______________________
│   └── Automatic rollback trigger: __________________________
│
├── 9. OBSERVABILITY
│   ├── [ ] Dashboard   [ ] Alerts   [ ] Structured logs
│   └── Restart / OOMKilled alert: [ ]
│
└── 10. FAILURE TESTS
    ├── [ ] Pod killed
    ├── [ ] Node drained
    ├── [ ] Zone lost
    ├── [ ] OOM under load
    └── [ ] Dependency down at startup

```