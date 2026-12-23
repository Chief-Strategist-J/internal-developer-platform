/*
ALGORITHM & ARCHITECTURE BLUEPRINT: POLICY-AS-CODE TFP SERVICE (V.3 role 06, G-11)

 1. Role:
    - Evaluates active TFP policies against a Terraform plan and persists the evaluation ledger.
 2. Invariants:
    - Pure service layer: uses s.clock.Now() instead of time.Now().
    - Every function <= 30 non-blank lines; <= 5 parameters; zero inline comments below header.
*/
package service

import (
	"context"

	"github.com/google/uuid"

	"internal-developer-platform/src/features/policy-as-code/internal/contracts"
	"internal-developer-platform/src/features/policy-as-code/internal/domain/rules"
	"internal-developer-platform/src/features/policy-as-code/internal/infrastructure/ports"
	"internal-developer-platform/src/infra/observability"
	sharedErrors "internal-developer-platform/src/shared/errors"
)

func (s *PolicyAsCodeService) SetTerraformPlanPort(p ports.TerraformPlanPort) {
	s.tfpPlan = p
}

func (s *PolicyAsCodeService) SetTFPRepository(r ports.TFPCheckRepositoryPort) {
	s.tfpRepo = r
}

func (s *PolicyAsCodeService) CheckTerraformPlanPolicies(ctx context.Context, tenantID, planID string) (contracts.PolicyCheckResult, error) {
	return observability.RunTraced(ctx, "policy.service.check_terraform_plan", func(ctx context.Context) (contracts.PolicyCheckResult, error) {
		if err := rules.ValidateTFPPlanID(planID); err != nil {
			return contracts.PolicyCheckResult{}, err
		}
		plan, err := s.loadAndValidatePlanForPolicy(ctx, tenantID, planID)
		if err != nil {
			return contracts.PolicyCheckResult{}, err
		}
		policies, err := s.listActiveTFPPolicies(ctx, tenantID)
		if err != nil {
			return contracts.PolicyCheckResult{}, err
		}
		items, status := rules.EvaluateTFPPolicies(plan, policies)
		res := contracts.PolicyCheckResult{TenantID: tenantID, PlanID: planID, Status: status, EvaluatedAt: s.clock.Now().UTC(), Results: items}
		return s.persistTFPResult(ctx, res)
	})
}

func (s *PolicyAsCodeService) loadAndValidatePlanForPolicy(ctx context.Context, tenantID, planID string) (contracts.TerraformPlanInput, error) {
	if s.tfpPlan == nil {
		return contracts.TerraformPlanInput{}, sharedErrors.NewDownstreamUnavailableError("infrastructure-as-code plan bridge is unavailable")
	}
	plan, err := s.tfpPlan.GetTerraformPlan(ctx, tenantID, planID)
	if err != nil {
		return contracts.TerraformPlanInput{}, err
	}
	if plan.Superseded {
		return contracts.TerraformPlanInput{}, contracts.NewPlanSupersededError()
	}
	if plan.Expired {
		return contracts.TerraformPlanInput{}, contracts.NewPlanExpiredError()
	}
	return plan, nil
}

func (s *PolicyAsCodeService) listActiveTFPPolicies(ctx context.Context, tenantID string) ([]contracts.PolicyRecord, error) {
	if s.tfpRepo != nil {
		return s.tfpRepo.ListActiveTFPPolicies(ctx, tenantID)
	}
	if repo, ok := s.repo.(ports.TFPCheckRepositoryPort); ok {
		return repo.ListActiveTFPPolicies(ctx, tenantID)
	}
	return []contracts.PolicyRecord{}, nil
}

func (s *PolicyAsCodeService) persistTFPResult(ctx context.Context, res contracts.PolicyCheckResult) (contracts.PolicyCheckResult, error) {
	if s.tfpRepo != nil {
		return s.tfpRepo.SaveTFPCheckResult(ctx, uuid.NewString(), res)
	}
	if repo, ok := s.repo.(ports.TFPCheckRepositoryPort); ok {
		return repo.SaveTFPCheckResult(ctx, uuid.NewString(), res)
	}
	return res, nil
}
