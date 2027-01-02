/*
ALGORITHM & ARCHITECTURE BLUEPRINT: CLUSTER INFORMATION RULES (V.3 role 15)

 1. Role:
    - Pure rules: request validation, network isolation, cluster health, footprint selection.
 2. Invariants:
    - No I/O, no clock, no client-go. Zero inline comments below this header.
*/
package rules

import (
	"fmt"
	"strconv"
	"strings"

	"internal-developer-platform/src/features/kubernetes-workload-provisioning/internal/contracts"
	sharedErrors "internal-developer-platform/src/shared/errors"

	"k8s.io/apimachinery/pkg/api/resource"
)

func validDNSLabel(name string) bool {
	return name != "" && len(name) <= contracts.DNSLabelMaxLen && contracts.DNSLabelPattern.MatchString(name)
}

func ClusterValidateNamespace(req contracts.CreateNamespaceRequest, p contracts.ClusterInfoParams) (*contracts.ClusterQuotaPreset, error) {
	if !validDNSLabel(req.Name) {
		return nil, sharedErrors.NewValidationError("namespace name must be a DNS label of at most 63 characters").At("name")
	}
	if clusterReserved(req.Name, p) {
		return nil, sharedErrors.NewValidationError(contracts.MsgNamespaceReserved)
	}
	name := req.QuotaPreset
	if name == "" {
		name = p.DefaultQuotaPreset
	}
	preset, ok := p.QuotaPresets[name]
	if !ok {
		return nil, sharedErrors.NewValidationError("a quota preset is required and must be one of the declared presets").At("quotaPreset")
	}
	return &preset, nil
}

func clusterReserved(name string, p contracts.ClusterInfoParams) bool {
	if contains(p.ProtectedNames, name) {
		return true
	}
	for _, prefix := range p.ProtectedPrefixes {
		if strings.HasPrefix(name, prefix) {
			return true
		}
	}
	return false
}

func ClusterParseDryRun(raw string) (bool, error) {
	if raw == "" {
		return false, nil
	}
	dry, err := strconv.ParseBool(raw)
	if err != nil {
		return false, sharedErrors.NewValidationError("dryRun must be a boolean (true or false)").AtQuery("dryRun")
	}
	return dry, nil
}

func ClusterAggregateNodes(nodes []contracts.NodeInfo) contracts.NodeAggregate {
	out := contracts.NodeAggregate{}
	for _, n := range nodes {
		if n.Ready {
			out.NodesReady++
		} else {
			out.NodesNotReady++
		}
		out.Allocatable.CPUMillis += n.Allocatable.CPUMillis
		out.Allocatable.MemoryBytes += n.Allocatable.MemoryBytes
		out.Allocatable.Pods += n.Allocatable.Pods
		out.Allocatable.EphemeralStorageBytes += n.Allocatable.EphemeralStorageBytes
	}
	return out
}

func ClusterValidateClaim(req contracts.CreateClaimRequest, p contracts.ClusterInfoParams, classes []string) error {
	if !validDNSLabel(req.Name) || !validDNSLabel(req.Namespace) {
		return sharedErrors.NewValidationError("claim and namespace names must be DNS labels of at most 63 characters").At("name", "namespace")
	}
	if !contains(p.AccessModes, req.AccessMode) {
		return sharedErrors.NewValidationError("access mode is not in the allowed set").At("accessMode")
	}
	if !contains(classes, req.StorageClass) {
		return sharedErrors.NewValidationError("storage class does not exist in the cluster").At("storageClass")
	}
	return clusterValidateSize(req.Size, p.PVCMaxGi)
}

func clusterValidateSize(raw string, maxGi int) error {
	size, err := resource.ParseQuantity(raw)
	if err != nil || size.Sign() <= 0 {
		return sharedErrors.NewValidationError("size must be a positive quantity such as 10Gi").At("size")
	}
	if size.Value() > int64(maxGi)*contracts.BytesPerGi {
		return sharedErrors.NewValidationError(fmt.Sprintf("size must not exceed %dGi", maxGi)).At("size")
	}
	return nil
}

func ClusterValidateQuotaPreset(preset contracts.ClusterQuotaPreset) bool {
	for _, v := range []string{preset.CPU, preset.Memory, preset.Pods, preset.PersistentVolumeClaim, preset.RequestsStorage, preset.LoadBalancers, preset.EphemeralStorage} {
		if q, err := resource.ParseQuantity(v); err != nil || q.Sign() <= 0 {
			return false
		}
	}
	return true
}

func contains(values []string, want string) bool {
	for _, v := range values {
		if v == want {
			return true
		}
	}
	return false
}

func ClusterIsolation(namespaces []string, policies []contracts.NetworkPolicyInfo) []contracts.NamespaceIsolation {
	byNS := map[string]*contracts.NamespaceIsolation{}
	out := make([]contracts.NamespaceIsolation, len(namespaces))
	for i, ns := range namespaces {
		out[i].Namespace = ns
		byNS[ns] = &out[i]
	}
	for _, p := range policies {
		iso := byNS[p.Namespace]
		if iso == nil || !p.SelectsAllPods {
			continue
		}
		iso.DefaultDenyIngress = iso.DefaultDenyIngress || (contains(p.PolicyTypes, contracts.PolicyTypeIngress) && p.IngressRules == 0)
		iso.DefaultDenyEgress = iso.DefaultDenyEgress || (contains(p.PolicyTypes, contracts.PolicyTypeEgress) && p.EgressRules == 0)
	}
	return out
}

