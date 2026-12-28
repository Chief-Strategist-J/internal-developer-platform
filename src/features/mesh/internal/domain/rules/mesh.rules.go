/*
ALGORITHM & ARCHITECTURE BLUEPRINT: Mesh RULES

  - Pure decisions: visibility, protection, enrollment findings, workload grouping, health and rates.
*/
package rules

import (
	"slices"
	"strconv"
	"strings"

	"internal-developer-platform/src/features/mesh/internal/contracts"
	"internal-developer-platform/src/features/mesh/internal/infrastructure/ports"
)

type Policy struct {
	InjectionKey         string
	InjectionValue       string
	TenantLabelKey       string
	Environment          string
	Protected            []string
	ApprovalEnvironments []string
}

func (p Policy) Visible(scope contracts.Scope, ns ports.ClusterNamespace) bool {
	return scope.Platform || (p.TenantLabelKey != "" && ns.Labels[p.TenantLabelKey] == scope.TenantID)
}

func (p Policy) Enrolled(ns ports.ClusterNamespace) bool {
	return ns.Labels[p.InjectionKey] == p.InjectionValue
}

func (p Policy) NeedsApproval() bool {
	return slices.Contains(p.ApprovalEnvironments, p.Environment)
}

func (p Policy) Namespace(ns ports.ClusterNamespace, pods []ports.ClusterPod) contracts.Namespace {
	out := contracts.Namespace{
		Name: ns.Name, Enrolled: p.Enrolled(ns), Protected: slices.Contains(p.Protected, ns.Name),
		PodSecurity: ns.Labels[contracts.PSAEnforceLabel],
	}
	for _, pod := range pods {
		if pod.Namespace != ns.Name {
			continue
		}
		out.Pods++
		if pod.Sidecar != "" {
			out.SidecarPods++
		}
		if (pod.Sidecar != "") != out.Enrolled {
			out.RestartRequired++
		}
	}
	return out
}

func (p Policy) Findings(view contracts.Namespace, installed bool) []contracts.Finding {
	var out []contracts.Finding
	add := func(failed bool, severity, code, message string) {
		if failed {
			out = append(out, contracts.Finding{Severity: severity, Code: code, Message: message})
		}
	}
	add(!installed, contracts.SeverityError, "MESH-NOT-INSTALLED", "Istio is not installed on this cluster.")
	add(view.Protected, contracts.SeverityError, contracts.RuleProtected, "This namespace is protected and cannot be enrolled.")
	add(p.NeedsApproval(), contracts.SeverityError, contracts.RuleApproval, "Enrollment in this environment needs a network-change approval.")
	add(view.RestartRequired > 0, contracts.SeverityWarning, "MESH-RESTART-REQUIRED",
		strconv.Itoa(view.RestartRequired)+" pods must be restarted before their sidecar state matches the enrollment.")
	return out
}

func HasError(findings []contracts.Finding) bool {
	return slices.ContainsFunc(findings, func(f contracts.Finding) bool { return f.Severity == contracts.SeverityError })
}

func ImageVersion(image string) string {
	name, _, _ := strings.Cut(image, "@")
	slash := strings.LastIndex(name, "/")
	_, tag, _ := strings.Cut(name[slash+1:], ":")
	return tag
}

func PodVersion(pod ports.ClusterPod) string {
	if v := pod.Labels[contracts.ServiceVersionLabel]; v != "" {
		return v
	}
	return pod.Labels[contracts.AppVersionLabel]
}

func Owner(pod ports.ClusterPod) (string, string) {
	hash := pod.Labels[contracts.PodTemplateHashLabel]
	if pod.OwnerKind == contracts.OwnerReplicaSet && hash != "" {
		return contracts.OwnerDeployment, strings.TrimSuffix(pod.OwnerName, "-"+hash)
	}
	return pod.OwnerKind, pod.OwnerName
}

func Selected(pods []ports.ClusterPod, namespace string, selector map[string]string) []ports.ClusterPod {
	var out []ports.ClusterPod
	for _, pod := range pods {
		if pod.Namespace == namespace && len(selector) > 0 && Matches(pod.Labels, selector) {
			out = append(out, pod)
		}
	}
	return out
}

func Matches(labels, selector map[string]string) bool {
	for k, v := range selector {
		if labels[k] != v {
			return false
		}
	}
	return true
}

func Workloads(pods []ports.ClusterPod) []contracts.Workload {
	index := map[string]int{}
	var out []contracts.Workload
	for _, pod := range pods {
		kind, name := Owner(pod)
		key := pod.Namespace + "/" + kind + "/" + name + "/" + PodVersion(pod)
		i, seen := index[key]
		if !seen {
			i = len(out)
			index[key] = i
			out = append(out, contracts.Workload{Namespace: pod.Namespace, Name: name, Kind: kind, Version: PodVersion(pod)})
		}
		out[i].Pods++
		if pod.Ready {
			out[i].ReadyPods++
		}
		if pod.Sidecar != "" {
			out[i].SidecarPods++
		}
	}
	slices.SortFunc(out, func(a, b contracts.Workload) int { return strings.Compare(WorkloadKey(a), WorkloadKey(b)) })
	return out
}

func WorkloadKey(w contracts.Workload) string {
	return w.Namespace + "/" + w.Kind + "/" + w.Name + "/" + w.Version
}

func HealthStatus(ready, total int) string {
	switch {
	case ready == 0:
		return contracts.HealthUnhealthy
	case ready < total:
		return contracts.HealthDegraded
	}
	return contracts.HealthHealthy
}

func HostMatches(host, namespace, objectNamespace string, service contracts.ServiceRef, domain string) bool {
	full := service.Name + "." + service.Namespace + ".svc." + domain
	if host == full || host == service.Name+"."+service.Namespace || host == service.Name+"."+service.Namespace+".svc" {
		return true
	}
	return host == service.Name && objectNamespace == namespace
}

func ResolveHost(host, namespace, domain string) contracts.ServiceRef {
	name := strings.TrimSuffix(strings.TrimSuffix(host, ".svc."+domain), ".svc")
	name, explicit, found := strings.Cut(name, ".")
	if found {
		namespace = explicit
	}
	return contracts.ServiceRef{Namespace: namespace, Name: name}
}
