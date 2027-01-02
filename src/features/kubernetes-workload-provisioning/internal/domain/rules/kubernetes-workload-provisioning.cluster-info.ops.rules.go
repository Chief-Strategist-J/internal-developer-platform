/*
ALGORITHM & ARCHITECTURE BLUEPRINT: CLUSTER OPERATIONS VALIDATION RULES (V.3 role 08)

 1. Role:
    - Pure stateless validation and normalization rules for Sections 3-10 cluster operations.
 2. Invariants:
    - Zero I/O, zero clocks, zero client-go calls. Zero inline comments below this header.
*/
package rules

import (
	"fmt"
	"net/url"
	"strconv"
	"strings"

	"internal-developer-platform/src/features/kubernetes-workload-provisioning/internal/contracts"
	sharedErrors "internal-developer-platform/src/shared/errors"
	"k8s.io/apimachinery/pkg/api/resource"
)

func ValidateClusterID(raw string) (string, error) {
	id := strings.TrimSpace(raw)
	if id == "" || len(id) > contracts.DNSLabelMaxLen {
		return "", sharedErrors.NewValidationError("clusterId must be 1 to 63 characters").At("clusterId")
	}
	return id, nil
}

func IsActiveLocalClusterID(clusterID string) bool {
	return clusterID == contracts.ClusterIDDefault || clusterID == contracts.ClusterIDLocal
}

// ValidatePodPhase accepts the Kubernetes pod phases; empty means no filter.
func ValidatePodPhase(phase string) error {
	switch strings.ToLower(phase) {
	case "", "pending", "running", "succeeded", "failed", "unknown":
		return nil
	}
	return sharedErrors.NewValidationError("phase must be Pending, Running, Succeeded, Failed or Unknown").AtQuery("phase")
}

func ValidateDNSResourceName(field, name string) error {
	if !validDNSLabel(name) {
		return sharedErrors.NewValidationError(field + " must be a valid DNS label of at most 63 characters").At(field)
	}
	return nil
}

func GuardProtectedNamespace(name string, p contracts.ClusterInfoParams) error {
	if clusterReserved(name, p) {
		return sharedErrors.NewRuleViolationError("PROTECTED_NAMESPACE", "operation is forbidden on protected system namespace "+name)
	}
	return nil
}

func NormalizeWorkloadKind(raw string) (string, error) {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "deployment", "deployments":
		return contracts.WorkloadKindDeployment, nil
	case "statefulset", "statefulsets":
		return contracts.WorkloadKindStateful, nil
	case "daemonset", "daemonsets":
		return contracts.WorkloadKindDaemon, nil
	case "job", "jobs":
		return contracts.WorkloadKindJob, nil
	case "cronjob", "cronjobs":
		return contracts.WorkloadKindCronJob, nil
	default:
		return "", sharedErrors.NewValidationError("workload kind must be Deployment, StatefulSet, DaemonSet, Job, or CronJob").At("kind")
	}
}

func ValidateCreateWorkload(req *contracts.CreateClusterWorkloadRequest) error {
	if req.Kind == "" {
		req.Kind = contracts.WorkloadKindDeployment
	}
	norm, err := NormalizeWorkloadKind(req.Kind)
	if err != nil {
		return err
	}
	req.Kind = norm
	if err := ValidateDNSResourceName("namespace", req.Namespace); err != nil {
		return err
	}
	if err := ValidateDNSResourceName("name", req.Name); err != nil {
		return err
	}
	if strings.TrimSpace(req.Image) == "" {
		return sharedErrors.NewValidationError("image is required").At("image")
	}
	return validateWorkloadResourcesAndSchedule(*req)
}

func validateWorkloadResourcesAndSchedule(req contracts.CreateClusterWorkloadRequest) error {
	if req.Replicas < 0 || req.Replicas > contracts.MaxScaleReplicas {
		return sharedErrors.NewValidationError("replicas must be between 0 and 1000").At("replicas")
	}
	if req.Kind == contracts.WorkloadKindCronJob && strings.TrimSpace(req.Schedule) == "" {
		return sharedErrors.NewValidationError("schedule is required for CronJob").At("schedule")
	}
	for _, raw := range []string{req.CPURequest, req.CPULimit, req.MemoryRequest, req.MemoryLimit} {
		if strings.TrimSpace(raw) == "" {
			continue
		}
		if q, err := resource.ParseQuantity(raw); err != nil || q.Sign() <= 0 {
			return sharedErrors.NewValidationError("resource quantity must be positive: " + raw)
		}
	}
	return nil
}

func ValidateScaleRequest(kind string, replicas int32) error {
	if kind != contracts.WorkloadKindDeployment && kind != contracts.WorkloadKindStateful && kind != contracts.WorkloadKindJob {
		return sharedErrors.NewRuleViolationError("WORKLOAD_NOT_SCALABLE", kind+" does not support replica scaling")
	}
	if replicas < 0 || replicas > contracts.MaxScaleReplicas {
		return sharedErrors.NewValidationError(fmt.Sprintf("replicas must be between 0 and %d", contracts.MaxScaleReplicas)).At("replicas")
	}
	return nil
}

