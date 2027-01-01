/*
ALGORITHM & ARCHITECTURE BLUEPRINT: ARGO ROLLOUTS ORCHESTRATOR ADAPTER (V.3 role 11, Invariant A, P0-02, P0-03, I-61)

 1. Purpose:
    - Real Kubernetes & Argo Rollouts client implementing ports.OrchestratorPort.
    - Reads real Pod readiness & envoy sidecar conditions; updates argoproj.io/v1alpha1 Rollout CRDs.
 2. Invariants:
    - ResilienceExecutor deadline/circuit-breaker/retry guards (I-04, I-14), rate limiting (I-13), kill switch (I-15).
    - Emits OpenTelemetry client spans (I-10) and standard integration metrics (I-120).
    - Zero inline comments below header.
*/

package adapters

import (
	"context"
	"fmt"
	"strings"
	"sync/atomic"
	"time"

	"go.opentelemetry.io/otel/attribute"
	"golang.org/x/time/rate"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/client-go/dynamic"
	"k8s.io/client-go/kubernetes"

	"internal-developer-platform/src/features/deployment-strategies/internal/contracts"
	"internal-developer-platform/src/infra/clients/resilience"
	"internal-developer-platform/src/infra/observability"
	"internal-developer-platform/src/infra/observability/instrument"
	"internal-developer-platform/src/shared/errors"
)

const (
	argoRolloutsIntegrationID = "deployment-strategies-k8s-argo-rollouts"
	argoFieldManager          = "idp-deployment-strategies"
	argoDefaultNamespace      = "default"
	argoDefaultRPS            = 50
	argoDefaultBurst          = 50
)

var rolloutGVR = schema.GroupVersionResource{
	Group:    "argoproj.io",
	Version:  "v1alpha1",
	Resource: "rollouts",
}

type ArgoRolloutsAdapter struct {
	kubeClient kubernetes.Interface
	dynClient  dynamic.Interface
	namespace  string
	executor   *resilience.ResilienceExecutor
	limiter    *rate.Limiter
	disabled   atomic.Bool
}

func NewArgoRolloutsAdapter(
	kubeClient kubernetes.Interface,
	dynClient dynamic.Interface,
	defaultNamespace string,
	resCfg resilience.ResilienceConfig,
) (*ArgoRolloutsAdapter, error) {
	if kubeClient == nil || dynClient == nil {
		return nil, instrument.FromExternal(errors.NewValidationError("kubernetes clientset and dynamic client are required"))
	}
	ns := strings.TrimSpace(defaultNamespace)
	if ns == "" {
		ns = argoDefaultNamespace
	}
	return &ArgoRolloutsAdapter{
		kubeClient: kubeClient,
		dynClient:  dynClient,
		namespace:  ns,
		executor:   resilience.NewResilienceExecutor(resCfg),
		limiter:    rate.NewLimiter(rate.Limit(argoDefaultRPS), argoDefaultBurst),
	}, nil
}

func (a *ArgoRolloutsAdapter) SetDisabled(disabled bool) {
	a.disabled.Store(disabled)
}

func (a *ArgoRolloutsAdapter) preflight(errKind *string) error {
	if a.disabled.Load() {
		*errKind = "disabled"
		return instrument.FromExternal(errors.NewDownstreamUnavailableError("argo rollouts adapter disabled by kill switch: fail-closed"))
	}
	if !a.limiter.Allow() {
		*errKind = "throttled"
		return instrument.FromExternal(errors.NewDownstreamRateLimitedError("argo rollouts k8s client rate limit exceeded"))
	}
	return nil
}

func (a *ArgoRolloutsAdapter) GetCanaryHealth(ctx context.Context, tenantID, workloadID string) (contracts.PodHealthReport, error) {
	startTime := time.Now()
	errKind := ""
	var report contracts.PodHealthReport
	err := instrument.ClientSpan(ctx, "deployment_strategies.adapter.argo.get_canary_health", func(spanCtx context.Context) error {
		if preErr := a.preflight(&errKind); preErr != nil {
			return preErr
		}
		return instrument.FromExternal(a.executor.Execute(spanCtx, true, tracedAttempts(contracts.SpanArgoAttempt, func(opCtx context.Context) error {
			var execErr error
			report, execErr = a.fetchCanaryReport(opCtx, a.resolveNamespace(tenantID), workloadID, &errKind)
			return execErr
		})))
	},
		attribute.String("integration.id", argoRolloutsIntegrationID),
		attribute.String("k8s.controller", "argo-rollouts"),
		attribute.String("tenant.id", tenantID),
		attribute.String("workload.id", workloadID),
	)
	recordArgoResult("get_canary_health", err, errKind, startTime)
	if err != nil {
		return contracts.PodHealthReport{}, err
	}
	return report, nil
}

