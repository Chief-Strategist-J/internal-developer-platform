/*
ALGORITHM & ARCHITECTURE BLUEPRINT: AUTOSCALING MODULE (V.3 role 15, X-05)

1. Purpose:
   - Assembles the autoscaling feature (service, handler, router) and conforms to kernel.Module.
2. Invariants:
   - Pure construction: zero goroutines, tickers or connections (G-11).
   - No events or lifecycles are declared; the guardrails are an evaluation endpoint.
   - Zero inline comments below this header.
*/

package autoscaling

import (
	"context"
	"net/http"

	restv1 "internal-developer-platform/src/features/autoscaling/internal/api/rest/v1"
	"internal-developer-platform/src/features/autoscaling/internal/contracts"
	"internal-developer-platform/src/features/autoscaling/internal/service"
	"internal-developer-platform/src/infra/middleware"
	"internal-developer-platform/src/shared/kernel"
)

type ModuleDeps struct {
	RBACMiddleware        *middleware.RBACMiddleware
	IdempotencyMiddleware *middleware.IdempotencyMiddleware
}

type AutoscalingModule struct {
	svc    *service.AutoscalingService
	router *restv1.AutoscalingRouter
	routes []kernel.Route
}

func BuildModule(deps ModuleDeps) *AutoscalingModule {
	svc := service.NewAutoscalingService()
	handler := restv1.NewAutoscalingHandler(svc)
	router := restv1.NewAutoscalingRouter(handler, deps.RBACMiddleware, deps.IdempotencyMiddleware)
	return &AutoscalingModule{svc: svc, router: router, routes: router.KernelRoutes()}
}

func (m *AutoscalingModule) BridgeProvider() AutoscalingBridgeProvider {
	return &autoscalingBridgeProvider{svc: m.svc}
}

type autoscalingBridgeProvider struct {
	svc *service.AutoscalingService
}

func (p *autoscalingBridgeProvider) EvaluateWorkloadPlan(ctx context.Context, tenantID, namespace, workloadName string, replicas int32) (bool, int, error) {
	eval, err := p.svc.EvaluatePlan(ctx, defaultEvaluatePlanInput(tenantID, namespace, workloadName, replicas))
	return eval.Allowed, len(eval.Violations), err
}

func defaultEvaluatePlanInput(tenantID, namespace, workloadName string, replicas int32) contracts.EvaluatePlanInput {
	return contracts.EvaluatePlanInput{
		Plan: contracts.ScalingPlan{
			TenantID:          tenantID,
			Workload:          contracts.WorkloadRef{Namespace: namespace, Name: workloadName, Kind: "Deployment"},
			Environment:       contracts.EnvironmentNonProduction,
			Tier:              "standard",
			ReplicaWriters:    []contracts.ReplicaWriter{contracts.ReplicaWriterHPA},
			MinReplicas:       replicas,
			MaxReplicas:       replicas + 2,
			Zones:             1,
			SynchronousAPI:    true,
			HorizontalMetrics: []string{"cpu"},
			Requests:          contracts.ContainerRequests{CPUMilli: 250, MemoryBytes: 268435456},
			Vertical:          contracts.VerticalScaling{Mode: contracts.VPAModeOff},
		},
		Policy: contracts.TierPolicy{Tier: "standard", MinReplicasFloor: 1, MinZones: 1},
		Signal: contracts.SignalObservation{State: contracts.SignalStateAvailable, CurrentReplicas: replicas, ProposedReplicas: replicas},
		Cluster: contracts.ClusterState{
			Budget:     contracts.Budget{Currency: "USD", ProjectedMaxSpendMinor: 10000, TenantBudgetMinor: 100000},
			Disruption: contracts.DisruptionPolicy{AllowedDisruptions: 1},
			IP:         contracts.IPPlan{NodePoolMaxNodes: 10, PodsPerNodeRange: 30, PodRangeSize: 256},
		},
	}
}

func (m *AutoscalingModule) Name() string {
	return "autoscaling"
}

func (m *AutoscalingModule) Routes() []kernel.Route {
	return m.routes
}

func (m *AutoscalingModule) RegisterRoutes(mux *http.ServeMux) {
	if m.router != nil {
		m.router.RegisterRoutes(mux)
	}
}

func (m *AutoscalingModule) EventHandlers() []kernel.EventHandler {
	return nil
}

func (m *AutoscalingModule) Lifecycles() []kernel.Lifecycle {
	return nil
}

func (m *AutoscalingModule) Provides() []string {
	return nil
}
