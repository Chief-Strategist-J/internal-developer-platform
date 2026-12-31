# Monitoring APIs: task tracker

Source: the inventory pasted on 2026-12-31. Rows counted: **142** (the request says 146; the difference is open).

Status is from endpoint names only, nothing was called: `have` = a matching route or capability was seen, `missing` = none seen, `not checked` = not looked at.

Backend `[x]`: route exists and type-checks (gopls); no test or real call run. AWS and GCP rows are unverified without cloud credentials. `/api/v1/monitoring` routes answer only after the module wiring line is added.

Frontend `[~]`: covered by the catalog-driven Connections and Explore tabs; typechecked, not yet run against the backend.

## Open questions

1. Which 146? Portal APIs that use these sources, or one platform API per row?

## Steps

- [ ] Agree the scope
- [ ] Read the data, integration and api contracts; declare rule IDs
- [ ] Targeted-change site list
- [ ] API spec (before code)
- [ ] Backend
- [ ] Frontend
- [ ] Tests against real systems (needs a yes to run)

## Kubernetes resources (21)

| API | Today | Backend | Frontend |
|---|---|---|---|
| nodes | have | [x] | [~] |
| node detail | have | [x] | [~] |
| pods | have | [x] | [~] |
| namespace pods | have | [x] | [~] |
| pod detail | have | [x] | [~] |
| services | have | [x] | [~] |
| endpoints | have | [x] | [~] |
| events | have | [x] | [~] |
| persistent volumes | have | [x] | [~] |
| PVCs | have | [x] | [~] |
| namespaces | have | [x] | [~] |
| deployments | have | [x] | [~] |
| statefulsets | have | [x] | [~] |
| daemonsets | have | [x] | [~] |
| replicasets | have | [ ] | [~] |
| jobs | have | [x] | [~] |
| cronjobs | have | [x] | [~] |
| ingresses | have | [x] | [~] |
| network policies | have | [x] | [~] |
| HPAs | have | [x] | [~] |
| storage classes | have | [x] | [~] |

## Kubernetes metrics (5)

| API | Today | Backend | Frontend |
|---|---|---|---|
| node metrics | have | [ ] | [~] |
| node metric detail | have | [x] | [~] |
| pod metrics | have | [ ] | [~] |
| namespace pod metrics | have | [ ] | [~] |
| pod metric detail | have | [x] | [~] |

## Kubernetes component metrics (7)

| API | Today | Backend | Frontend |
|---|---|---|---|
| API server | missing | [ ] | [~] |
| kubelet | missing | [ ] | [~] |
| kubelet resource | missing | [ ] | [~] |
| kubelet cadvisor | missing | [ ] | [~] |
| scheduler | missing | [ ] | [~] |
| controller manager | missing | [ ] | [~] |
| etcd | missing | [ ] | [~] |

## Docker Engine (17)

| API | Today | Backend | Frontend |
|---|---|---|---|
| info | have | [x] | [~] |
| version | have | [x] | [~] |
| ping | missing | [x] | [~] |
| containers | have | [x] | [~] |
| container | have | [x] | [~] |
| container stats | have | [x] | [~] |
| container top | have | [x] | [~] |
| container logs | have | [x] | [~] |
| container changes | missing | [x] | [~] |
| events | have | [x] | [~] |
| images | have | [x] | [~] |
| image | have | [x] | [~] |
| system df | missing | [x] | [~] |
| networks | have | [x] | [~] |
| network | have | [x] | [~] |
| volumes | have | [x] | [~] |
| volume | have | [x] | [~] |

## Network collectors (8)

| API | Today | Backend | Frontend |
|---|---|---|---|
| node exporter | missing | [ ] | [~] |
| blackbox exporter | missing | [ ] | [~] |
| SNMP exporter | missing | [ ] | [~] |
| OTel host metrics | missing | [ ] | [~] |
| cAdvisor | missing | [ ] | [~] |
| Cilium Hubble | missing | [ ] | [~] |
| Calico | missing | [ ] | [~] |
| cloud network APIs | missing | [x] | [~] |

## Prometheus (10)

| API | Today | Backend | Frontend |
|---|---|---|---|
| query | not checked | [ ] | [~] |
| query range | not checked | [ ] | [~] |
| targets | not checked | [x] | [~] |
| alerts | not checked | [ ] | [~] |
| rules | not checked | [ ] | [~] |
| labels | not checked | [ ] | [~] |
| label values | not checked | [ ] | [~] |
| series | not checked | [ ] | [~] |
| config | not checked | [ ] | [~] |
| tsdb | not checked | [ ] | [~] |

