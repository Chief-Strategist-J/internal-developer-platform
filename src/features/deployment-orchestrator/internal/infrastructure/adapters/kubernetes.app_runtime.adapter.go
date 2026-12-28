/*
ALGORITHM & ARCHITECTURE BLUEPRINT: APPLICATION RUNTIME TO CONTAINER MAPPING (V.3 role 11)

 1. Role:
    - Translates an application's declared resources and health check into the container spec.
 2. Invariants:
    - Nothing undeclared is invented: no health check means no probe; quantities are validated by the domain rules.
    - Zero inline comments below this header.
*/
package adapters

import (
	"context"
	"strconv"

	corev1 "k8s.io/api/core/v1"
	k8serrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/api/resource"
	"k8s.io/apimachinery/pkg/util/intstr"

	"internal-developer-platform/src/features/deployment-orchestrator/internal/contracts"
	sharedErrors "internal-developer-platform/src/shared/errors"
)

func (a *LiveKubernetesRolloutAdapter) ApplyAppWorkload(ctx context.Context, req contracts.DeployRequest) error {
	_, err := a.ProvisionAndDeploy(ctx, req)
	if k8serrors.IsInvalid(err) || k8serrors.IsForbidden(err) || k8serrors.IsBadRequest(err) {
		return atBoundary(sharedErrors.NewRuleViolationError("CLUSTER_REJECTED", "the cluster rejected the workload definition"), err)
	}
	return err
}

func appContainerPorts(req contracts.DeployRequest) []corev1.ContainerPort {
	out := make([]corev1.ContainerPort, 0, len(req.Runtime.Ports))
	for _, p := range req.Runtime.Ports {
		out = append(out, corev1.ContainerPort{Name: portName(p), ContainerPort: int32(p.ContainerPort), Protocol: corev1.Protocol(p.Protocol)})
	}
	return out
}

func applyAppServicePorts(svc *corev1.Service, req contracts.DeployRequest) {
	if req.Runtime == nil || len(req.Runtime.Ports) == 0 {
		return
	}
	svc.Spec.Ports = nil
	for _, p := range req.Runtime.Ports {
		svc.Spec.Ports = append(svc.Spec.Ports, corev1.ServicePort{Name: portName(p), Port: int32(p.ContainerPort), TargetPort: intstr.FromInt32(int32(p.ContainerPort)), Protocol: corev1.Protocol(p.Protocol)})
	}
}

func portName(p contracts.PortMapping) string {
	if p.Name != "" {
		return p.Name
	}
	return "port-" + strconv.Itoa(p.ContainerPort)
}

func appResources(spec *contracts.ResourceSpec) corev1.ResourceRequirements {
	list := corev1.ResourceList{}
	if spec != nil {
		for name, value := range map[corev1.ResourceName]string{corev1.ResourceCPU: spec.CPU, corev1.ResourceMemory: spec.Memory} {
			if q, err := resource.ParseQuantity(value); err == nil {
				list[name] = q
			}
		}
	}
	return corev1.ResourceRequirements{Requests: list, Limits: list}
}

func appProbe(hc *contracts.HealthCheckSpec, port int) *corev1.Probe {
	if hc == nil {
		return nil
	}
	if hc.Port != nil {
		port = *hc.Port
	}
	p := &corev1.Probe{
		InitialDelaySeconds: probeValue(hc.StartPeriodSeconds), PeriodSeconds: probeValue(hc.IntervalSeconds),
		TimeoutSeconds: probeValue(hc.TimeoutSeconds), FailureThreshold: probeValue(hc.Retries),
	}
	switch hc.Type {
	case "HTTP":
		p.HTTPGet = &corev1.HTTPGetAction{Path: hc.Path, Port: intstr.FromInt32(int32(port))}
	case "TCP":
		p.TCPSocket = &corev1.TCPSocketAction{Port: intstr.FromInt32(int32(port))}
	case "EXEC":
		p.Exec = &corev1.ExecAction{Command: hc.Command}
	default:
		return nil
	}
	return p
}

func probeValue(v *int) int32 {
	if v == nil {
		return 0
	}
	return int32(*v)
}
