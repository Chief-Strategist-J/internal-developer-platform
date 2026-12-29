/*
ALGORITHM & ARCHITECTURE BLUEPRINT: POLICY AS CODE MODULE (V.3 role 15, X-05)

 1. Role:
    - Assembles Postgres policy repository, PolicyAsCodeService, bridge adapter, REST handler, and router.
 2. Invariants:
    - Zero goroutines or tickers in constructors (G-11); never exports internal Service (X-05).
    - Zero comments below this header.
*/
package policyascode

import (
	"context"
	"database/sql"
	"net/http"

	restv1 "internal-developer-platform/src/features/policy-as-code/internal/api/rest/v1"
	"internal-developer-platform/src/features/policy-as-code/internal/contracts"
	"internal-developer-platform/src/features/policy-as-code/internal/domain/workflows"
	"internal-developer-platform/src/features/policy-as-code/internal/infrastructure/adapters"
	"internal-developer-platform/src/features/policy-as-code/internal/infrastructure/ports"
	"internal-developer-platform/src/features/policy-as-code/internal/infrastructure/queries"
	"internal-developer-platform/src/features/policy-as-code/internal/service"
	"internal-developer-platform/src/infra/messaging"
	"internal-developer-platform/src/infra/middleware"
	"internal-developer-platform/src/shared/kernel"
)

type ModuleDeps struct {
	Broker                *messaging.Publisher
	DB                    *sql.DB
	TerraformPlans        TerraformPlanLookupBridge
	RBACMiddleware        *middleware.RBACMiddleware
	IdempotencyMiddleware *middleware.IdempotencyMiddleware
}

type policyBridgeAdapter struct {
	svc *service.PolicyAsCodeService
}

func (a *policyBridgeAdapter) GetActiveExceptionForWorkload(ctx context.Context, tenantID string, namespace string, workloadName string) (*ActiveWorkloadException, error) {
	exc, err := a.svc.GetActiveExceptionForWorkload(ctx, tenantID, namespace, workloadName)
	if err != nil || exc == nil {
		return nil, err
	}
	return &ActiveWorkloadException{
		PublicID:   exc.PublicID,
		ApproverID: exc.ApproverID,
	}, nil
}

func (a *policyBridgeAdapter) EvaluateWorkloadAdmission(ctx context.Context, in WorkloadAdmissionInput) (WorkloadAdmission, error) {
	verdict, err := a.svc.EvaluateAdmission(ctx, workflows.AdmissionEvaluationInput{
		TenantID: in.TenantID, Namespace: in.Namespace, WorkloadID: in.WorkloadName, ResourceJSON: in.ResourceJSON,
	})
	if err != nil {
		return WorkloadAdmission{}, err
	}
	return WorkloadAdmission{
		Allowed: verdict.Allowed, DenialReason: verdict.DenialReason, ExceptionApplied: len(verdict.AppliedExceptions) > 0,
	}, nil
}

type PolicyAsCodeModule struct {
	svc     *service.PolicyAsCodeService
	bridge  PolicyBridgeProvider
	handler *restv1.PolicyAsCodeHandler
	router  *restv1.PolicyAsCodeRouter

	lifecycles []kernel.Lifecycle
}

func BuildModule(deps ModuleDeps) *PolicyAsCodeModule {
	repo := adapters.NewPostgresPolicyRepositoryAdapter(deps.DB)
	svc := service.NewPolicyAsCodeService(repo)
	if deps.TerraformPlans != nil {
		svc.SetTerraformPlanPort(&tfpPlanBridgeAdapter{b: deps.TerraformPlans})
	}
	handler := restv1.NewPolicyAsCodeHandler(svc)
	router := restv1.NewPolicyAsCodeRouterWithIdempotency(handler, deps.RBACMiddleware, deps.IdempotencyMiddleware)
	return &PolicyAsCodeModule{
		svc:     svc,
		bridge:  &policyBridgeAdapter{svc: svc},
		handler: handler,
		router:  router,

		lifecycles: relayLifecycles(deps.DB, deps.Broker),
	}
}

