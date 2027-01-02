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
	"encoding/json"
	"fmt"
	"internal-developer-platform/src/shared/kernel"
	"sync"
	"time"

	"go.opentelemetry.io/otel/attribute"
	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	k8serrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/util/intstr"
	"k8s.io/client-go/kubernetes"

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
	var stages []contracts.StageResult
	var reason string
	err := instrument.Span(ctx, "deployment-orchestrator.adapter.ecosystem_predeploy", func(ctx context.Context) (callErr error) {
		stages, reason, callErr = a.preFn(ctx, runID, req)
		return callErr
	})
	return stages, reason, err
}

func (a *EcosystemBridgeAdapter) RunPostDeployChecks(ctx context.Context, runID string, req contracts.DeployRequest) ([]contracts.StageResult, error) {
	if a.postFn == nil {
		return nil, nil
	}
	return instrument.SpanResult(ctx, "deployment-orchestrator.adapter.ecosystem_postdeploy", func(ctx context.Context) ([]contracts.StageResult, error) {
		return a.postFn(ctx, runID, req)
	})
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

type parallelGateOutcome struct {
	idAllowed  bool
	secAllowed bool
	polAllowed bool
	idReason   string
	secReason  string
	polReason  string
	ecoReason  string
	idErr      error
	secErr     error
	polErr     error
	ecoErr     error
	idDur      int64
	secDur     int64
	polDur     int64
	ecoStages  []contracts.StageResult
}

func (g *ParallelGateRunnerAdapter) RunPreDeployGates(ctx context.Context, runID string, req contracts.DeployRequest) ([]contracts.StageResult, string, error) {
	var out parallelGateOutcome
	_ = instrument.Span(ctx, "deployment-orchestrator.adapter.predeploy_gates", func(ctx context.Context) error {
		out = g.executeParallelGates(ctx, runID, req)
		return firstGateErr(out)
	})
	stages := buildGateStages(g.identity != nil, out)
	if err := firstGateErr(out); err != nil {
		return stages, "", err
	}
	return stages, firstGateBlockReason(out), nil
}

type timedGateTarget struct {
	allowed *bool
	reason  *string
	err     *error
	durMs   *int64
}

func (g *ParallelGateRunnerAdapter) executeParallelGates(ctx context.Context, runID string, req contracts.DeployRequest) parallelGateOutcome {
	out := parallelGateOutcome{idAllowed: true}
	var wg sync.WaitGroup
	launchTimedGate(ctx, &wg, timedGateTarget{&out.secAllowed, &out.secReason, &out.secErr, &out.secDur}, func(c context.Context) (bool, string, error) {
		return g.security.CheckImageAdmission(c, req)
	})
	launchTimedGate(ctx, &wg, timedGateTarget{&out.polAllowed, &out.polReason, &out.polErr, &out.polDur}, func(c context.Context) (bool, string, error) {
		return g.policy.CheckPolicyAdmission(c, req)
	})
	wg.Add(1)
	instrument.Launch(ctx, func(c context.Context) {
		defer wg.Done()
		if g.ecosystem != nil {
			out.ecoStages, out.ecoReason, out.ecoErr = g.ecosystem.RunPreDeployChecks(c, runID, req)
		}
	})
	if g.identity != nil {
		launchTimedGate(ctx, &wg, timedGateTarget{&out.idAllowed, &out.idReason, &out.idErr, &out.idDur}, func(c context.Context) (bool, string, error) {
			return g.identity.CheckCallerIdentity(c, req)
		})
	}
	wg.Wait()
	return out
}

func launchTimedGate(ctx context.Context, wg *sync.WaitGroup, target timedGateTarget, fn func(context.Context) (bool, string, error)) {
	wg.Add(1)
	instrument.Launch(ctx, func(c context.Context) {
		defer wg.Done()
		start := time.Now()
		*target.allowed, *target.reason, *target.err = fn(c)
		*target.durMs = time.Since(start).Milliseconds()
	})
}

type gateStageSpec struct {
	name    string
	passMsg string
	err     error
	allowed bool
	reason  string
	dur     int64
}

func buildGateStage(spec gateStageSpec) contracts.StageResult {
	if spec.err != nil {
		return contracts.StageResult{Stage: spec.name, Status: contracts.StageStatusFailed, Message: spec.err.Error(), DurationMs: spec.dur}
	}
	if !spec.allowed {
		return contracts.StageResult{Stage: spec.name, Status: contracts.StageStatusBlocked, Message: spec.reason, DurationMs: spec.dur}
	}
	msg := spec.passMsg
	if spec.reason != "" {
		msg += ": " + spec.reason
	}
	return contracts.StageResult{Stage: spec.name, Status: contracts.StageStatusPassed, Message: msg, DurationMs: spec.dur}
}

func buildGateStages(hasIdentity bool, out parallelGateOutcome) []contracts.StageResult {
	stages := make([]contracts.StageResult, 0, 3+len(out.ecoStages))
	if hasIdentity {
		stages = append(stages, buildGateStage(gateStageSpec{"identity-integration", "caller identity and trust verified", out.idErr, out.idAllowed, out.idReason, out.idDur}))
	}
	stages = append(stages, buildGateStage(gateStageSpec{"image-security", "image digest admitted", out.secErr, out.secAllowed, out.secReason, out.secDur}))
	stages = append(stages, buildGateStage(gateStageSpec{"policy-as-code", "policy admission passed", out.polErr, out.polAllowed, out.polReason, out.polDur}))
	return append(stages, out.ecoStages...)
}

func firstGateErr(out parallelGateOutcome) error {
	for _, err := range []error{out.idErr, out.secErr, out.polErr, out.ecoErr} {
		if err != nil {
			return err
		}
	}
	return nil
}

func firstGateBlockReason(out parallelGateOutcome) string {
	switch {
	case !out.idAllowed:
		return out.idReason
	case !out.secAllowed:
		return out.secReason
	case !out.polAllowed:
		return out.polReason
	default:
		return out.ecoReason
	}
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
	return tracedGate(ctx, "image_admission", req, a.fn)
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
	return tracedGate(ctx, "policy_admission", req, a.fn)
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
	return tracedGate(ctx, "caller_identity", req, a.fn)
}

func tracedGate(ctx context.Context, op string, req contracts.DeployRequest, fn func(context.Context, contracts.DeployRequest) (bool, string, error)) (allowed bool, reason string, err error) {
	err = instrument.Span(ctx, "deployment-orchestrator.adapter."+op, func(ctx context.Context) (callErr error) {
		allowed, reason, callErr = fn(ctx, req)
		return callErr
	})
	return allowed, reason, err
}

type ProgressiveRolloutFunc func(ctx context.Context, req contracts.DeployRequest, image, manifest string) error

type StopRolloutFunc func(ctx context.Context, tenantID, namespace, workload, reason string) error

type LiveKubernetesRolloutAdapter struct {
	client      *k8sclient.KubernetesClient
	settings    contracts.WorkloadSettings
	progressive ProgressiveRolloutFunc
	stopRollout StopRolloutFunc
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
		return a.applyWorkloadManifests(ctx, req)
	})
}

