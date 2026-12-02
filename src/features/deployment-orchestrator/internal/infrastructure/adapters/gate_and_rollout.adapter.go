/*
ALGORITHM & ARCHITECTURE BLUEPRINT: DEPLOYMENT ORCHESTRATOR GATE & K8S ROLLOUT ADAPTERS (V.3 role 11)

 1. Role:
    - Adapts security/policy bridge providers and executes real Kubernetes Namespace,
      Deployment, and Service reconciliation via k8s.io/client-go.
 2. Invariants:
    - Fail-closed when security, policy, or Kubernetes client is unavailable (I-06).
    - Zero fake/bypass drivers in production path; zero inline comments below header.
*/
package adapters

import (
	"context"
	"fmt"
	"strings"
	"sync"
	"time"

	"go.opentelemetry.io/otel/attribute"
	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	k8serrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/util/intstr"

	"internal-developer-platform/src/features/deployment-orchestrator/internal/contracts"
	"internal-developer-platform/src/features/deployment-orchestrator/internal/infrastructure/ports"
	k8sclient "internal-developer-platform/src/infra/clients/kubernetes"
	"internal-developer-platform/src/infra/observability/instrument"
	sharedErrors "internal-developer-platform/src/shared/errors"
)

type SecurityCheckFunc func(ctx context.Context, req contracts.DeployRequest) (bool, string, error)
type PolicyCheckFunc func(ctx context.Context, req contracts.DeployRequest) (bool, string, error)
type IdentityCheckFunc func(ctx context.Context, req contracts.DeployRequest) (bool, string, error)
type PreDeployHookFunc func(ctx context.Context, runID string, req contracts.DeployRequest) ([]contracts.StageResult, string, error)
type PostDeployHookFunc func(ctx context.Context, runID string, req contracts.DeployRequest) ([]contracts.StageResult, error)

type EcosystemBridgeAdapter struct {
	preFn  PreDeployHookFunc
	postFn PostDeployHookFunc
}

func NewEcosystemBridgeAdapter(preFn PreDeployHookFunc, postFn PostDeployHookFunc) *EcosystemBridgeAdapter {
	return &EcosystemBridgeAdapter{preFn: preFn, postFn: postFn}
}

func (a *EcosystemBridgeAdapter) RunPreDeployChecks(ctx context.Context, runID string, req contracts.DeployRequest) ([]contracts.StageResult, string, error) {
	if a.preFn == nil {
		return nil, "", nil
	}
	return a.preFn(ctx, runID, req)
}

func (a *EcosystemBridgeAdapter) RunPostDeployChecks(ctx context.Context, runID string, req contracts.DeployRequest) ([]contracts.StageResult, error) {
	if a.postFn == nil {
		return nil, nil
	}
	return a.postFn(ctx, runID, req)
}

type ParallelGateRunnerAdapter struct {
	security  ports.SecurityGatePort
	policy    ports.PolicyGatePort
	ecosystem ports.EcosystemGovernancePort
	identity  ports.IdentityGatePort
}

func NewParallelGateRunnerAdapter(
	security ports.SecurityGatePort,
	policy ports.PolicyGatePort,
	ecosystem ports.EcosystemGovernancePort,
) *ParallelGateRunnerAdapter {
	return &ParallelGateRunnerAdapter{security: security, policy: policy, ecosystem: ecosystem}
}

func (g *ParallelGateRunnerAdapter) WithIdentityGate(identity ports.IdentityGatePort) *ParallelGateRunnerAdapter {
	g.identity = identity
	return g
}

