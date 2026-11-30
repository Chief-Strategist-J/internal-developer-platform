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
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/client-go/dynamic"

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

func (a *MeshTrafficAdapter) CheckMeshHealth(ctx context.Context, tenantID, workloadID string) error {
	startTime := time.Now()
	errKind := ""

	err := observability.WithClientSpan(ctx, "deployment_strategies.mesh.check_health", func(spanCtx context.Context) error {
		if a.disabled.Load() {
			errKind = "disabled"
			return errors.NewConflictError("cloud service mesh routing disabled: no fallback")
		}
		if !a.limiter.Allow() {
			errKind = "throttled"
			return errors.NewDownstreamRateLimitedError("mesh health k8s client rate limit exceeded")
		}
		ns := a.resolveNamespace(tenantID)
		return a.executor.Execute(spanCtx, true, func(opCtx context.Context) error {
			_, getErr := a.dynClient.Resource(virtualServiceGVR).Namespace(ns).Get(opCtx, workloadID, metav1.GetOptions{})
			if getErr != nil {
				mappedErr, kind := mapK8sTrafficError(getErr)
				errKind = kind
				if k8serrors.IsNotFound(getErr) {
					return errors.NewConflictError("cloud service mesh virtualservice missing: no fallback")
				}
				return mappedErr
			}
			return nil
		})
	},
		attribute.String("integration.id", meshIntegrationID),
		attribute.String("mesh.system", "istio"),
		attribute.String("tenant.id", tenantID),
		attribute.String("workload.id", workloadID),
	)

	if err != nil {
		if errKind == "" {
			errKind = "unavailable"
		}
		observability.RecordIntegrationCall(meshIntegrationID, "check_mesh_health", "error", errKind, time.Since(startTime))
		return err
	}
	observability.RecordIntegrationCall(meshIntegrationID, "check_mesh_health", "success", "", time.Since(startTime))
	return nil
}

func (a *MeshTrafficAdapter) SetTrafficWeight(ctx context.Context, tenantID, workloadID string, weightPct int) error {
	startTime := time.Now()
	errKind := ""

	err := observability.WithClientSpan(ctx, "deployment_strategies.mesh.set_traffic_weight", func(spanCtx context.Context) error {
		if a.disabled.Load() {
			errKind = "disabled"
			return errors.NewDownstreamUnavailableError("mesh traffic adapter disabled by kill switch: fail-closed")
		}
		if weightPct < 0 || weightPct > 100 {
			errKind = "rejected"
			return errors.NewValidationError(fmt.Sprintf("invalid mesh weight %d: must be between 0 and 100", weightPct))
		}
		if !a.limiter.Allow() {
			errKind = "throttled"
			return errors.NewDownstreamRateLimitedError("mesh traffic k8s client rate limit exceeded")
		}
		ns := a.resolveNamespace(tenantID)
		observability.GetSSPMetrics().MeshTrafficWeightTarget.WithLabelValues(workloadID).Set(float64(weightPct))

		return a.executor.Execute(spanCtx, true, func(opCtx context.Context) error {
			resClient := a.dynClient.Resource(virtualServiceGVR).Namespace(ns)
			vsObj, getErr := resClient.Get(opCtx, workloadID, metav1.GetOptions{})
			if getErr != nil {
				mappedErr, kind := mapK8sTrafficError(getErr)
				errKind = kind
				return mappedErr
			}

			spec, ok := vsObj.Object["spec"].(map[string]interface{})
			if !ok {
				errKind = "rejected"
				return errors.NewValidationError("virtualservice spec invalid or missing")
			}
			httpRoutes, ok := spec["http"].([]interface{})
			if !ok || len(httpRoutes) == 0 {
				errKind = "rejected"
				return errors.NewValidationError("virtualservice spec.http routes missing")
			}
			firstRoute, ok := httpRoutes[0].(map[string]interface{})
			if !ok {
				errKind = "rejected"
				return errors.NewValidationError("virtualservice route entry malformed")
			}
			destinations, ok := firstRoute["route"].([]interface{})
			if !ok {
				errKind = "rejected"
				return errors.NewValidationError("virtualservice destination weights missing")
			}

			updatedDests, applyErr := applySubsetWeights(destinations, weightPct)
			if applyErr != nil {
				errKind = "rejected"
				return applyErr
			}
			firstRoute["route"] = updatedDests

			_, updErr := resClient.Update(opCtx, vsObj, metav1.UpdateOptions{FieldManager: meshFieldManager})
			if updErr != nil {
				mappedErr, kind := mapK8sTrafficError(updErr)
				errKind = kind
				return mappedErr
			}

			observability.GetSSPMetrics().MeshTrafficWeightActual.WithLabelValues(workloadID).Set(float64(weightPct))
			return nil
		})
	},
		attribute.String("integration.id", meshIntegrationID),
		attribute.String("mesh.system", "istio"),
		attribute.String("tenant.id", tenantID),
		attribute.String("workload.id", workloadID),
		attribute.Int("traffic.weight", weightPct),
	)

	if err != nil {
		if errKind == "" {
			errKind = "unavailable"
		}
		observability.RecordIntegrationCall(meshIntegrationID, "set_traffic_weight", "error", errKind, time.Since(startTime))
		return err
	}
	observability.RecordIntegrationCall(meshIntegrationID, "set_traffic_weight", "success", "", time.Since(startTime))
	return nil
}