func (m *PolicyAsCodeModule) SetTerraformPlanBridge(b TerraformPlanLookupBridge) {
	if b == nil {
		return
	}
	m.svc.SetTerraformPlanPort(&tfpPlanBridgeAdapter{b: b})
}

func (m *PolicyAsCodeModule) TFPCheckBridge() TFPPolicyCheckBridgeProvider {
	return &tfpCheckProvider{svc: m.svc}
}

type tfpPlanBridgeAdapter struct{ b TerraformPlanLookupBridge }

func (t *tfpPlanBridgeAdapter) GetTerraformPlan(ctx context.Context, tenantID, planID string) (contracts.TerraformPlanInput, error) {
	in, err := t.b.GetTerraformPlan(ctx, tenantID, planID)
	if err != nil {
		return contracts.TerraformPlanInput{}, err
	}
	out := contracts.TerraformPlanInput{
		PlanID: in.PlanID, WorkspaceID: in.WorkspaceID, TenantID: in.TenantID,
		Environment: in.Environment, Expired: in.Expired, Superseded: in.Superseded,
		Resources: make([]contracts.TerraformPlanResourceInput, 0, len(in.Resources)),
	}
	for _, r := range in.Resources {
		out.Resources = append(out.Resources, contracts.TerraformPlanResourceInput{
			Address: r.Address, ResourceType: r.ResourceType, Action: r.Action, Attributes: r.Attributes,
		})
	}
	return out, nil
}

type tfpCheckProvider struct{ svc *service.PolicyAsCodeService }

func (p *tfpCheckProvider) CheckPlanPolicies(ctx context.Context, tenantID, planID string) (TFPEvaluationResult, error) {
	res, err := p.svc.CheckTerraformPlanPolicies(ctx, tenantID, planID)
	if err != nil {
		return TFPEvaluationResult{}, err
	}
	out := TFPEvaluationResult{Status: res.Status, Results: make([]TFPEvaluationOutcomeItem, 0, len(res.Results))}
	for _, r := range res.Results {
		out.Results = append(out.Results, TFPEvaluationOutcomeItem{
			PolicyID: r.PolicyID, PolicyName: r.PolicyName, Severity: r.Severity,
			LifecycleState: r.LifecycleState, Outcome: r.Outcome, Blocking: r.Blocking,
			ResourceAddress: r.ResourceAddress, Message: r.Message,
		})
	}
	return out, nil
}

type portCheckAlias = ports.TerraformPlanPort

func (m *PolicyAsCodeModule) Name() string                         { return "policy-as-code" }
func (m *PolicyAsCodeModule) EventHandlers() []kernel.EventHandler { return nil }
func (m *PolicyAsCodeModule) Lifecycles() []kernel.Lifecycle       { return m.lifecycles }
func (m *PolicyAsCodeModule) Provides() []string                   { return nil }
func (m *PolicyAsCodeModule) BridgeProvider() PolicyBridgeProvider { return m.bridge }

func (m *PolicyAsCodeModule) RegisterRoutes(mux *http.ServeMux) {
	if m.router != nil {
		m.router.RegisterRoutes(mux)
	}
}

func relayLifecycles(pool *sql.DB, broker *messaging.Publisher) []kernel.Lifecycle {
	if pool == nil || broker == nil {
		return nil
	}
	return []kernel.Lifecycle{messaging.NewOutboxRelay(pool, broker, messaging.Outbox{
		Source: "policy-as-code", ReadScope: queries.RelayReadScope, Select: queries.RelaySelect,
		ResetScope: queries.RelayResetScope, TenantScope: queries.RelayTenantScope, Mark: queries.RelayMark, Fail: queries.RelayFail,
	})}
}