func (a *LiveKubernetesRolloutAdapter) applyWorkloadManifests(ctx context.Context, req contracts.DeployRequest) (string, error) {
	labels := buildWorkloadLabels(req)
	if err := a.guardServiceOwner(ctx, req); err != nil {
		return "", err
	}
	nsLabels, nsErr := a.namespaceLabels(ctx, req, labels)
	if nsErr != nil {
		return "", nsErr
	}
	if nsLabels != nil {
		err := instrument.ClientSpan(ctx, "k8s.rollout apply_namespace", func(c context.Context) error {
			_, applyErr := a.client.CreateOrUpdateNamespace(c, req.Namespace, nsLabels)
			return applyErr
		})
		if err != nil {
			return "", err
		}
	}
	if err := a.applyDeployment(ctx, req, labels); err != nil {
		return "", err
	}
	if err := a.reconcileService(ctx, req, labels); err != nil {
		return "", err
	}
	return fmt.Sprintf("http://%s.%s.svc.cluster.local:%d", req.ServiceName, req.Namespace, req.Port), nil
}

func (a *LiveKubernetesRolloutAdapter) applyDeployment(ctx context.Context, req contracts.DeployRequest, labels map[string]string) error {
	return instrument.ClientSpan(ctx, "k8s.rollout apply_deployment", func(c context.Context) error {
		deployment := buildWorkloadDeployment(req, labels)
		applyWorkloadSettings(&deployment.Spec, req, a.settings)
		if progressive, err := a.startProgressive(c, req, deployment); progressive || err != nil {
			return err
		}
		_, err := a.client.CreateOrUpdateDeploymentGuarded(c, req.Namespace, deployment, updateGuard(req, deployment))
		return err
	})
}