func ValidateRestartableKind(kind string) error {
	if kind != contracts.WorkloadKindDeployment && kind != contracts.WorkloadKindStateful && kind != contracts.WorkloadKindDaemon {
		return sharedErrors.NewRuleViolationError("WORKLOAD_NOT_RESTARTABLE", kind+" does not support rolling restart")
	}
	return nil
}

func ParsePodLogsQuery(q url.Values) (contracts.PodLogsQuery, error) {
	out := contracts.PodLogsQuery{
		Container: strings.TrimSpace(q.Get(contracts.QueryContainer)),
		TailLines: contracts.DefaultLogTailLines,
	}
	if err := parseOptionalTailLines(q.Get(contracts.QueryTailLines), &out.TailLines); err != nil {
		return out, err
	}
	if err := parseOptionalSinceSeconds(q.Get(contracts.QuerySinceSeconds), &out.SinceSeconds); err != nil {
		return out, err
	}
	if err := parseOptionalBool(q.Get(contracts.QueryTimestamps), contracts.QueryTimestamps, &out.Timestamps); err != nil {
		return out, err
	}
	if err := parseOptionalBool(q.Get(contracts.QueryPrevious), contracts.QueryPrevious, &out.Previous); err != nil {
		return out, err
	}
	return out, nil
}

func parseOptionalTailLines(raw string, dst *int64) error {
	if strings.TrimSpace(raw) == "" {
		return nil
	}
	v, err := strconv.ParseInt(raw, 10, 64)
	if err != nil || v < contracts.MinLogTailLines || v > contracts.MaxLogTailLines {
		return sharedErrors.NewValidationError(fmt.Sprintf("%s must be between %d and %d", contracts.QueryTailLines, contracts.MinLogTailLines, contracts.MaxLogTailLines)).AtQuery(contracts.QueryTailLines)
	}
	*dst = v
	return nil
}

func parseOptionalSinceSeconds(raw string, dst *int64) error {
	if strings.TrimSpace(raw) == "" {
		return nil
	}
	v, err := strconv.ParseInt(raw, 10, 64)
	if err != nil || v < 1 {
		return sharedErrors.NewValidationError("sinceSeconds must be >= 1").AtQuery("sinceSeconds")
	}
	*dst = v
	return nil
}

func parseOptionalBool(raw, name string, dst *bool) error {
	if strings.TrimSpace(raw) == "" {
		return nil
	}
	b, err := strconv.ParseBool(raw)
	if err != nil {
		return sharedErrors.NewValidationError(name + " must be a boolean").AtQuery(name)
	}
	*dst = b
	return nil
}

func ValidateCreateService(req *contracts.CreateServiceRequest) error {
	if err := ValidateDNSResourceName("namespace", req.Namespace); err != nil {
		return err
	}
	if err := ValidateDNSResourceName("name", req.Name); err != nil {
		return err
	}
	if req.Type == "" {
		req.Type = "ClusterIP"
	}
	if err := ValidateServiceType(req.Type); err != nil {
		return err
	}
	return ValidateServicePorts(req.Ports)
}

func ValidateServiceType(t string) error {
	switch t {
	case "ClusterIP", "NodePort", "LoadBalancer":
		return nil
	default:
		return sharedErrors.NewValidationError("service type must be ClusterIP, NodePort, or LoadBalancer").At("type")
	}
}

func ValidateServicePorts(ports []contracts.ServicePortSpec) error {
	if len(ports) == 0 {
		return sharedErrors.NewValidationError("at least one service port is required").At("ports")
	}
	for _, p := range ports {
		if p.Port < 1 || p.Port > 65535 {
			return sharedErrors.NewValidationError("service port must be between 1 and 65535").At("ports")
		}
		if p.Protocol != "" && p.Protocol != "TCP" && p.Protocol != "UDP" && p.Protocol != "SCTP" {
			return sharedErrors.NewValidationError("service port protocol must be TCP, UDP, or SCTP").At("ports")
		}
	}
	return nil
}

func ValidateCreateConfigMap(req contracts.CreateConfigMapRequest) error {
	if err := ValidateDNSResourceName("namespace", req.Namespace); err != nil {
		return err
	}
	return ValidateDNSResourceName("name", req.Name)
}

func ValidateCreateSecret(req *contracts.CreateSecretRequest) error {
	if err := ValidateDNSResourceName("namespace", req.Namespace); err != nil {
		return err
	}
	if err := ValidateDNSResourceName("name", req.Name); err != nil {
		return err
	}
	if req.Type == "" {
		req.Type = "Opaque"
	}
	return nil
}

func ParseIfMatchVersion(raw string) (int64, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return 0, sharedErrors.NewPreconditionRequiredError("If-Match header is required")
	}
	unquoted := strings.Trim(trimmed, `"`)
	ver, err := strconv.ParseInt(unquoted, 10, 64)
	if err != nil || ver < 1 {
		return 0, sharedErrors.NewPreconditionFailedError("If-Match header does not match current ETag")
	}
	return ver, nil
}
