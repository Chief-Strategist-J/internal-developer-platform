/*
ALGORITHM & ARCHITECTURE BLUEPRINT: AUTOMATED ROLLBACK DEPLOY-RUN LINK SERVICE (V.3 role 06, OB v4.0)

1. Purpose:
   - Resolves deployRunId through the DeployHistoryPort bridge and derives rollback inputs from data.
2. Invariants:
   - Fails closed (503) when the bridge is absent; unknown or cross-tenant run ids are 422 (RB-13).
   - Zero inline comments below this header.
*/

package service

import (
	"context"
	"strings"

	"internal-developer-platform/src/features/automated-rollback/internal/contracts"
	"internal-developer-platform/src/infra/observability/instrument"
	sharederrors "internal-developer-platform/src/shared/errors"
)

func (s *AutomatedRollbackService) lookupRun(ctx context.Context, tenantID, rawID string) (contracts.DeployRunRef, error) {
	runID, err := validateInput(ctx, rawID, contracts.ValidateDeployRunID)
	if err != nil {
		return contracts.DeployRunRef{}, err
	}
	if s.deps.DeployHistory == nil {
		return contracts.DeployRunRef{}, instrument.Originate("unavailable", sharederrors.NewDownstreamUnavailableError(contracts.MsgDeployHistoryNotReady))
	}
	var run contracts.DeployRunRef
	var found bool
	err = portStep(ctx, "deploy_history.get_run", func(pctx context.Context) error {
		var gErr error
		run, found, gErr = s.deps.DeployHistory.GetRun(pctx, tenantID, runID)
		return gErr
	})
	if err != nil {
		return contracts.DeployRunRef{}, err
	}
	if !found {
		return contracts.DeployRunRef{}, instrument.Originate("rejected", sharederrors.NewRuleViolationError(string(contracts.RuleIDRB13), contracts.MsgDeployRunNotFound))
	}
	return run, nil
}

func (s *AutomatedRollbackService) previousRun(ctx context.Context, tenantID, runID string) (contracts.DeployRunRef, bool, error) {
	if s.deps.DeployHistory == nil {
		return contracts.DeployRunRef{}, false, instrument.Originate("unavailable", sharederrors.NewDownstreamUnavailableError(contracts.MsgDeployHistoryNotReady))
	}
	var run contracts.DeployRunRef
	var found bool
	err := portStep(ctx, "deploy_history.previous_good_run", func(pctx context.Context) error {
		var gErr error
		run, found, gErr = s.deps.DeployHistory.PreviousGoodRun(pctx, tenantID, runID)
		return gErr
	})
	return run, found, err
}

func (s *AutomatedRollbackService) resolveTrigger(ctx context.Context, in contracts.TriggerRollbackInput) (contracts.TriggerRollbackInput, error) {
	if strings.TrimSpace(in.DeployRunID) == "" {
		return in, nil
	}
	current, err := s.lookupRun(ctx, in.TenantID, in.DeployRunID)
	if err != nil {
		return in, err
	}
	previous, found, err := s.previousRun(ctx, in.TenantID, current.RunID)
	if err != nil {
		return in, err
	}
	if !found {
		return in, instrument.Originate("rejected", sharederrors.NewRuleViolationError(string(contracts.RuleIDRB15), contracts.MsgNoPreviousGoodRun))
	}
	in.DeployRunID = current.RunID
	var out contracts.TriggerRollbackInput
	err = wrapRoleStep(ctx, "rules", "apply_run_to_trigger", func(context.Context) error {
		var aErr error
		out, aErr = contracts.ApplyRunToTrigger(in, current, previous)
		return instrument.Originate("rejected", aErr)
	})
	return out, err
}

func (s *AutomatedRollbackService) resolvePreflight(ctx context.Context, in contracts.PreflightInput) (contracts.PreflightInput, error) {
	if strings.TrimSpace(in.DeployRunID) == "" {
		return in, nil
	}
	current, err := s.lookupRun(ctx, in.TenantID, in.DeployRunID)
	if err != nil {
		return in, err
	}
	in.DeployRunID = current.RunID
	var out contracts.PreflightInput
	err = wrapRoleStep(ctx, "rules", "apply_run_to_preflight", func(context.Context) error {
		var aErr error
		out, aErr = contracts.ApplyRunToPreflight(in, current)
		return instrument.Originate("rejected", aErr)
	})
	return out, err
}

func (s *AutomatedRollbackService) PreviewRollbackTarget(ctx context.Context, tenantID, rawRunID string) (contracts.RollbackTargetPreview, error) {
	var out contracts.RollbackTargetPreview
	err := wrapService(ctx, "preview_rollback_target", func(ctx context.Context) error {
		current, err := s.lookupRun(ctx, tenantID, rawRunID)
		if err != nil {
			return err
		}
		previous, found, err := s.previousRun(ctx, tenantID, current.RunID)
		if err != nil {
			return err
		}
		out = contracts.BuildTargetPreview(current, previous, found)
		return nil
	})
	return out, err
}