func (g *ParallelGateRunnerAdapter) RunPreDeployGates(ctx context.Context, runID string, req contracts.DeployRequest) ([]contracts.StageResult, string, error) {
	var wg sync.WaitGroup
	var secAllowed, polAllowed bool
	idAllowed := true
	var secReason, polReason, ecoReason, idReason string
	var secErr, polErr, ecoErr, idErr error
	var secDur, polDur, idDur int64
	var ecoStages []contracts.StageResult

	wg.Add(3)
	go func() {
		defer wg.Done()
		start := time.Now()
		secAllowed, secReason, secErr = g.security.CheckImageAdmission(ctx, req)
		secDur = time.Since(start).Milliseconds()
	}()
	go func() {
		defer wg.Done()
		start := time.Now()
		polAllowed, polReason, polErr = g.policy.CheckPolicyAdmission(ctx, req)
		polDur = time.Since(start).Milliseconds()
	}()
	go func() {
		defer wg.Done()
		if g.ecosystem != nil {
			ecoStages, ecoReason, ecoErr = g.ecosystem.RunPreDeployChecks(ctx, runID, req)
		}
	}()
	if g.identity != nil {
		wg.Add(1)
		go func() {
			defer wg.Done()
			start := time.Now()
			idAllowed, idReason, idErr = g.identity.CheckCallerIdentity(ctx, req)
			idDur = time.Since(start).Milliseconds()
		}()
	}
	wg.Wait()

	stages := make([]contracts.StageResult, 0, 3+len(ecoStages))
	if g.identity != nil {
		if idErr != nil {
			stages = append(stages, contracts.StageResult{Stage: "identity-integration", Status: contracts.StageStatusFailed, Message: idErr.Error(), DurationMs: idDur})
		} else if !idAllowed {
			stages = append(stages, contracts.StageResult{Stage: "identity-integration", Status: contracts.StageStatusBlocked, Message: idReason, DurationMs: idDur})
		} else {
			stages = append(stages, contracts.StageResult{Stage: "identity-integration", Status: contracts.StageStatusPassed, Message: "caller identity and trust verified", DurationMs: idDur})
		}
	}
	if secErr != nil {
		stages = append(stages, contracts.StageResult{Stage: "image-security", Status: contracts.StageStatusFailed, Message: secErr.Error(), DurationMs: secDur})
	} else if !secAllowed {
		stages = append(stages, contracts.StageResult{Stage: "image-security", Status: contracts.StageStatusBlocked, Message: secReason, DurationMs: secDur})
	} else {
		stages = append(stages, contracts.StageResult{Stage: "image-security", Status: contracts.StageStatusPassed, Message: "image digest admitted", DurationMs: secDur})
	}

	if polErr != nil {
		stages = append(stages, contracts.StageResult{Stage: "policy-as-code", Status: contracts.StageStatusFailed, Message: polErr.Error(), DurationMs: polDur})
	} else if !polAllowed {
		stages = append(stages, contracts.StageResult{Stage: "policy-as-code", Status: contracts.StageStatusBlocked, Message: polReason, DurationMs: polDur})
	} else {
		stages = append(stages, contracts.StageResult{Stage: "policy-as-code", Status: contracts.StageStatusPassed, Message: "policy admission passed", DurationMs: polDur})
	}

	stages = append(stages, ecoStages...)

	if idErr != nil {
		return stages, "", idErr
	}
	if secErr != nil {
		return stages, "", secErr
	}
	if polErr != nil {
		return stages, "", polErr
	}
	if ecoErr != nil {
		return stages, "", ecoErr
	}
	if !idAllowed {
		return stages, idReason, nil
	}
	if !secAllowed {
		return stages, secReason, nil
	}
	if !polAllowed {
		return stages, polReason, nil
	}
	if ecoReason != "" {
		return stages, ecoReason, nil
	}
	return stages, "", nil
}

type SecurityGateBridgeAdapter struct {
	fn SecurityCheckFunc
}

func NewSecurityGateBridgeAdapter(fn SecurityCheckFunc) *SecurityGateBridgeAdapter {
	return &SecurityGateBridgeAdapter{fn: fn}
}

func (a *SecurityGateBridgeAdapter) CheckImageAdmission(ctx context.Context, req contracts.DeployRequest) (bool, string, error) {
	if a.fn == nil {
		return false, "image-security gate bridge unavailable: fail-closed", sharedErrors.NewDownstreamUnavailableError("image-security bridge unavailable")
	}
	return a.fn(ctx, req)
}

type PolicyGateBridgeAdapter struct {
	fn PolicyCheckFunc
}

func NewPolicyGateBridgeAdapter(fn PolicyCheckFunc) *PolicyGateBridgeAdapter {
	return &PolicyGateBridgeAdapter{fn: fn}
}

func (a *PolicyGateBridgeAdapter) CheckPolicyAdmission(ctx context.Context, req contracts.DeployRequest) (bool, string, error) {
	if a.fn == nil {
		return false, "policy-as-code gate bridge unavailable: fail-closed", sharedErrors.NewDownstreamUnavailableError("policy-as-code bridge unavailable")
	}
	return a.fn(ctx, req)
}

type IdentityGateBridgeAdapter struct {
	fn IdentityCheckFunc
}

func NewIdentityGateBridgeAdapter(fn IdentityCheckFunc) *IdentityGateBridgeAdapter {
	return &IdentityGateBridgeAdapter{fn: fn}
}

func (a *IdentityGateBridgeAdapter) CheckCallerIdentity(ctx context.Context, req contracts.DeployRequest) (bool, string, error) {
	if a.fn == nil {
		return false, "identity-integration gate bridge unavailable: fail-closed", sharedErrors.NewDownstreamUnavailableError("identity-integration bridge unavailable")
	}
	return a.fn(ctx, req)
}

type LiveKubernetesRolloutAdapter struct {
	client *k8sclient.KubernetesClient
}