func (a *MeshTrafficAdapter) GetTrafficWeight(ctx context.Context, tenantID, workloadID string) (int, error) {
	startTime := time.Now()
	errKind := ""
	var weight int

	err := observability.WithClientSpan(ctx, "deployment_strategies.mesh.get_traffic_weight", func(spanCtx context.Context) error {
		if a.disabled.Load() {
			errKind = "disabled"
			return errors.NewDownstreamUnavailableError("mesh traffic adapter disabled by kill switch: fail-closed")
		}
		if !a.limiter.Allow() {
			errKind = "throttled"
			return errors.NewDownstreamRateLimitedError("mesh traffic k8s client rate limit exceeded")
		}
		ns := a.resolveNamespace(tenantID)
		return a.executor.Execute(spanCtx, true, func(opCtx context.Context) error {
			vsObj, getErr := a.dynClient.Resource(virtualServiceGVR).Namespace(ns).Get(opCtx, workloadID, metav1.GetOptions{})
			if getErr != nil {
				mappedErr, kind := mapK8sTrafficError(getErr)
				errKind = kind
				return mappedErr
			}
			extracted, extractErr := extractCanaryWeight(vsObj.Object)
			if extractErr != nil {
				errKind = "rejected"
				return extractErr
			}
			weight = extracted
			return nil
		})
	},
		attribute.String("integration.id", meshIntegrationID),
		attribute.String("mesh.system", "istio"),
		attribute.String("tenant.id", tenantID),
		attribute.String("workload.id", workloadID),
	)

	if err != nil {
		if errKind == "" {
			errKind = "unavailable"
		}
		observability.RecordIntegrationCall(meshIntegrationID, "get_traffic_weight", "error", errKind, time.Since(startTime))
		return 0, err
	}
	observability.RecordIntegrationCall(meshIntegrationID, "get_traffic_weight", "success", "", time.Since(startTime))
	return weight, nil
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
		destSpec, ok := destMap["destination"].(map[string]interface{})
		if !ok {
			continue
		}
		subset, _ := destSpec["subset"].(string)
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
	spec, ok := obj["spec"].(map[string]interface{})
	if !ok {
		return 0, errors.NewValidationError("virtualservice spec invalid")
	}
	httpRoutes, ok := spec["http"].([]interface{})
	if !ok || len(httpRoutes) == 0 {
		return 0, errors.NewValidationError("virtualservice http routes missing")
	}
	firstRoute, ok := httpRoutes[0].(map[string]interface{})
	if !ok {
		return 0, errors.NewValidationError("virtualservice route entry malformed")
	}
	destinations, ok := firstRoute["route"].([]interface{})
	if !ok {
		return 0, errors.NewValidationError("virtualservice destination weights missing")
	}
	for _, rawDest := range destinations {
		destMap, ok := rawDest.(map[string]interface{})
		if !ok {
			continue
		}
		destSpec, ok := destMap["destination"].(map[string]interface{})
		if !ok {
			continue
		}
		if subset, _ := destSpec["subset"].(string); subset == "canary" {
			switch w := destMap["weight"].(type) {
			case int64:
				return int(w), nil
			case int:
				return w, nil
			case float64:
				return int(w), nil
			}
		}
	}
	return 0, errors.NewNotFoundError("canary subset weight not found in virtualservice")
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