func (a *LiveKubernetesRolloutAdapter) attempt(ctx context.Context, name string, fn func(context.Context) error) error {
	return a.client.Resilience().Execute(ctx, true, func(opCtx context.Context) error {
		return instrument.ClientSpan(opCtx, name, fn)
	})
}

const tenantLabel = kernel.WorkloadTenantLabelKey

func tenantOwnerGuard(tenantID string) k8sclient.DeploymentGuard {
	return func(existing *appsv1.Deployment) error {
		return checkTenantOwner(existing.Labels, tenantID, "deployment")
	}
}

func checkTenantOwner(labels map[string]string, tenantID, kind string) error {
	if labels[tenantLabel] != tenantID {
		return sharedErrors.NewForbiddenError("a " + kind + " with this name in this namespace belongs to someone else")
	}
	return nil
}

func (a *LiveKubernetesRolloutAdapter) guardServiceOwner(ctx context.Context, req contracts.DeployRequest) error {
	return a.attempt(ctx, "k8s.rollout guard_service_owner", func(opCtx context.Context) error {
		existing, err := a.client.Clientset().CoreV1().Services(req.Namespace).Get(opCtx, req.ServiceName, metav1.GetOptions{})
		if k8serrors.IsNotFound(err) {
			return nil
		}
		if err != nil {
			return err
		}
		return checkTenantOwner(existing.Labels, req.TenantID, "service")
	})
}

func buildWorkloadLabels(req contracts.DeployRequest) map[string]string {
	return map[string]string{
		"app.kubernetes.io/name":       req.ServiceName,
		"app.kubernetes.io/managed-by": "idp-deployment-orchestrator",
		tenantLabel:                    req.TenantID,
		"idp.platform/environment":     req.Environment,
	}
}

func buildSourceAnnotations(req contracts.DeployRequest) map[string]string {
	out := map[string]string{}
	for key, value := range map[string]string{
		"idp.platform/repository-id": req.RepositoryID,
		"idp.platform/ref":           req.Ref,
		"idp.platform/commit-sha":    req.CommitSHA,
		annotationDeployRunID:        labelSafe(req.RunID),
	} {
		if value != "" {
			out[key] = value
		}
	}
	return out
}

func RenderWorkloadManifest(req contracts.DeployRequest, settings contracts.WorkloadSettings) (string, error) {
	deployment := buildWorkloadDeployment(req, buildWorkloadLabels(req))
	applyWorkloadSettings(&deployment.Spec, req, settings)
	raw, err := json.Marshal(deployment)
	return string(raw), err
}

func buildWorkloadDeployment(req contracts.DeployRequest, labels map[string]string) *appsv1.Deployment {
	replicas := int32(req.Replicas)
	port := int32(req.Port)
	imageRef := fmt.Sprintf("%s@%s", req.ImageRepository, req.ImageDigest)
	if contracts.HasImageTag(req.ImageRepository) {
		imageRef = req.ImageRepository
	}
	out := &appsv1.Deployment{
		ObjectMeta: metav1.ObjectMeta{Name: req.ServiceName, Namespace: req.Namespace, Labels: labels, Annotations: withCreatorRun(buildSourceAnnotations(req), req.RunID)},
		Spec: appsv1.DeploymentSpec{
			Replicas: &replicas,
			Selector: &metav1.LabelSelector{MatchLabels: map[string]string{"app.kubernetes.io/name": req.ServiceName}},
			Template: corev1.PodTemplateSpec{
				ObjectMeta: metav1.ObjectMeta{Labels: labels, Annotations: buildSourceAnnotations(req)},
				Spec:       buildWorkloadPodSpec(req.ServiceName, imageRef, port),
			},
		},
	}
	applyAppRuntime(&out.Spec, req)
	return out
}