## Grafana (6)

| API | Today | Backend | Frontend |
|---|---|---|---|
| health | missing | [ ] | [~] |
| search | missing | [ ] | [~] |
| dashboard | missing | [ ] | [~] |
| dashboard save | missing | [ ] | [~] |
| datasources | missing | [ ] | [~] |
| folders | missing | [ ] | [~] |

## Loki (6)

| API | Today | Backend | Frontend |
|---|---|---|---|
| query | not checked | [x] | [~] |
| labels | not checked | [x] | [~] |
| label values | not checked | [x] | [~] |
| series | not checked | [x] | [~] |
| ready | not checked | [x] | [~] |
| metrics | not checked | [ ] | [~] |

## Tempo (5)

| API | Today | Backend | Frontend |
|---|---|---|---|
| trace by id | have | [x] | [~] |
| search tags | not checked | [x] | [~] |
| tag values | not checked | [x] | [~] |
| ready | not checked | [x] | [~] |
| metrics | not checked | [ ] | [~] |

## OTel ingestion (3)

| API | Today | Backend | Frontend |
|---|---|---|---|
| metrics | not checked | [ ] | [~] |
| traces | not checked | [ ] | [~] |
| logs | not checked | [x] | [~] |

## Alertmanager (3)

| API | Today | Backend | Frontend |
|---|---|---|---|
| alerts | missing | [x] | [~] |
| status | missing | [x] | [~] |
| receivers | missing | [x] | [~] |

## Application signals (10)

| API | Today | Backend | Frontend |
|---|---|---|---|
| liveness | not checked | [ ] | [~] |
| readiness | not checked | [ ] | [~] |
| startup | not checked | [x] | [~] |
| metrics | not checked | [ ] | [~] |
| traces | not checked | [ ] | [~] |
| logs | not checked | [ ] | [~] |
| HTTP performance | not checked | [ ] | [~] |
| runtime | not checked | [ ] | [~] |
| database | not checked | [ ] | [~] |
| cache | not checked | [ ] | [~] |

## Cloud monitoring (11)

| API | Today | Backend | Frontend |
|---|---|---|---|
| CloudWatch metrics | missing | [x] | [~] |
| CloudWatch logs | missing | [x] | [~] |
| CloudWatch alarms | missing | [x] | [~] |
| EC2 instances | missing | [x] | [~] |
| ELB target health | missing | [x] | [~] |
| RDS instances | missing | [x] | [~] |
| GCP monitoring | missing | [x] | [~] |
| GCP logging | missing | [x] | [~] |
| GCP alert policies | missing | [x] | [~] |
| Compute instances | missing | [x] | [~] |
| GKE | missing | [ ] | [~] |

## Portal /api/v1/monitoring (30)

| API | Today | Backend | Frontend |
|---|---|---|---|
| GET overview | missing | [x] | [~] |
| GET clusters | missing | [ ] | [~] |
| GET clusters/{id}/health | missing | [ ] | [~] |
| GET clusters/{id}/nodes | missing | [ ] | [~] |
| GET clusters/{id}/pods | missing | [ ] | [~] |
| GET clusters/{id}/workloads | missing | [ ] | [~] |
| GET clusters/{id}/events | missing | [ ] | [~] |
| GET clusters/{id}/network | missing | [x] | [~] |
| GET containers | missing | [ ] | [~] |
| GET containers/{id} | missing | [ ] | [~] |
| GET containers/{id}/metrics | missing | [ ] | [~] |
| GET hosts | missing | [ ] | [~] |
| GET hosts/{id}/metrics | missing | [x] | [~] |
| GET networks | missing | [x] | [~] |
| GET networks/{id}/metrics | missing | [x] | [~] |
| GET services | missing | [ ] | [~] |
| GET services/{id}/health | missing | [ ] | [~] |
| GET services/{id}/metrics | missing | [ ] | [~] |
| GET services/{id}/logs | missing | [ ] | [~] |
| GET services/{id}/traces | missing | [ ] | [~] |
| GET alerts | missing | [x] | [~] |
| GET alerts/{id} | missing | [x] | [~] |
| POST alerts/{id}/acknowledge | missing | [x] | [~] |
| POST alerts/{id}/silence | missing | [x] | [~] |
| GET incidents | missing | [ ] | [~] |
| GET dashboards | missing | [x] | [~] |
| GET targets | missing | [x] | [~] |
| GET integrations | missing | [x] | [~] |
| GET integrations/{id}/health | missing | [x] | [~] |
| POST query | missing | [x] | [~] |
