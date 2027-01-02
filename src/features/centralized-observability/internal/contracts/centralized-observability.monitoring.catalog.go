/*
ALGORITHM & ARCHITECTURE BLUEPRINT: CENTRALIZED OBSERVABILITY MONITORING CATALOG (V.3 role 04)

 1. Role:
    - The one declarative list of monitoring operations: source rows (run by the source handler) and rows another platform route serves (listed only).
 2. Invariants:
    - A source row's upstream path is fixed here; {name} segments become required parameters and are escaped by the adapter.
    - Spec syntax: comma-separated query parameter names, a trailingmarks a required one. Only listed names reach the source.
    - Vendor paths are the documented public APIs of each source.
    - Zero inline comments below this header.
*/
package contracts

import (
	"net/http"
	"slices"
	"strings"

	"internal-developer-platform/src/shared/constants"
)

const (
	groupK8sResources  = "Kubernetes resources"
	groupK8sMetrics    = "Kubernetes metrics"
	groupDocker        = "Docker Engine"
	groupLoki          = "Loki"
	groupTempo         = "Tempo"
	groupAlertmanager  = "Alertmanager"
	groupPortal        = "Portal /api/v1/monitoring"
	sourcePlatform     = "platform"
	SourcePrometheus   = "prometheus"
	SourceAlertmanager = "alertmanager"
	SourceGrafana      = "grafana"
)

var SourceIDs = []string{
	SourcePrometheus, SourceGrafana, "loki", "tempo", "otel", SourceAlertmanager, "node_exporter", "blackbox", "snmp", "cadvisor",
	"hubble", "calico", "apiserver", "kubelet", "scheduler", "controller_manager", "etcd", "aws", "gcp", "application",
}

var sourceProbes = map[string]string{
	SourcePrometheus: "/-/healthy", SourceAlertmanager: "/-/healthy", SourceGrafana: "/api/health", "loki": "/ready", "tempo": "/ready",
	"blackbox": "/-/healthy", "apiserver": "/readyz", "kubelet": "/healthz", "scheduler": "/healthz", "controller_manager": "/healthz", "etcd": "/health",
}

type catalogRow struct {
	group, title, source, id, method, path, query string
}

func get(group, title, source, id, target string) catalogRow {
	path, query, _ := strings.Cut(target, "?")
	return catalogRow{group: group, title: title, source: source, id: id, method: http.MethodGet, path: path, query: query}
}

func served(group, title, path, query string) catalogRow {
	return get(group, title, sourcePlatform, "", path+"?"+query)
}

func posted(title, path string) catalogRow {
	return catalogRow{group: groupPortal, title: title, source: sourcePlatform, method: http.MethodPost, path: path}
}

func kubernetesRows() []catalogRow {
	g, workloads := groupK8sResources, constants.EndpointClusterWorkloadsList
	return []catalogRow{
		served(g, "nodes", constants.EndpointClusterByIDNodes, ""),
		served(g, "node detail", constants.EndpointClusterNodeByName, ""),
		served(g, "pods", constants.EndpointClusterPodsList, "namespace"),
		served(g, "namespace pods", constants.EndpointClusterPodsList, "namespace*"),
		served(g, "pod detail", constants.EndpointClusterPodByName, ""),
		served(g, "services", constants.EndpointClusterServicesList, "namespace"),
		served(g, "endpoints", constants.EndpointClusterEndpointsList, "namespace"),
		served(g, "events", constants.EndpointClusterByIDEvents, ""),
		served(g, "persistent volumes", constants.EndpointClusterPVsList, ""),
		served(g, "PVCs", constants.EndpointClusterPVCsList, "namespace"),
		served(g, "namespaces", constants.EndpointClusterByIDNamespaces, ""),
		served(g, "deployments", workloads, "kind*,namespace"),
		served(g, "statefulsets", workloads, "kind*,namespace"),
		served(g, "daemonsets", workloads, "kind*,namespace"),
		served(g, "jobs", workloads, "kind*,namespace"),
		served(g, "cronjobs", workloads, "kind*,namespace"),
		served(g, "ingresses", constants.EndpointClusterIngressesList, "namespace"),
		served(g, "network policies", constants.EndpointClusterNetworkPoliciesList, "namespace"),
		served(g, "HPAs", constants.EndpointClusterAutoscalers, ""),
		served(g, "storage classes", constants.EndpointClusterStorageClassesList, ""),
	}
}

func kubernetesMetricRows() []catalogRow {
	g := groupK8sMetrics
	return []catalogRow{
		served(g, "node metric detail", constants.EndpointClusterNodeMetrics, ""),
		served(g, "pod metric detail", constants.EndpointClusterPodMetrics, ""),
	}
}