func buildWorkloadPodSpec(name, imageRef string, port int32) corev1.PodSpec {
	return corev1.PodSpec{
		SecurityContext: &corev1.PodSecurityContext{SeccompProfile: &corev1.SeccompProfile{Type: corev1.SeccompProfileTypeRuntimeDefault}},
		Containers:      []corev1.Container{buildWorkloadContainer(name, imageRef, port)},
	}
}

func buildWorkloadContainer(name, imageRef string, port int32) corev1.Container {
	noEscalation := false
	return corev1.Container{
		Name: name, Image: imageRef, ImagePullPolicy: corev1.PullIfNotPresent,
		SecurityContext: &corev1.SecurityContext{AllowPrivilegeEscalation: &noEscalation},
		Ports:           []corev1.ContainerPort{{ContainerPort: port}},
		LivenessProbe:   &corev1.Probe{ProbeHandler: corev1.ProbeHandler{HTTPGet: &corev1.HTTPGetAction{Path: "/health", Port: intstr.FromInt32(port)}}},
		ReadinessProbe:  &corev1.Probe{ProbeHandler: corev1.ProbeHandler{HTTPGet: &corev1.HTTPGetAction{Path: "/ready", Port: intstr.FromInt32(port)}}},
	}
}

func (a *LiveKubernetesRolloutAdapter) reconcileService(ctx context.Context, req contracts.DeployRequest, labels map[string]string) error {
	svc := buildWorkloadService(req.Namespace, req.ServiceName, int32(req.Port), labels)
	applyAppServicePorts(svc, req)
	return a.attempt(ctx, "k8s.rollout reconcile_service", func(opCtx context.Context) error {
		services := a.client.Clientset().CoreV1().Services(req.Namespace)
		existing, getErr := services.Get(opCtx, req.ServiceName, metav1.GetOptions{})
		if k8serrors.IsNotFound(getErr) {
			svc.Annotations = withCreatorRun(map[string]string{}, req.RunID)
			_, createErr := services.Create(opCtx, svc, metav1.CreateOptions{})
			return createErr
		}
		if getErr != nil {
			return getErr
		}
		if err := checkTenantOwner(existing.Labels, req.TenantID, "service"); err != nil {
			return err
		}
		svc.Annotations = existing.Annotations
		svc.ResourceVersion = existing.ResourceVersion
		svc.Spec.ClusterIP = existing.Spec.ClusterIP
		_, updateErr := services.Update(opCtx, svc, metav1.UpdateOptions{})
		return updateErr
	})
}

func buildWorkloadService(namespace, name string, port int32, labels map[string]string) *corev1.Service {
	return &corev1.Service{
		ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: namespace, Labels: labels},
		Spec: corev1.ServiceSpec{
			Selector: map[string]string{"app.kubernetes.io/name": name},
			Ports:    []corev1.ServicePort{{Name: "http", Port: port, TargetPort: intstr.FromInt32(port)}},
		},
	}
}

func (a *LiveKubernetesRolloutAdapter) CompensateWorkload(ctx context.Context, req contracts.DeployRequest) error {
	return instrument.ClientSpan(ctx, "k8s.rollout compensate_workload", func(ctx context.Context) error {
		if a.client == nil {
			return sharedErrors.NewDownstreamUnavailableError("kubernetes cluster client unavailable: fail-closed")
		}
		unreverted := false
		err := a.attempt(ctx, "k8s.rollout delete_workload", func(opCtx context.Context) error {
			cs := a.client.Clientset()
			if later, err := supersededByLaterRun(opCtx, cs, req); err != nil || later {
				return err
			}
			if err := deleteOwnedAutoscaler(opCtx, cs, req); err != nil {
				return err
			}
			var err error
			if unreverted, err = deleteOwnedDeployment(opCtx, cs, req); err != nil {
				return err
			}
			return deleteOwnedService(opCtx, cs, req)
		})
		if err == nil && unreverted {
			return sharedErrors.NewRuleViolationError("ROLLOUT_NOT_REVERTED", "the failed update is still applied to the existing deployment")
		}
		return err
	})
}