func (a *ArgoRolloutsAdapter) fetchCanaryReport(ctx context.Context, ns, workloadID string, errKind *string) (contracts.PodHealthReport, error) {
	rolloutObj, getErr := a.dynClient.Resource(rolloutGVR).Namespace(ns).Get(ctx, workloadID, metav1.GetOptions{})
	if getErr != nil {
		mappedErr, kind := mapK8sTrafficError(getErr)
		*errKind = kind
		return contracts.PodHealthReport{}, instrument.FromExternal(mappedErr)
	}
	podList, listErr := a.kubeClient.CoreV1().Pods(ns).List(ctx, metav1.ListOptions{
		LabelSelector: fmt.Sprintf("app.kubernetes.io/name=%s,role=canary", workloadID),
	})
	if listErr != nil {
		mappedErr, kind := mapK8sTrafficError(listErr)
		*errKind = kind
		return contracts.PodHealthReport{}, instrument.FromExternal(mappedErr)
	}
	return aggregatePodHealth(extractRolloutDesiredReplicas(rolloutObj.Object), podList.Items), nil
}

func aggregatePodHealth(desiredReplicas int, pods []corev1.Pod) contracts.PodHealthReport {
	readyCount := 0
	sidecarInjected := len(pods) > 0
	sidecarHealthy := len(pods) > 0
	for _, pod := range pods {
		if isPodReady(pod) {
			readyCount++
		}
		injected, healthy := inspectEnvoySidecar(pod)
		if !injected {
			sidecarInjected = false
		}
		if !healthy {
			sidecarHealthy = false
		}
	}
	if desiredReplicas == 0 && len(pods) > 0 {
		desiredReplicas = len(pods)
	}
	return contracts.PodHealthReport{
		ReplicasDesired: desiredReplicas,
		ReplicasReady:   readyCount,
		SidecarInjected: sidecarInjected,
		SidecarHealthy:  sidecarHealthy,
	}
}

func (a *ArgoRolloutsAdapter) ScaleCanaryReplicas(ctx context.Context, tenantID, workloadID string, replicas int) error {
	startTime := time.Now()
	errKind := ""
	err := instrument.ClientSpan(ctx, "deployment_strategies.adapter.argo.scale_canary_replicas", func(spanCtx context.Context) error {
		if replicas < 0 {
			errKind = "rejected"
			return instrument.FromExternal(errors.NewValidationError("replicas cannot be negative").At("replicas"))
		}
		if preErr := a.preflight(&errKind); preErr != nil {
			return preErr
		}
		return instrument.FromExternal(a.executor.Execute(spanCtx, true, tracedAttempts(contracts.SpanArgoAttempt, func(opCtx context.Context) error {
			return a.applyRolloutMutation(opCtx, a.resolveNamespace(tenantID), workloadID, &errKind, func(u *unstructured.Unstructured) error {
				return setRolloutReplicas(u, replicas)
			})
		})))
	},
		attribute.String("integration.id", argoRolloutsIntegrationID),
		attribute.String("k8s.controller", "argo-rollouts"),
		attribute.String("tenant.id", tenantID),
		attribute.String("workload.id", workloadID),
		attribute.Int("replicas", replicas),
	)
	recordArgoResult("scale_canary_replicas", err, errKind, startTime)
	return err
}

func (a *ArgoRolloutsAdapter) PromoteStableRevision(ctx context.Context, tenantID, workloadID, targetImage string) error {
	startTime := time.Now()
	errKind := ""
	err := instrument.ClientSpan(ctx, "deployment_strategies.adapter.argo.promote_stable_revision", func(spanCtx context.Context) error {
		if strings.TrimSpace(targetImage) == "" {
			errKind = "rejected"
			return instrument.FromExternal(errors.NewValidationError("targetImage must not be empty").At("targetImage"))
		}
		if preErr := a.preflight(&errKind); preErr != nil {
			return preErr
		}
		return instrument.FromExternal(a.executor.Execute(spanCtx, true, tracedAttempts(contracts.SpanArgoAttempt, func(opCtx context.Context) error {
			return a.applyRolloutMutation(opCtx, a.resolveNamespace(tenantID), workloadID, &errKind, func(u *unstructured.Unstructured) error {
				return updateRolloutContainerImage(u.Object, targetImage)
			})
		})))
	},
		attribute.String("integration.id", argoRolloutsIntegrationID),
		attribute.String("k8s.controller", "argo-rollouts"),
		attribute.String("tenant.id", tenantID),
		attribute.String("workload.id", workloadID),
		attribute.String("image.target", targetImage),
	)
	recordArgoResult("promote_stable_revision", err, errKind, startTime)
	return err
}