func dockerRows() []catalogRow {
	g := groupDocker
	return []catalogRow{
		served(g, "info", constants.EndpointDockerHostInfo, ""),
		served(g, "version", constants.EndpointDockerHostVersion, ""),
		served(g, "ping", constants.EndpointDockerHostPing, ""),
		served(g, "containers", constants.EndpointDockerContainers, ""),
		served(g, "container", constants.EndpointDockerContainerByID, ""),
		served(g, "container stats", constants.EndpointDockerContainerStats, ""),
		served(g, "container top", constants.EndpointDockerContainerTop, ""),
		served(g, "container logs", constants.EndpointDockerContainerLogs, ""),
		served(g, "container changes", constants.EndpointDockerContainerChanges, ""),
		served(g, "events", constants.EndpointDockerHostEvents, "since,until,type"),
		served(g, "images", constants.EndpointDockerImages, ""),
		served(g, "image", constants.EndpointDockerImageByID, ""),
		served(g, "system df", constants.EndpointDockerHostDiskUsage, ""),
		served(g, "networks", constants.EndpointDockerNetworks, ""),
		served(g, "network", constants.EndpointDockerNetworkByID, ""),
		served(g, "volumes", constants.EndpointDockerVolumes, ""),
		served(g, "volume", constants.EndpointDockerVolumeByID, ""),
	}
}

func sourceRows() []catalogRow {
	l, t, m, v := groupLoki, groupTempo, groupAlertmanager, "/loki/api/v1"
	return []catalogRow{
		get(m, "status", SourceAlertmanager, "status", "/api/v2/status"),
		get(m, "receivers", SourceAlertmanager, "receivers", "/api/v2/receivers"),
		get(l, "query", "loki", "query", v+"/query?query*,time,limit,direction"),
		get(l, "labels", "loki", "labels", v+"/labels?start,end,query"),
		get(l, "label values", "loki", "label-values", v+"/label/{name}/values?start,end,query"),
		get(l, "series", "loki", "series", v+"/series?match[]*,start,end"),
		get(l, "ready", "loki", "ready", "/ready"),
		served("Cloud monitoring", "AWS and GCP data", RouteMonitoringCloud,
			"region,namespace,metric,dimension,filter,logGroup,targetGroupArn,pageToken,from,to,stepSeconds"),
		served(t, "trace by id", constants.EndpointObservabilityTrace, ""),
		get(t, "search tags", "tempo", "search-tags", "/api/search/tags?scope,start,end"),
		get(t, "tag values", "tempo", "tag-values", "/api/search/tag/{tag}/values?start,end,q"),
		get(t, "ready", "tempo", "ready", "/ready"),
	}
}

func portalRows() []catalogRow {
	g, window := groupPortal, "from,to,stepSeconds"
	return []catalogRow{
		served(g, "GET overview", RouteMonitoringOverview, ""),
		served(g, "GET alerts", RouteMonitoringAlerts, "limit,cursor"),
		served(g, "GET alerts/{id}", RouteMonitoringAlert, ""),
		posted("POST alerts/{id}/acknowledge", RouteMonitoringAcknowledge),
		posted("POST alerts/{id}/silence", RouteMonitoringSilence),
		served(g, "GET dashboards", RouteMonitoringDashboards, "limit,cursor"),
		served(g, "GET targets", RouteMonitoringTargets, "limit,cursor"),
		served(g, "GET integrations", RouteMonitoringIntegrations, ""),
		served(g, "GET integrations/{id}/health", RouteMonitoringHealth, ""),
		posted("POST query", RouteMonitoringQuery),
		served(g, "GET hosts/{id}/metrics", RouteMonitoringHostMetrics, window),
		served(g, "GET networks", RouteMonitoringNetworks, "limit,cursor"),
		served(g, "GET networks/{id}/metrics", RouteMonitoringNetworkMetrics, window),
		served(g, "GET clusters/{id}/network", constants.EndpointClusterByIDNetwork, ""),
	}
}

func sourcePath(source, id string) string {
	return strings.NewReplacer("{source}", source, "{operation}", id).Replace(RouteMonitoringSource)
}

func pathParams(path string) []MonitoringParam {
	out := []MonitoringParam{}
	for _, segment := range strings.Split(path, "/") {
		if strings.HasPrefix(segment, "{") {
			out = append(out, MonitoringParam{Name: strings.Trim(segment, "{}"), Required: true})
		}
	}
	return out
}

func (r catalogRow) operation() MonitoringOperation {
	op := MonitoringOperation{Source: r.source, Group: r.group, Title: r.title, Method: r.method, Path: r.path, Params: pathParams(r.path)}
	if r.source == sourcePlatform {
		op.ID, op.Configured = sourcePlatform+":"+r.group+":"+r.title, true
	} else {
		op.ID, op.Path, op.Upstream = r.source+":"+r.id, sourcePath(r.source, r.id), r.path
	}
	for _, name := range strings.Split(r.query, ",") {
		if name != "" {
			op.Params = append(op.Params, MonitoringParam{Name: strings.TrimSuffix(name, "*"), Required: strings.HasSuffix(name, "*")})
		}
	}
	return op
}

func MonitoringCatalog() []MonitoringOperation {
	rows := slices.Concat(kubernetesRows(), kubernetesMetricRows(), dockerRows(), sourceRows(), portalRows())
	out := make([]MonitoringOperation, 0, len(rows))
	for _, row := range rows {
		out = append(out, row.operation())
	}
	return out
}

func SourceOperation(source, id, method string) (MonitoringOperation, bool) {
	for _, op := range MonitoringCatalog() {
		if op.Upstream != "" && op.ID == source+":"+id && op.Method == method {
			return op, true
		}
	}
	return MonitoringOperation{}, false
}

func ProbePath(source string) string { return sourceProbes[source] }
