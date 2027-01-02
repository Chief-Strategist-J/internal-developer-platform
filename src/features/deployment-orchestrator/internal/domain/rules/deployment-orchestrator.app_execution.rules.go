/*
ALGORITHM & ARCHITECTURE BLUEPRINT: DEPLOYMENT ORCHESTRATOR APP EXECUTION RULES (V.3 role 05)

 1. Role:
    - Validates application runtime input, builds the request the rollout applies, and classifies failures.
 2. Invariants:
    - Same namespace, name and image admission rules as direct deployments; unsupported strategies fail, never downgrade.
    - Zero IO, zero state, zero inline comments below this header.
*/
package rules

import (
	"regexp"
	"strings"

	"internal-developer-platform/src/features/deployment-orchestrator/internal/contracts"
	sharedErrors "internal-developer-platform/src/shared/errors"
)

var (
	cpuPattern    = regexp.MustCompile(`^([0-9]+(\.[0-9]+)?|[0-9]+m)$`)
	memoryPattern = regexp.MustCompile(`^[0-9]+(Ki|Mi|Gi|Ti)$`)
)

var failureRules = []struct {
	category string
	phase    string
	markers  []string
}{
	{contracts.FailureImagePull, contracts.PhasePullImage, []string{"ImagePull", "ErrImage"}},
	{contracts.FailurePolicyRejected, contracts.PhaseValidate, []string{"admission", "denied request", "forbidden:"}},
	{contracts.FailureResourceUnavailable, contracts.PhaseStart, []string{"Insufficient", "exceeded quota", "Unschedulable"}},
	{contracts.FailureContainerStart, contracts.PhaseStart, []string{"CrashLoopBackOff", "CreateContainer", "RunContainer", "OOMKilled", "Error:"}},
	{contracts.FailureHealthCheck, contracts.PhaseHealthCheck, []string{"ContainersNotReady", "timed out progressing"}},
}

func AppDeployRequest(dep contracts.ApplicationDeployment, appName string, policy BuildPolicy) (contracts.DeployRequest, error) {
	strategy := dep.Strategy.Type
	if strategy != "ROLLING" && strategy != "RECREATE" {
		return contracts.DeployRequest{}, sharedErrors.NewRuleViolationError("STRATEGY_UNSUPPORTED", strategy+" is not executed for application deployments yet")
	}
	if err := ValidateAppRuntime(dep.Runtime); err != nil {
		return contracts.DeployRequest{}, err
	}
	req := contracts.DeployRequest{
		TenantID: dep.TenantID, ServiceName: appName + "-" + dep.Environment, Namespace: dep.Target.Namespace,
		Environment: dep.Environment, ImageRepository: dep.Image.Repository, ImageDigest: dep.Image.Digest,
		Replicas: dep.Runtime.Replicas, RunID: dep.ID,
	}
	if len(dep.Runtime.Ports) > 0 {
		req.Port = dep.Runtime.Ports[0].ContainerPort
	}
	req, err := NormalizeAndValidateWith(req, policy)
	runtime := dep.Runtime
	req.Runtime, req.Recreate = &runtime, strategy == "RECREATE"
	return req, err
}

func ValidateAppRuntime(r contracts.RuntimeSpec) error {
	if res := r.Resources; res != nil {
		if res.CPU != "" && !cpuPattern.MatchString(res.CPU) {
			return sharedErrors.NewValidationError("runtime.resources.cpu must be a number of cores or millicores such as 500m").At("runtime/resources/cpu")
		}
		if res.Memory != "" && !memoryPattern.MatchString(res.Memory) {
			return sharedErrors.NewValidationError("runtime.resources.memory must be a number with Ki, Mi, Gi or Ti").At("runtime/resources/memory")
		}
	}
	for _, p := range r.Ports {
		if p.ContainerPort < 1 || p.ContainerPort > 65535 || (p.Protocol != "TCP" && p.Protocol != "UDP") {
			return sharedErrors.NewValidationError("runtime.ports need containerPort 1-65535 and protocol TCP or UDP").At("runtime/ports")
		}
	}
	return validateHealthType(r.HealthCheck)
}

func validateHealthType(hc *contracts.HealthCheckSpec) error {
	if hc == nil || hc.Type == "HTTP" || hc.Type == "TCP" || (hc.Type == "EXEC" && len(hc.Command) > 0) {
		return nil
	}
	return sharedErrors.NewValidationError("runtime.healthCheck.type must be HTTP, TCP or EXEC with a command").At("runtime/healthCheck/type")
}

func DeploymentFailureFor(category, phase, message string) contracts.DeploymentFailure {
	if len(message) > contracts.MaxFailureMessageLen {
		message = strings.ToValidUTF8(message[:contracts.MaxFailureMessageLen], "")
	}
	started := phase == contracts.PhaseHealthCheck
	return contracts.DeploymentFailure{
		Category: category, Phase: phase, Message: message,
		ImagePulled: started || phase == contracts.PhaseStart, ContainerStarted: started,
		Retryable: category == contracts.FailureTimeout || category == contracts.FailureResourceUnavailable,
	}
}

func ClassifyRolloutFailure(message string) contracts.DeploymentFailure {
	for _, rule := range failureRules {
		for _, marker := range rule.markers {
			if strings.Contains(message, marker) {
				return DeploymentFailureFor(rule.category, rule.phase, message)
			}
		}
	}
	return DeploymentFailureFor(contracts.FailureUnknown, contracts.PhaseStart, message)
}