func supersededByLaterRun(ctx context.Context, cs kubernetes.Interface, req contracts.DeployRequest) (bool, error) {
	dep, err := cs.AppsV1().Deployments(req.Namespace).Get(ctx, req.ServiceName, metav1.GetOptions{})
	if k8serrors.IsNotFound(err) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return dep.Spec.Template.Annotations[annotationDeployRunID] != labelSafe(req.RunID), nil
}

func deleteOwnedDeployment(ctx context.Context, cs kubernetes.Interface, req contracts.DeployRequest) (bool, error) {
	dep, err := cs.AppsV1().Deployments(req.Namespace).Get(ctx, req.ServiceName, metav1.GetOptions{})
	if k8serrors.IsNotFound(err) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	if !createdByRun(dep.Annotations, req.RunID) {
		return true, nil
	}
	if !isOwnedWorkloadLabels(dep.Labels, req.TenantID) {
		return false, sharedErrors.NewForbiddenError("refusing compensation delete: deployment not owned by orchestrator tenant")
	}
	if err := cs.AppsV1().Deployments(req.Namespace).Delete(ctx, req.ServiceName, metav1.DeleteOptions{}); err != nil && !k8serrors.IsNotFound(err) {
		return false, err
	}
	return false, nil
}

func deleteOwnedService(ctx context.Context, cs kubernetes.Interface, req contracts.DeployRequest) error {
	svc, err := cs.CoreV1().Services(req.Namespace).Get(ctx, req.ServiceName, metav1.GetOptions{})
	if k8serrors.IsNotFound(err) {
		return nil
	}
	if err != nil {
		return err
	}
	if !createdByRun(svc.Annotations, req.RunID) {
		return nil
	}
	if !isOwnedWorkloadLabels(svc.Labels, req.TenantID) {
		return sharedErrors.NewForbiddenError("refusing compensation delete: service not owned by orchestrator tenant")
	}
	if err := cs.CoreV1().Services(req.Namespace).Delete(ctx, req.ServiceName, metav1.DeleteOptions{}); err != nil && !k8serrors.IsNotFound(err) {
		return err
	}
	return nil
}

func isOwnedWorkloadLabels(labels map[string]string, tenantID string) bool {
	return labels["app.kubernetes.io/managed-by"] == "idp-deployment-orchestrator" && labels[tenantLabel] == tenantID
}

func (a *LiveKubernetesRolloutAdapter) LookupWorkload(ctx context.Context, req contracts.DeployRequest) (endpoint string, found bool, err error) {
	err = instrument.ClientSpan(ctx, "k8s.rollout lookup_workload", func(ctx context.Context) error {
		var lookupErr error
		endpoint, found, lookupErr = a.lookupWorkload(ctx, req)
		return lookupErr
	})
	return endpoint, found, err
}

func (a *LiveKubernetesRolloutAdapter) lookupWorkload(ctx context.Context, req contracts.DeployRequest) (string, bool, error) {
	if a.client == nil {
		return "", false, sharedErrors.NewDownstreamUnavailableError("kubernetes cluster client unavailable: fail-closed")
	}
	var applied bool
	err := a.attempt(ctx, "k8s.rollout get_workload", func(opCtx context.Context) error {
		var lookupErr error
		applied, lookupErr = runApplied(opCtx, a.client.Clientset(), req)
		return lookupErr
	})
	if err != nil || !applied {
		return "", false, err
	}
	return fmt.Sprintf("http://%s.%s.svc.cluster.local:%d", req.ServiceName, req.Namespace, req.Port), true, nil
}

func runApplied(ctx context.Context, cs kubernetes.Interface, req contracts.DeployRequest) (bool, error) {
	dep, err := cs.AppsV1().Deployments(req.Namespace).Get(ctx, req.ServiceName, metav1.GetOptions{})
	if k8serrors.IsNotFound(err) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	runID := labelSafe(req.RunID)
	if runID == "" || dep.Spec.Template.Annotations[annotationDeployRunID] != runID {
		return false, nil
	}
	svc, err := cs.CoreV1().Services(req.Namespace).Get(ctx, req.ServiceName, metav1.GetOptions{})
	if k8serrors.IsNotFound(err) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return len(svc.Spec.Ports) > 0 && svc.Spec.Ports[0].Port == int32(req.Port), nil
}
