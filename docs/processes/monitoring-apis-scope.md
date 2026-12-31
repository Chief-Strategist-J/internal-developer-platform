# Monitoring APIs: current scope (replaces "every row")

The requester's list, verbatim. Where it disagrees with `monitoring-apis-brief.md` or `monitoring-apis-tasks.md` about what to build, this file wins. Claims in it about what exists must be checked against the code before acting.

> A flat checklist without priority would have you building low-value wrappers right next to broken core endpoints—use the numbers below to track only what actually needs work.

**[Certain]** Based strictly on the repo checks from this session (**45 items to add/fix**; plus **12 skip-for-now**):

## A. Fix Broken / Incomplete (4)
- [ ] `GET /api/v1/clusters/{clusterId}/nodes/{nodeName}/metrics` — replace spec `Requests`/`Allocatable` with real Prometheus or `metrics.k8s.io` usage
- [ ] `GET /api/v1/clusters/{clusterId}/pods/{namespace}/{podName}/metrics` — replace spec `Requests`/`Limits` with real Prometheus or `metrics.k8s.io` usage
- [ ] `GET /health/startup` — missing startup probe endpoint
- [ ] Kubernetes `watch=true` streaming — replace polling-only `List`/`Get` where live updates are needed

## B. New Internal Portal APIs (9 missing)
- [ ] `GET /networks/{id}/metrics`
- [ ] `GET /alerts/{id}`
- [ ] `POST /alerts/{id}/acknowledge` *(store state in Postgres; Alertmanager has no native ack)*
- [ ] `POST /alerts/{id}/silence`
- [ ] `GET /dashboards`
- [ ] `GET /targets`
- [ ] `GET /integrations`
- [ ] `GET /integrations/{id}/health`
- [ ] `POST /query` *(typed metric query translated to allowlisted PromQL)*

## C. Existing Internal APIs to Widen (5 partial)
- [ ] `GET /alerts` (global list; today only `/api/v1/apps/{appId}/alerts`)
- [ ] `GET /overview` (unified platform overview; today only cluster & mesh overviews)
- [ ] `GET /hosts/{id}/metrics` (non-Docker Linux hosts; today only Docker hosts)
- [ ] `GET /clusters/{id}/network` (L3/L4 NIC/bandwidth/packet loss; today only mesh L7 + K8s objects)
- [ ] `GET /networks` (non-Docker/VPC/physical networks; today only Docker networks)

## D. Missing Outbound Adapter Calls in Go (20)
**Docker Engine (4)**
- [ ] `GET /_ping`
- [ ] `GET /system/df`
- [ ] `GET /images/{name}/json`
- [ ] `GET /containers/{id}/changes`

**Alertmanager outbound (4)**
- [ ] `GET /api/v2/alerts`
- [ ] `POST /api/v2/silences`
- [ ] `GET /api/v2/status`
- [ ] `GET /api/v2/receivers`

**Prometheus (1 needed; rest in Skip)**
- [ ] `GET /api/v1/targets`

**Loki (5)**
- [ ] `GET /loki/api/v1/query`
- [ ] `GET /loki/api/v1/labels`
- [ ] `GET /loki/api/v1/label/{name}/values`
- [ ] `GET /loki/api/v1/series`
- [ ] `GET /ready`

**Tempo (3)**
- [ ] `GET /api/search/tags`
- [ ] `GET /api/search/tag/{tag}/values`
- [ ] `GET /ready`

**Cloud monitoring (2 suites — 10 vendor APIs total)**
- [ ] AWS: CloudWatch Metrics, CloudWatch Logs, CloudWatch Alarms, EC2 `DescribeInstances`, ELBv2 `DescribeTargetHealth`, RDS `DescribeDBInstances`
- [ ] GCP: Cloud Monitoring, Cloud Logging, Alert Policies, Compute Engine Instances

**OTLP / App telemetry (1)**
- [ ] OTLP logs export *(only `otlptracehttp` verified in `tracer.go`)* — **[Likely]** also DB/Redis exporters if required

## E. Missing Collectors / Prometheus Scrape Jobs (12)
- [ ] `node-exporter` (`/metrics`)
- [ ] `kube-state-metrics` (`/metrics`)
- [ ] `blackbox-exporter` (`/probe?target=...`)
- [ ] API server (`/metrics`)
- [ ] Kubelet (`/metrics/resource`)
- [ ] Scheduler (`/metrics`)
- [ ] Controller manager (`/metrics`)
- [ ] etcd (`/metrics`)
- [ ] `metrics-server` (`metrics.k8s.io`) *(optional if Prometheus backs node/pod metrics)*
- [ ] `snmp-exporter` (`/snmp?target=...`) *(only for physical/virtual network gear)*
- [ ] Cilium Hubble or Calico metrics *(only for flow/policy-drop visibility)*
- [ ] DB / Redis exporters

## F. Skip for Now (Not Worth Proxying Through Go API) (12)
- Prometheus: `/api/v1/rules`, `/api/v1/label`, `/api/v1/label/{name}/values`, `/api/v1/series`, `/api/v1/status/config`, `/api/v1/status/tsdb`
- Grafana: `/api/health`, `/api/search`, `/api/dashboards/uid/{uid}`, `/api/dashboards/db`, `/api/datasources`, `/api/folders` *(keep dashboards in GitOps unless you need embedded UI search)*
- *(Plus Loki `/metrics` and Tempo `/metrics` — scrape in Prometheus directly)*