func (a *ArgoRolloutsAdapter) applyRolloutMutation(ctx context.Context, ns, workloadID string, errKind *string, mutate func(*unstructured.Unstructured) error) error {
	resClient := a.dynClient.Resource(rolloutGVR).Namespace(ns)
	rolloutObj, getErr := resClient.Get(ctx, workloadID, metav1.GetOptions{})
	if getErr != nil {
		mappedErr, kind := mapK8sTrafficError(getErr)
		*errKind = kind
		return instrument.FromExternal(mappedErr)
	}
	if mutErr := mutate(rolloutObj); mutErr != nil {
		*errKind = "rejected"
		return mutErr
	}
	if _, updErr := resClient.Update(ctx, rolloutObj, metav1.UpdateOptions{FieldManager: argoFieldManager}); updErr != nil {
		mappedErr, kind := mapK8sTrafficError(updErr)
		*errKind = kind
		return instrument.FromExternal(mappedErr)
	}
	return nil
}

func tracedAttempts(name string, fn func(context.Context) error) func(context.Context) error {
	attempt := 0
	return func(ctx context.Context) error {
		attempt++
		return instrument.ClientSpan(ctx, name, fn, attribute.Int(contracts.AttrAttemptNumber, attempt))
	}
}

func recordArgoResult(op string, err error, errKind string, start time.Time) {
	if err != nil {
		if errKind == "" {
			errKind = "unavailable"
		}
		observability.RecordIntegrationCall(argoRolloutsIntegrationID, op, "error", errKind, time.Since(start))
		return
	}
	observability.RecordIntegrationCall(argoRolloutsIntegrationID, op, "success", "", time.Since(start))
}

func (a *ArgoRolloutsAdapter) resolveNamespace(tenantID string) string {
	trimmed := strings.TrimSpace(tenantID)
	if trimmed != "" {
		return trimmed
	}
	return a.namespace
}

func setRolloutReplicas(u *unstructured.Unstructured, replicas int) error {
	_, found, err := unstructured.NestedFieldNoCopy(u.Object, "spec")
	if err != nil || !found {
		return instrument.FromExternal(errors.NewValidationError("rollout spec missing or malformed"))
	}
	if setErr := unstructured.SetNestedField(u.Object, int64(replicas), "spec", "replicas"); setErr != nil {
		return instrument.FromExternal(errors.NewValidationError(setErr.Error()))
	}
	return nil
}

func extractRolloutDesiredReplicas(obj map[string]interface{}) int {
	val, found, err := unstructured.NestedInt64(obj, "spec", "replicas")
	if err != nil || !found {
		return 0
	}
	return int(val)
}

func isPodReady(pod corev1.Pod) bool {
	for _, cond := range pod.Status.Conditions {
		if cond.Type == corev1.PodReady && cond.Status == corev1.ConditionTrue {
			return true
		}
	}
	return false
}

func inspectEnvoySidecar(pod corev1.Pod) (bool, bool) {
	for _, cs := range pod.Status.ContainerStatuses {
		if cs.Name == "istio-proxy" {
			return true, cs.Ready
		}
	}
	return false, false
}

func updateRolloutContainerImage(obj map[string]interface{}, targetImage string) error {
	containers, found, err := unstructured.NestedSlice(obj, "spec", "template", "spec", "containers")
	if err != nil || !found || len(containers) == 0 {
		return instrument.FromExternal(errors.NewValidationError("rollout containers missing"))
	}
	if setErr := unstructured.SetNestedField(containers[0].(map[string]interface{}), targetImage, "image"); setErr != nil {
		return instrument.FromExternal(errors.NewValidationError("rollout primary container malformed"))
	}
	return instrument.FromExternal(unstructured.SetNestedSlice(obj, containers, "spec", "template", "spec", "containers"))
}
