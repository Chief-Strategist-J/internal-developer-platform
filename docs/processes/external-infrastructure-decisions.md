# External infrastructure: design decisions

Chosen by the orchestrator after the requester said "complete all please i need everything". The requester may change any of them. Numbers are tunable settings (config or tenant settings), never literals. Values the platform's user must provide (servers, tokens, URLs, versions, images) are still never filled in.

| Area | Decision | Basis |
|---|---|---|
| Health checks | HTTP and TCP checks run through the user's Blackbox exporter; defaults period 10s, timeout 1s, failure threshold 3, success threshold 1 | Kubernetes probe defaults |
| Server, service, dependency health | Derived from check results, target up/down and active alerts; unknown when there is no data, never healthy | - |
| Diagnostics | Collects evidence for a time window: restarts, error log rate against the previous window, failed checks, CPU, memory and disk saturation, recent deployments and changes, dependency health. Each finding cites its evidence. Recommendations come from a fixed list. No automatic remediation. Saturation and error-increase thresholds are tunable | RED and USE methods; threshold values are our choice |
| Coverage | verified capabilities / applicable capabilities (host metrics, container metrics, logs, traces, health checks). Not applicable is excluded; permission denied counts as missing; verified means data actually arrived | spec section on verified telemetry |
| Log sources | Stored per tenant and consumed by the monitoring plan's collector step | - |
| Log tail | Server-sent events, as the existing `watch=true` routes do | existing repo pattern |
| Dashboard writes | On the user's saved Grafana, with `:validate`, `If-Match` on Grafana's version, audit; delete needs plan and apply | API AG-05, AG-07 |
| Incidents | Manual create allowed, marked `manual`; title, severity, status and notes editable with `If-Match` | - |
| SLO edit | Objective, window and description; identity and service are fixed | - |
| Alert rule writes | Grafana alerting provisioning API on the user's saved Grafana | Grafana HTTP API; verify against its docs |
| Retention change | Stored as the desired value and applied through an approved plan to platform-managed stores; external sources answer 422 | stores take retention from startup settings |
| Network connections | New read-only discovery probe of active connections | - |
| Network probes | Added to the Blackbox exporter through an approved plan | spec: approval before changes |
| Network flows | Hubble Relay address the user enters; `SOURCE_NOT_CONFIGURED` until then | real source, no fake |