func NewLiveKubernetesRolloutAdapter(client *k8sclient.KubernetesClient) *LiveKubernetesRolloutAdapter {
	return &LiveKubernetesRolloutAdapter{client: client}
}

func (a *LiveKubernetesRolloutAdapter) ProvisionAndDeploy(ctx context.Context, req contracts.DeployRequest) (string, error) {
	return instrument.ClientSpanResult(ctx, "k8s.rollout provision_and_deploy", func(ctx context.Context) (string, error) {
		instrument.SetAttrs(ctx,
			attribute.String("k8s.namespace", req.Namespace),
			attribute.String("k8s.deployment", req.ServiceName),
			attribute.String("tenant.id", req.TenantID),
		)
		if a.client == nil {
			return "", sharedErrors.NewDownstreamUnavailableError("kubernetes cluster client unavailable: fail-closed")
		}

		labels := map[string]string{
			"app.kubernetes.io/name":       req.ServiceName,
			"app.kubernetes.io/managed-by": "idp-deployment-orchestrator",
			"idp.platform/tenant":          req.TenantID,
			"idp.platform/environment":     req.Environment,
		}

		if _, err := a.client.CreateOrUpdateNamespace(ctx, req.Namespace, labels); err != nil {
			return "", err
		}

		replicas := int32(req.Replicas)
		port := int32(req.Port)
		imageRef := fmt.Sprintf("%s@%s", req.ImageRepository, req.ImageDigest)
		if strings.Contains(req.ImageRepository, ":") {
			imageRef = req.ImageRepository
		}
		deploy := &appsv1.Deployment{
			ObjectMeta: metav1.ObjectMeta{
				Name:      req.ServiceName,
				Namespace: req.Namespace,
				Labels:    labels,
			},
			Spec: appsv1.DeploymentSpec{
				Replicas: &replicas,
				Selector: &metav1.LabelSelector{
					MatchLabels: map[string]string{"app.kubernetes.io/name": req.ServiceName},
				},
				Template: corev1.PodTemplateSpec{
					ObjectMeta: metav1.ObjectMeta{Labels: labels},
					Spec: corev1.PodSpec{
						Containers: []corev1.Container{
							{
								Name:            req.ServiceName,
								Image:           imageRef,
								ImagePullPolicy: corev1.PullIfNotPresent,
								Ports: []corev1.ContainerPort{{ContainerPort: port}},
								LivenessProbe: &corev1.Probe{
									ProbeHandler: corev1.ProbeHandler{
										HTTPGet: &corev1.HTTPGetAction{
											Path: "/health",
											Port: intstr.FromInt32(port),
										},
									},
								},
								ReadinessProbe: &corev1.Probe{
									ProbeHandler: corev1.ProbeHandler{
										HTTPGet: &corev1.HTTPGetAction{
											Path: "/ready",
											Port: intstr.FromInt32(port),
										},
									},
								},
							},
						},
					},
				},
			},
		}

		if _, err := a.client.CreateOrUpdateDeployment(ctx, req.Namespace, deploy); err != nil {
			return "", err
		}

		if err := a.reconcileService(ctx, req.Namespace, req.ServiceName, port, labels); err != nil {
			return "", err
		}

		return fmt.Sprintf("http://%s.%s.svc.cluster.local:%d", req.ServiceName, req.Namespace, req.Port), nil
	})
}

func (a *LiveKubernetesRolloutAdapter) reconcileService(
	ctx context.Context,
	namespace string,
	name string,
	port int32,
	labels map[string]string,
) error {
	svc := &corev1.Service{
		ObjectMeta: metav1.ObjectMeta{
			Name:      name,
			Namespace: namespace,
			Labels:    labels,
		},
		Spec: corev1.ServiceSpec{
			Selector: map[string]string{"app.kubernetes.io/name": name},
			Ports: []corev1.ServicePort{
				{
					Name:       "http",
					Port:       port,
					TargetPort: intstr.FromInt32(port),
				},
			},
		},
	}

	return a.client.Resilience().Execute(ctx, true, func(opCtx context.Context) error {
		cs := a.client.Clientset()
		existing, getErr := cs.CoreV1().Services(namespace).Get(opCtx, name, metav1.GetOptions{})
		if getErr != nil {
			if k8serrors.IsNotFound(getErr) {
				_, createErr := cs.CoreV1().Services(namespace).Create(opCtx, svc, metav1.CreateOptions{})
				return createErr
			}
			return getErr
		}
		svc.ResourceVersion = existing.ResourceVersion
		svc.Spec.ClusterIP = existing.Spec.ClusterIP
		_, updateErr := cs.CoreV1().Services(namespace).Update(opCtx, svc, metav1.UpdateOptions{})
		return updateErr
	})
}