func ClusterSummarize(nodes []contracts.NodeInfo, pods []contracts.PodInfo, events []contracts.EventInfo) contracts.ClusterHealth {
	h := contracts.ClusterHealth{PodsByPhase: map[string]int{}}
	for _, n := range nodes {
		if n.Ready {
			h.NodesReady++
		} else {
			h.NodesNotReady++
		}
	}
	for _, p := range pods {
		h.PodsByPhase[p.Phase]++
	}
	for _, e := range events {
		if e.Type == contracts.EventTypeWarning {
			h.WarningEvents++
		}
	}
	return h
}

func ClusterSelectWorkloads(q contracts.FootprintQuery, p contracts.ClusterInfoParams, all []contracts.WorkloadInfo) ([]contracts.WorkloadInfo, string) {
	out := []contracts.WorkloadInfo{}
	method := contracts.ResolveByService
	if q.RunID != "" {
		method = contracts.ResolveByRunID
	}
	for _, w := range all {
		if q.RunID != "" && w.DeployRunID == q.RunID {
			out = append(out, w)
		} else if q.RunID == "" && w.Labels[p.AppNameLabelKey] == q.Service {
			out = append(out, w)
		}
	}
	return out, method
}

func ownedBy(pod contracts.PodInfo, w contracts.WorkloadInfo) bool {
	if pod.Namespace != w.Namespace {
		return false
	}
	owner := pod.Owner[strings.Index(pod.Owner, "/")+1:]
	return owner == w.Name || strings.HasPrefix(owner, w.Name+"-")
}

func selectorMatches(selector, labels map[string]string) bool {
	if len(selector) == 0 {
		return false
	}
	for k, v := range selector {
		if labels[k] != v {
			return false
		}
	}
	return true
}

type FootprintSources struct {
	Pods        []contracts.PodInfo
	Services    []contracts.ServiceInfo
	Ingresses   []contracts.IngressInfo
	Claims      []contracts.ClaimInfo
	Autoscalers []contracts.AutoscalerInfo
	Events      []contracts.EventInfo
}

func ClusterBuildFootprint(selected []contracts.WorkloadInfo, src FootprintSources) contracts.AppFootprint {
	fp := contracts.AppFootprint{
		Workloads: selected, Pods: []contracts.PodInfo{}, Services: []contracts.ServiceInfo{}, Ingresses: []contracts.IngressInfo{},
		Claims: []contracts.ClaimInfo{}, Autoscalers: []contracts.AutoscalerInfo{}, WarningEvents: []contracts.EventInfo{},
	}
	objects := map[string]bool{}
	for _, w := range selected {
		objects[w.Namespace+"/"+w.Name] = true
		footprintPods(&fp, w, src.Pods, objects)
		footprintServices(&fp, w, src.Services)
		footprintClaims(&fp, w, src.Claims)
		footprintAutoscalers(&fp, w, src.Autoscalers)
	}
	footprintIngresses(&fp, src.Ingresses)
	for _, e := range src.Events {
		if e.Type == contracts.EventTypeWarning && objects[e.Namespace+"/"+e.ObjectName] {
			fp.WarningEvents = append(fp.WarningEvents, e)
		}
	}
	return fp
}

func footprintPods(fp *contracts.AppFootprint, w contracts.WorkloadInfo, pods []contracts.PodInfo, objects map[string]bool) {
	for _, p := range pods {
		if ownedBy(p, w) {
			fp.Pods = append(fp.Pods, p)
			objects[p.Namespace+"/"+p.Name] = true
		}
	}
}

func footprintServices(fp *contracts.AppFootprint, w contracts.WorkloadInfo, services []contracts.ServiceInfo) {
	for _, s := range services {
		if s.Namespace == w.Namespace && selectorMatches(s.Selector, w.Labels) && !hasService(fp.Services, s) {
			fp.Services = append(fp.Services, s)
		}
	}
}

func hasService(list []contracts.ServiceInfo, s contracts.ServiceInfo) bool {
	for _, x := range list {
		if x.Namespace == s.Namespace && x.Name == s.Name {
			return true
		}
	}
	return false
}

func footprintClaims(fp *contracts.AppFootprint, w contracts.WorkloadInfo, claims []contracts.ClaimInfo) {
	for _, v := range w.Volumes {
		for _, c := range claims {
			if v.Kind == "persistentVolumeClaim" && c.Namespace == w.Namespace && c.Name == v.Name {
				fp.Claims = append(fp.Claims, c)
			}
		}
	}
}

func footprintAutoscalers(fp *contracts.AppFootprint, w contracts.WorkloadInfo, hpas []contracts.AutoscalerInfo) {
	for _, h := range hpas {
		if h.Namespace == w.Namespace && h.TargetKind == w.Kind && h.TargetName == w.Name {
			fp.Autoscalers = append(fp.Autoscalers, h)
		}
	}
}

func footprintIngresses(fp *contracts.AppFootprint, ingresses []contracts.IngressInfo) {
	for _, ing := range ingresses {
		for _, r := range ing.Rules {
			if hasService(fp.Services, contracts.ServiceInfo{Namespace: ing.Namespace, Name: r.Service}) {
				fp.Ingresses = append(fp.Ingresses, ing)
				break
			}
		}
	}
}
