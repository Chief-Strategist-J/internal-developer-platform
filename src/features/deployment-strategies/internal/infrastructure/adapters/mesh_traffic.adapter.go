/*
ALGORITHM & ARCHITECTURE BLUEPRINT: MESH TRAFFIC ADAPTER (V.3 role 11, Invariant A, P0-02, P0-03, I-61)

 1. Purpose:
    - Configures real Istio VirtualService route destination weights via Kubernetes dynamic client.
    - Implements ports.TrafficPort using FieldManager "idp-deployment-strategies" (I-61).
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
	k8serrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/client-go/dynamic"

	"internal-developer-platform/src/features/deployment-strategies/internal/contracts"
	"internal-developer-platform/src/infra/clients/resilience"
	"internal-developer-platform/src/infra/observability"
	"internal-developer-platform/src/shared/errors"
)

const (
	meshIntegrationID    = "deployment-strategies-istio-mesh-traffic"
	meshFieldManager     = "idp-deployment-strategies"
	meshDefaultNamespace = "default"
	meshDefaultRPS       = 50
	meshDefaultBurst     = 50
)

var virtualServiceGVR = schema.GroupVersionResource{
	Group:    "networking.istio.io",
	Version:  "v1alpha3",
	Resource: "virtualservices",
}

type MeshTrafficAdapter struct {
	dynClient dynamic.Interface
	namespace string
	executor  *resilience.ResilienceExecutor
	limiter   *rate.Limiter
	disabled  atomic.Bool
}

func NewMeshTrafficAdapter(dynClient dynamic.Interface, defaultNamespace string, resCfg resilience.ResilienceConfig) (*MeshTrafficAdapter, error) {
	if dynClient == nil {
		return nil, errors.NewValidationError("kubernetes dynamic client must not be nil")
	}
	ns := strings.TrimSpace(defaultNamespace)
	if ns == "" {
		ns = meshDefaultNamespace
	}
	return &MeshTrafficAdapter{
		dynClient: dynClient,
		namespace: ns,
		executor:  resilience.NewResilienceExecutor(resCfg),
		limiter:   rate.NewLimiter(rate.Limit(meshDefaultRPS), meshDefaultBurst),
	}, nil
}

func (a *MeshTrafficAdapter) SetDisabled(disabled bool) {
	a.disabled.Store(disabled)
}

func (a *MeshTrafficAdapter) preflight(errKind *string, disabledErr error) error {
	if a.disabled.Load() {
		*errKind = "disabled"
		return disabledErr
	}
	if !a.limiter.Allow() {
		*errKind = "throttled"
		return errors.NewDownstreamRateLimitedError("mesh k8s client rate limit exceeded")
	}
	return nil
}

func (a *MeshTrafficAdapter) CheckMeshHealth(ctx context.Context, tenantID, workloadID string) error {
	startTime := time.Now()
	errKind := ""
	err := observability.WithClientSpan(ctx, "deployment_strategies.mesh.check_health", func(spanCtx context.Context) error {
		if preErr := a.preflight(&errKind, errors.NewConflictError("cloud service mesh routing disabled: no fallback")); preErr != nil {
			return preErr
		}
		return a.executor.Execute(spanCtx, true, tracedAttempts(contracts.SpanMeshAttempt, func(opCtx context.Context) error {
			return a.getVirtualServiceHealth(opCtx, a.resolveNamespace(tenantID), workloadID, &errKind)
		}))
	},
		attribute.String("integration.id", meshIntegrationID),
		attribute.String("mesh.system", "istio"),
		attribute.String("tenant.id", tenantID),
		attribute.String("workload.id", workloadID),
	)
	recordMeshResult("check_mesh_health", err, errKind, startTime)
	return err
}

func (a *MeshTrafficAdapter) getVirtualServiceHealth(ctx context.Context, ns, workloadID string, errKind *string) error {
	_, getErr := a.dynClient.Resource(virtualServiceGVR).Namespace(ns).Get(ctx, workloadID, metav1.GetOptions{})
	if getErr != nil {
		mappedErr, kind := mapK8sTrafficError(getErr)
		*errKind = kind
		if k8serrors.IsNotFound(getErr) {
			return errors.NewConflictError("cloud service mesh virtualservice missing: no fallback")
		}
		return mappedErr
	}
	return nil
}

func (a *MeshTrafficAdapter) SetTrafficWeight(ctx context.Context, tenantID, workloadID string, weightPct int) error {
	startTime := time.Now()
	errKind := ""
	err := observability.WithClientSpan(ctx, "deployment_strategies.mesh.set_traffic_weight", func(spanCtx context.Context) error {
		if weightPct < 0 || weightPct > 100 {
			errKind = "rejected"
			return errors.NewValidationError(fmt.Sprintf("invalid mesh weight %d: must be between 0 and 100", weightPct))
		}
		if preErr := a.preflight(&errKind, errors.NewDownstreamUnavailableError("mesh traffic adapter disabled by kill switch: fail-closed")); preErr != nil {
			return preErr
		}
		observability.GetSSPMetrics().MeshTrafficWeightTarget.WithLabelValues(workloadID).Set(float64(weightPct))
		return a.executor.Execute(spanCtx, true, tracedAttempts(contracts.SpanMeshAttempt, func(opCtx context.Context) error {
			return a.applyMeshTrafficWeight(opCtx, a.resolveNamespace(tenantID), workloadID, weightPct, &errKind)
		}))
	},
		attribute.String("integration.id", meshIntegrationID),
		attribute.String("mesh.system", "istio"),
		attribute.String("tenant.id", tenantID),
		attribute.String("workload.id", workloadID),
		attribute.Int("traffic.weight", weightPct),
	)
	recordMeshResult("set_traffic_weight", err, errKind, startTime)
	return err
}

func (a *MeshTrafficAdapter) applyMeshTrafficWeight(ctx context.Context, ns, workloadID string, weightPct int, errKind *string) error {
	resClient := a.dynClient.Resource(virtualServiceGVR).Namespace(ns)
	vsObj, getErr := resClient.Get(ctx, workloadID, metav1.GetOptions{})
	if getErr != nil {
		mappedErr, kind := mapK8sTrafficError(getErr)
		*errKind = kind
		return mappedErr
	}
	if setErr := updateVirtualServiceWeight(vsObj.Object, weightPct); setErr != nil {
		*errKind = "rejected"
		return setErr
	}
	if _, updErr := resClient.Update(ctx, vsObj, metav1.UpdateOptions{FieldManager: meshFieldManager}); updErr != nil {
		mappedErr, kind := mapK8sTrafficError(updErr)
		*errKind = kind
		return mappedErr
	}
	observability.GetSSPMetrics().MeshTrafficWeightActual.WithLabelValues(workloadID).Set(float64(weightPct))
	return nil
}

func updateVirtualServiceWeight(obj map[string]interface{}, weightPct int) error {
	httpRoutes, found, err := unstructured.NestedSlice(obj, "spec", "http")
	if err != nil || !found || len(httpRoutes) == 0 {
		return errors.NewValidationError("virtualservice spec.http routes missing")
	}
	firstRoute, ok := httpRoutes[0].(map[string]interface{})
	if !ok {
		return errors.NewValidationError("virtualservice route entry malformed")
	}
	destinations, found, err := unstructured.NestedSlice(firstRoute, "route")
	if err != nil || !found {
		return errors.NewValidationError("virtualservice destination weights missing")
	}
	updatedDests, applyErr := applySubsetWeights(destinations, weightPct)
	if applyErr != nil {
		return applyErr
	}
	firstRoute["route"] = updatedDests
	return unstructured.SetNestedSlice(obj, httpRoutes, "spec", "http")
}

func (a *MeshTrafficAdapter) GetTrafficWeight(ctx context.Context, tenantID, workloadID string) (int, error) {
	startTime := time.Now()
	errKind := ""
	var weight int
	err := observability.WithClientSpan(ctx, "deployment_strategies.mesh.get_traffic_weight", func(spanCtx context.Context) error {
		if preErr := a.preflight(&errKind, errors.NewDownstreamUnavailableError("mesh traffic adapter disabled by kill switch: fail-closed")); preErr != nil {
			return preErr
		}
		return a.executor.Execute(spanCtx, true, tracedAttempts(contracts.SpanMeshAttempt, func(opCtx context.Context) error {
			var execErr error
			weight, execErr = a.fetchVirtualServiceWeight(opCtx, a.resolveNamespace(tenantID), workloadID, &errKind)
			return execErr
		}))
	},
		attribute.String("integration.id", meshIntegrationID),
		attribute.String("mesh.system", "istio"),
		attribute.String("tenant.id", tenantID),
		attribute.String("workload.id", workloadID),
	)
	recordMeshResult("get_traffic_weight", err, errKind, startTime)
	if err != nil {
		return 0, err
	}
	return weight, nil
}

func (a *MeshTrafficAdapter) fetchVirtualServiceWeight(ctx context.Context, ns, workloadID string, errKind *string) (int, error) {
	vsObj, getErr := a.dynClient.Resource(virtualServiceGVR).Namespace(ns).Get(ctx, workloadID, metav1.GetOptions{})
	if getErr != nil {
		mappedErr, kind := mapK8sTrafficError(getErr)
		*errKind = kind
		return 0, mappedErr
	}
	extracted, extractErr := extractCanaryWeight(vsObj.Object)
	if extractErr != nil {
		*errKind = "rejected"
		return 0, extractErr
	}
	return extracted, nil
}

func recordMeshResult(op string, err error, errKind string, start time.Time) {
	if err != nil {
		if errKind == "" {
			errKind = "unavailable"
		}
		observability.RecordIntegrationCall(meshIntegrationID, op, "error", errKind, time.Since(start))
		return
	}
	observability.RecordIntegrationCall(meshIntegrationID, op, "success", "", time.Since(start))
}

func (a *MeshTrafficAdapter) resolveNamespace(tenantID string) string {
	trimmed := strings.TrimSpace(tenantID)
	if trimmed != "" {
		return trimmed
	}
	return a.namespace
}

func applySubsetWeights(destinations []interface{}, canaryWeight int) ([]interface{}, error) {
	stableWeight := 100 - canaryWeight
	canaryUpdated := false
	for _, rawDest := range destinations {
		destMap, ok := rawDest.(map[string]interface{})
		if !ok {
			continue
		}
		subset, _, _ := unstructured.NestedString(destMap, "destination", "subset")
		switch subset {
		case "canary":
			destMap["weight"] = int64(canaryWeight)
			canaryUpdated = true
		case "stable":
			destMap["weight"] = int64(stableWeight)
		}
	}
	if !canaryUpdated {
		return nil, errors.NewValidationError("virtualservice contains no canary destination subset")
	}
	return destinations, nil
}

func extractCanaryWeight(obj map[string]interface{}) (int, error) {
	httpRoutes, found, err := unstructured.NestedSlice(obj, "spec", "http")
	if err != nil || !found || len(httpRoutes) == 0 {
		return 0, errors.NewValidationError("virtualservice http routes missing")
	}
	firstRoute, ok := httpRoutes[0].(map[string]interface{})
	if !ok {
		return 0, errors.NewValidationError("virtualservice route entry malformed")
	}
	destinations, found, err := unstructured.NestedSlice(firstRoute, "route")
	if err != nil || !found {
		return 0, errors.NewValidationError("virtualservice destination weights missing")
	}
	return findCanarySubsetWeight(destinations)
}

func findCanarySubsetWeight(destinations []interface{}) (int, error) {
	for _, rawDest := range destinations {
		destMap, ok := rawDest.(map[string]interface{})
		if !ok {
			continue
		}
		if subset, _, _ := unstructured.NestedString(destMap, "destination", "subset"); subset == "canary" {
			if w, ok := parseNumericWeight(destMap["weight"]); ok {
				return w, nil
			}
		}
	}
	return 0, errors.NewNotFoundError("canary subset weight not found in virtualservice")
}

func parseNumericWeight(raw interface{}) (int, bool) {
	switch w := raw.(type) {
	case int64:
		return int(w), true
	case int:
		return w, true
	case float64:
		return int(w), true
	default:
		return 0, false
	}
}

func mapK8sTrafficError(err error) (error, string) {
	switch {
	case k8serrors.IsNotFound(err):
		return errors.NewNotFoundError(err.Error()), "rejected"
	case k8serrors.IsUnauthorized(err) || k8serrors.IsForbidden(err):
		return errors.NewUnauthorizedError(err.Error()), "credential_failure"
	case k8serrors.IsTooManyRequests(err):
		return errors.NewDownstreamRateLimitedError(err.Error()), "throttled"
	case k8serrors.IsConflict(err):
		return errors.NewConflictError(err.Error()), "rejected"
	case k8serrors.IsInvalid(err) || k8serrors.IsBadRequest(err):
		return errors.NewValidationError(err.Error()), "rejected"
	default:
		return errors.NewDownstreamUnavailableError(err.Error()), "unavailable"
	}
}
