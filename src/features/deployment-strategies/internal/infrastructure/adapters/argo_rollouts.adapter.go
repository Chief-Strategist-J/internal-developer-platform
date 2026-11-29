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
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/client-go/dynamic"
	"k8s.io/client-go/kubernetes"

	"internal-developer-platform/src/features/deployment-strategies/internal/contracts"
	"internal-developer-platform/src/infra/clients/resilience"
	"internal-developer-platform/src/infra/observability"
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
		return nil, errors.NewValidationError("kubernetes clientset and dynamic client are required")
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

func (a *ArgoRolloutsAdapter) GetCanaryHealth(ctx context.Context, tenantID, workloadID string) (contracts.PodHealthReport, error) {
	startTime := time.Now()
	errKind := ""
	var report contracts.PodHealthReport

	err := observability.WithClientSpan(ctx, "deployment_strategies.argo.get_canary_health", func(spanCtx context.Context) error {
		if a.disabled.Load() {
			errKind = "disabled"
			return errors.NewDownstreamUnavailableError("argo rollouts adapter disabled by kill switch: fail-closed")
		}
		if !a.limiter.Allow() {
			errKind = "throttled"
			return errors.NewDownstreamRateLimitedError("argo rollouts k8s client rate limit exceeded")
		}
		ns := a.resolveNamespace(tenantID)

		return a.executor.Execute(spanCtx, true, func(opCtx context.Context) error {
			rolloutObj, getErr := a.dynClient.Resource(rolloutGVR).Namespace(ns).Get(opCtx, workloadID, metav1.GetOptions{})
			if getErr != nil {
				mappedErr, kind := mapK8sTrafficError(getErr)
				errKind = kind
				return mappedErr
			}

			desiredReplicas := extractRolloutDesiredReplicas(rolloutObj.Object)
			podList, listErr := a.kubeClient.CoreV1().Pods(ns).List(opCtx, metav1.ListOptions{
				LabelSelector: fmt.Sprintf("app.kubernetes.io/name=%s,role=canary", workloadID),
			})
			if listErr != nil {
				mappedErr, kind := mapK8sTrafficError(listErr)
				errKind = kind
				return mappedErr
			}

			readyCount := 0
			sidecarInjected := false
			sidecarHealthy := false
			if len(podList.Items) > 0 {
				sidecarInjected = true
				sidecarHealthy = true
			}
			for _, pod := range podList.Items {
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

			if desiredReplicas == 0 && len(podList.Items) > 0 {
				desiredReplicas = len(podList.Items)
			}
			report = contracts.PodHealthReport{
				ReplicasDesired: desiredReplicas,
				ReplicasReady:   readyCount,
				SidecarInjected: sidecarInjected,
				SidecarHealthy:  sidecarHealthy,
			}
			return nil
		})
	},
		attribute.String("integration.id", argoRolloutsIntegrationID),
		attribute.String("k8s.controller", "argo-rollouts"),
		attribute.String("tenant.id", tenantID),
		attribute.String("workload.id", workloadID),
	)

	if err != nil {
		if errKind == "" {
			errKind = "unavailable"
		}
		observability.RecordIntegrationCall(argoRolloutsIntegrationID, "get_canary_health", "error", errKind, time.Since(startTime))
		return contracts.PodHealthReport{}, err
	}
	observability.RecordIntegrationCall(argoRolloutsIntegrationID, "get_canary_health", "success", "", time.Since(startTime))
	return report, nil
}

func (a *ArgoRolloutsAdapter) ScaleCanaryReplicas(ctx context.Context, tenantID, workloadID string, replicas int) error {
	startTime := time.Now()
	errKind := ""

	err := observability.WithClientSpan(ctx, "deployment_strategies.argo.scale_canary_replicas", func(spanCtx context.Context) error {
		if a.disabled.Load() {
			errKind = "disabled"
			return errors.NewDownstreamUnavailableError("argo rollouts adapter disabled by kill switch: fail-closed")
		}
		if replicas < 0 {
			errKind = "rejected"
			return errors.NewValidationError("replicas cannot be negative")
		}
		if !a.limiter.Allow() {
			errKind = "throttled"
			return errors.NewDownstreamRateLimitedError("argo rollouts k8s client rate limit exceeded")
		}
		ns := a.resolveNamespace(tenantID)

		return a.executor.Execute(spanCtx, true, func(opCtx context.Context) error {
			resClient := a.dynClient.Resource(rolloutGVR).Namespace(ns)
			rolloutObj, getErr := resClient.Get(opCtx, workloadID, metav1.GetOptions{})
			if getErr != nil {
				mappedErr, kind := mapK8sTrafficError(getErr)
				errKind = kind
				return mappedErr
			}
			spec, ok := rolloutObj.Object["spec"].(map[string]interface{})
			if !ok {
				errKind = "rejected"
				return errors.NewValidationError("rollout spec missing or malformed")
			}
			spec["replicas"] = int64(replicas)
			_, updErr := resClient.Update(opCtx, rolloutObj, metav1.UpdateOptions{FieldManager: argoFieldManager})
			if updErr != nil {
				mappedErr, kind := mapK8sTrafficError(updErr)
				errKind = kind
				return mappedErr
			}
			return nil
		})
	},
		attribute.String("integration.id", argoRolloutsIntegrationID),
		attribute.String("k8s.controller", "argo-rollouts"),
		attribute.String("tenant.id", tenantID),
		attribute.String("workload.id", workloadID),
		attribute.Int("replicas", replicas),
	)

	if err != nil {
		if errKind == "" {
			errKind = "unavailable"
		}
		observability.RecordIntegrationCall(argoRolloutsIntegrationID, "scale_canary_replicas", "error", errKind, time.Since(startTime))
		return err
	}
	observability.RecordIntegrationCall(argoRolloutsIntegrationID, "scale_canary_replicas", "success", "", time.Since(startTime))
	return nil
}

func (a *ArgoRolloutsAdapter) PromoteStableRevision(ctx context.Context, tenantID, workloadID, targetImage string) error {
	startTime := time.Now()
	errKind := ""

	err := observability.WithClientSpan(ctx, "deployment_strategies.argo.promote_stable_revision", func(spanCtx context.Context) error {
		if a.disabled.Load() {
			errKind = "disabled"
			return errors.NewDownstreamUnavailableError("argo rollouts adapter disabled by kill switch: fail-closed")
		}
		if strings.TrimSpace(targetImage) == "" {
			errKind = "rejected"
			return errors.NewValidationError("targetImage must not be empty")
		}
		if !a.limiter.Allow() {
			errKind = "throttled"
			return errors.NewDownstreamRateLimitedError("argo rollouts k8s client rate limit exceeded")
		}
		ns := a.resolveNamespace(tenantID)

		return a.executor.Execute(spanCtx, true, func(opCtx context.Context) error {
			resClient := a.dynClient.Resource(rolloutGVR).Namespace(ns)
			rolloutObj, getErr := resClient.Get(opCtx, workloadID, metav1.GetOptions{})
			if getErr != nil {
				mappedErr, kind := mapK8sTrafficError(getErr)
				errKind = kind
				return mappedErr
			}
			if setErr := updateRolloutContainerImage(rolloutObj.Object, targetImage); setErr != nil {
				errKind = "rejected"
				return setErr
			}
			_, updErr := resClient.Update(opCtx, rolloutObj, metav1.UpdateOptions{FieldManager: argoFieldManager})
			if updErr != nil {
				mappedErr, kind := mapK8sTrafficError(updErr)
				errKind = kind
				return mappedErr
			}
			return nil
		})
	},
		attribute.String("integration.id", argoRolloutsIntegrationID),
		attribute.String("k8s.controller", "argo-rollouts"),
		attribute.String("tenant.id", tenantID),
		attribute.String("workload.id", workloadID),
		attribute.String("image.target", targetImage),
	)

	if err != nil {
		if errKind == "" {
			errKind = "unavailable"
		}
		observability.RecordIntegrationCall(argoRolloutsIntegrationID, "promote_stable_revision", "error", errKind, time.Since(startTime))
		return err
	}
	observability.RecordIntegrationCall(argoRolloutsIntegrationID, "promote_stable_revision", "success", "", time.Since(startTime))
	return nil
}

func (a *ArgoRolloutsAdapter) resolveNamespace(tenantID string) string {
	trimmed := strings.TrimSpace(tenantID)
	if trimmed != "" {
		return trimmed
	}
	return a.namespace
}

func extractRolloutDesiredReplicas(obj map[string]interface{}) int {
	spec, ok := obj["spec"].(map[string]interface{})
	if !ok {
		return 0
	}
	switch r := spec["replicas"].(type) {
	case int64:
		return int(r)
	case int:
		return r
	case float64:
		return int(r)
	default:
		return 0
	}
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
	spec, ok := obj["spec"].(map[string]interface{})
	if !ok {
		return errors.NewValidationError("rollout spec missing")
	}
	tpl, ok := spec["template"].(map[string]interface{})
	if !ok {
		return errors.NewValidationError("rollout template missing")
	}
	podSpec, ok := tpl["spec"].(map[string]interface{})
	if !ok {
		return errors.NewValidationError("rollout pod spec missing")
	}
	containers, ok := podSpec["containers"].([]interface{})
	if !ok || len(containers) == 0 {
		return errors.NewValidationError("rollout containers missing")
	}
	first, ok := containers[0].(map[string]interface{})
	if !ok {
		return errors.NewValidationError("rollout primary container malformed")
	}
	first["image"] = targetImage
	return nil
}
