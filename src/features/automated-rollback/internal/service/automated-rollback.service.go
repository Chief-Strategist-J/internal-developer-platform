/*
ALGORITHM & ARCHITECTURE BLUEPRINT: AUTOMATED ROLLBACK APPLICATION SERVICE (V.3 role 06, OB v4.0)

1. Purpose:
   - Orchestrates Automated Rollback tiers with OB v4.0 layer spans (service -> schema -> rules -> machine -> workflow -> ports)
     and Three-Step Failure Invariant error recording without polluting pure domain files.
2. Invariants:
   - Rules, machine, and workflow remain pure; wrappers emit D2/D3 spans, events, and snapshots.
   - Zero inline comments below this header.
*/

package service

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"time"

	"github.com/google/uuid"
	"go.opentelemetry.io/otel/attribute"

	"internal-developer-platform/src/features/automated-rollback/internal/contracts"
	"internal-developer-platform/src/features/automated-rollback/internal/domain/machines"
	"internal-developer-platform/src/features/automated-rollback/internal/domain/rules"
	"internal-developer-platform/src/features/automated-rollback/internal/domain/workflows"
	"internal-developer-platform/src/features/automated-rollback/internal/infrastructure/ports"
	"internal-developer-platform/src/infra/observability"
	"internal-developer-platform/src/infra/observability/instrument"
	sharederrors "internal-developer-platform/src/shared/errors"
)

type ServiceDeps struct {
	Repo      ports.RepositoryPort
	Rollout   ports.RolloutPort
	GitOps    ports.GitOpsPort
	GitRevert ports.GitRevertPort
	Signals   ports.SignalsPort
	Policy    contracts.RollbackPolicyConfig
	NowFunc   func() time.Time
	IDFunc    func() string
	Wait      func(ctx context.Context, d time.Duration) error
}

type AutomatedRollbackService struct {
	deps      ServiceDeps
	policyErr error
}

func waitContext(ctx context.Context, d time.Duration) error {
	timer := time.NewTimer(d)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return instrument.FromExternal(ctx.Err())
	case <-timer.C:
		return nil
	}
}

func NewAutomatedRollbackService(deps ServiceDeps) *AutomatedRollbackService {
	if deps.NowFunc == nil {
		deps.NowFunc = func() time.Time { return time.Now().UTC() }
	}
	if deps.IDFunc == nil {
		deps.IDFunc = uuid.NewString
	}
	if deps.Wait == nil {
		deps.Wait = waitContext
	}
	return &AutomatedRollbackService{deps: deps, policyErr: deps.Policy.Validate()}
}

func generatePublicID() string {
	buf := make([]byte, 13)
	_, _ = rand.Read(buf)
	return "rbevt_" + hex.EncodeToString(buf)
}

func wrapService(ctx context.Context, op string, fn func(context.Context) error) error {
	return instrument.WrapRole(ctx, instrument.RoleSpanSpec{
		Feature: "automated-rollback", Role: "service", Op: op, MinDepth: instrument.D1,
	}, fn)
}

func wrapRoleStep(ctx context.Context, role, op string, fn func(context.Context) error) error {
	return instrument.WrapRole(ctx, instrument.RoleSpanSpec{
		Feature: "automated-rollback", Role: role, Op: op, MinDepth: instrument.D2,
	}, fn)
}

func (s *AutomatedRollbackService) EvaluatePreflight(ctx context.Context, in contracts.PreflightInput) (contracts.PreflightDecision, error) {
	var decision contracts.PreflightDecision
	err := wrapService(ctx, "evaluate_preflight", func(ctx context.Context) error {
		var clean contracts.PreflightInput
		if err := wrapRoleStep(ctx, "schema", "from_api", func(sctx context.Context) error {
			var vErr error
			clean, vErr = contracts.ValidatePreflightInput(in)
			instrument.AddEvent(sctx, "validation.result", attribute.Bool("valid", vErr == nil))
			return vErr
		}); err != nil {
			return err
		}
		freeze, rErr := s.deps.Repo.GetServiceFreeze(ctx, clean.TenantID, clean.ServiceName)
		if rErr != nil {
			return rErr
		}
		return wrapRoleStep(ctx, "rules", "evaluate_preflight", func(rctx context.Context) error {
			decision = rules.EvaluatePreflight(clean, freeze, s.deps.Policy)
			instrument.AddEvent(rctx, "rule.decision", attribute.Bool("allowed", decision.Allowed), attribute.String("path", string(decision.Path)))
			instrument.Snapshot(rctx, "rules", instrument.SnapshotField{Key: "service", Value: clean.ServiceName, Class: instrument.DataClassInternal})
			return nil
		})
	})
	return decision, err
}

func (s *AutomatedRollbackService) CheckFreezeGate(ctx context.Context, in contracts.PreflightInput) (contracts.PreflightDecision, error) {
	var decision contracts.PreflightDecision
	err := wrapService(ctx, "check_freeze_gate", func(ctx context.Context) error {
		var clean contracts.PreflightInput
		if err := wrapRoleStep(ctx, "schema", "from_api", func(sctx context.Context) error {
			var vErr error
			clean, vErr = contracts.ValidatePreflightInput(in)
			instrument.AddEvent(sctx, "validation.result", attribute.Bool("valid", vErr == nil))
			return vErr
		}); err != nil {
			return err
		}
		freeze, rErr := s.deps.Repo.GetServiceFreeze(ctx, clean.TenantID, clean.ServiceName)
		if rErr != nil {
			return rErr
		}
		return wrapRoleStep(ctx, "rules", "evaluate_freeze_gate", func(rctx context.Context) error {
			decision = rules.EvaluateFreezeGate(clean.TargetSHA, freeze)
			instrument.AddEvent(rctx, "rule.decision", attribute.Bool("allowed", decision.Allowed), attribute.String("path", string(decision.Path)))
			return nil
		})
	})
	return decision, err
}

func (s *AutomatedRollbackService) EvaluateInconclusivePause(ctx context.Context, pausedAt time.Time) (contracts.SignalDecision, error) {
	var decision contracts.SignalDecision
	err := wrapService(ctx, "evaluate_inconclusive_pause", func(ctx context.Context) error {
		if s.policyErr != nil {
			return s.policyErr
		}
		return wrapRoleStep(ctx, "rules", "evaluate_inconclusive_timeout", func(rctx context.Context) error {
			decision = rules.EvaluateInconclusiveTimeout(pausedAt, s.deps.NowFunc(), s.deps.Policy)
			instrument.AddEvent(rctx, "rule.decision", attribute.Bool("abort", decision.ShouldAbort), attribute.String("rule.id", string(decision.RuleID)))
			return nil
		})
	})
	return decision, err
}

func (s *AutomatedRollbackService) EvaluateSignals(ctx context.Context, in contracts.SignalInput) (contracts.SignalDecision, error) {
	var decision contracts.SignalDecision
	err := wrapService(ctx, "evaluate_signals", func(ctx context.Context) error {
		if s.policyErr != nil {
			return s.policyErr
		}
		var clean contracts.SignalInput
		if err := wrapRoleStep(ctx, "schema", "from_api", func(sctx context.Context) error {
			var vErr error
			clean, vErr = contracts.ValidateSignalInput(in)
			instrument.AddEvent(sctx, "validation.result", attribute.Bool("valid", vErr == nil))
			return vErr
		}); err != nil {
			return err
		}
		return wrapRoleStep(ctx, "rules", "evaluate_signals", func(rctx context.Context) error {
			decision = rules.EvaluateSignals(clean, s.deps.Policy)
			instrument.AddEvent(rctx, "rule.decision", attribute.String("verdict", string(decision.Verdict)), attribute.String("rule.id", string(decision.RuleID)))
			return nil
		})
	})
	return decision, err
}

func (s *AutomatedRollbackService) TriggerRollback(ctx context.Context, in contracts.TriggerRollbackInput) (contracts.RollbackEvent, error) {
	var out contracts.RollbackEvent
	err := wrapService(ctx, "trigger_rollback", func(ctx context.Context) error {
		if s.policyErr != nil {
			return s.policyErr
		}
		var clean contracts.TriggerRollbackInput
		if err := wrapRoleStep(ctx, "schema", "from_api", func(sctx context.Context) error {
			var vErr error
			clean, vErr = contracts.ValidateTriggerRollbackInput(in)
			instrument.AddEvent(sctx, "validation.result", attribute.Bool("valid", vErr == nil))
			return vErr
		}); err != nil {
			return err
		}
		fastTrack, rErr := s.checkPostPromotionRule(ctx, clean)
		if rErr != nil {
			return rErr
		}
		ev, execErr := s.executeRollbackPipeline(ctx, clean, fastTrack)
		if execErr != nil {
			return execErr
		}
		out = ev
		return nil
	})
	return out, err
}

func (s *AutomatedRollbackService) checkPostPromotionRule(ctx context.Context, clean contracts.TriggerRollbackInput) (bool, error) {
	var fastTrack bool
	err := wrapRoleStep(ctx, "rules", "post_promotion", func(rctx context.Context) error {
		ok, ft, msg := rules.CanRollbackPostPromotion(clean, s.deps.Policy)
		fastTrack = ft
		instrument.AddEvent(rctx, "rule.decision", attribute.Bool("allowed", ok), attribute.Bool("fast_track", ft))
		if !ok {
			instrument.Log(rctx, observability.LogLevelWarn, "post-promotion rollback denied by RB-02", observability.String("service", clean.ServiceName))
			return sharederrors.NewRuleViolationError(string(contracts.RuleIDRB02), msg)
		}
		return nil
	})
	return fastTrack, err
}

func (s *AutomatedRollbackService) executeRollbackPipeline(ctx context.Context, clean contracts.TriggerRollbackInput, fastTrack bool) (contracts.RollbackEvent, error) {
	steps := workflows.BuildExecutionSteps(clean.Mode, clean.QuarantinePod)
	var qPod string
	for _, st := range steps {
		if err := s.runWorkflowStep(ctx, st, clean, &qPod); err != nil {
			return contracts.RollbackEvent{}, err
		}
	}
	prURL, err := s.deps.GitRevert.OpenSignedRevertPR(ctx, clean)
	if err != nil {
		return contracts.RollbackEvent{}, err
	}
	now := s.deps.NowFunc()
	ev := buildRollbackRecord(s.deps.IDFunc(), clean, fastTrack, [2]string{qPod, prURL}, now)
	return s.persistRollbackAndFreeze(ctx, ev, clean, now)
}

func (s *AutomatedRollbackService) runWorkflowStep(ctx context.Context, st workflows.AbortStep, clean contracts.TriggerRollbackInput, qPod *string) error {
	return wrapRoleStep(ctx, "workflow", string(st.Name), func(wctx context.Context) error {
		instrument.AddEvent(wctx, "workflow.step", attribute.String("step", string(st.Name)), attribute.String("rule.id", string(st.RuleID)))
		switch st.Name {
		case contracts.StepSetCanaryWeightZero:
			return s.deps.Rollout.SetCanaryWeightZero(wctx, clean.TenantID, clean.ServiceName, clean.RolloutID)
		case contracts.StepVerifyCanaryRPSZero:
			return s.checkCanaryDrained(wctx, clean)
		case contracts.StepVerifyStableCapacity:
			return s.deps.Rollout.VerifyStableCapacity(wctx, clean.TenantID, clean.ServiceName, clean.RolloutID)
		case contracts.StepIsolateQuarantinePod:
			pod, err := s.deps.Rollout.IsolateQuarantinedPod(wctx, clean.TenantID, clean.ServiceName, clean.RolloutID)
			*qPod = pod
			return err
		case contracts.StepScaleDownCanary:
			return s.deps.Rollout.ScaleDownCanary(wctx, clean.TenantID, clean.ServiceName, clean.RolloutID)
		default:
			return nil
		}
	})
}

func (s *AutomatedRollbackService) checkCanaryDrained(ctx context.Context, clean contracts.TriggerRollbackInput) error {
	if err := s.deps.Wait(ctx, s.deps.Policy.DrainDuration); err != nil {
		return err
	}
	drained, err := s.deps.Signals.VerifyCanaryRPSZero(ctx, clean.TenantID, clean.ServiceName, clean.RolloutID)
	if err != nil {
		return err
	}
	if !drained {
		instrument.Log(ctx, observability.LogLevelWarn, "canary traffic drain incomplete", observability.String("service", clean.ServiceName))
		return sharederrors.NewConflictError("RB-01: canary request rate is not zero; scale-down blocked")
	}
	return nil
}

func buildRollbackRecord(id string, clean contracts.TriggerRollbackInput, fastTrack bool, artifacts [2]string, now time.Time) contracts.RollbackEvent {
	pubID := generatePublicID()
	qPod, prURL := artifacts[0], artifacts[1]
	status := contracts.RollbackStatusRevertPROpened
	if prURL == "" {
		status = contracts.RollbackStatusAborted
	}
	return contracts.RollbackEvent{
		ID: id, PublicID: pubID, TenantID: clean.TenantID, ServiceName: clean.ServiceName,
		RolloutID: clean.RolloutID, AbortedSHA: clean.AbortedSHA, TargetSHA: clean.TargetSHA,
		Mode: clean.Mode, Status: status, Reason: clean.Reason, RevertPRURL: prURL,
		QuarantinedPod: qPod, ForensicBundleRef: fmt.Sprintf("forensics://%s/%s", clean.TenantID, pubID),
		FastTracked: fastTrack, CorrelationID: clean.CorrelationID, Version: 1, CreatedAt: now, UpdatedAt: now,
	}
}

func (s *AutomatedRollbackService) persistRollbackAndFreeze(ctx context.Context, ev contracts.RollbackEvent, clean contracts.TriggerRollbackInput, now time.Time) (contracts.RollbackEvent, error) {
	existing, err := s.deps.Repo.GetServiceFreeze(ctx, clean.TenantID, clean.ServiceName)
	if err != nil {
		return contracts.RollbackEvent{}, err
	}
	var freeze contracts.ServiceFreeze
	_ = wrapRoleStep(ctx, "rules", "apply_freeze_breaker", func(rctx context.Context) error {
		freeze = rules.ApplyRollbackToFreeze(existing, [2]string{s.deps.IDFunc(), clean.CorrelationID}, clean, now, s.deps.Policy)
		instrument.AddEvent(rctx, "rule.decision", attribute.String("breaker", string(freeze.BreakerState)), attribute.Int("window_count", freeze.RollbackCountInWindow))
		return nil
	})
	if err := s.deps.Repo.SaveRollbackAndFreeze(ctx, ev, freeze, "automated_rollback.initiated"); err != nil {
		return contracts.RollbackEvent{}, err
	}
	return ev, nil
}

func (s *AutomatedRollbackService) GetRollback(ctx context.Context, tenantID, publicID string) (*contracts.RollbackEvent, error) {
	var out *contracts.RollbackEvent
	err := wrapService(ctx, "get_rollback", func(ctx context.Context) error {
		var cleanID string
		if err := wrapRoleStep(ctx, "schema", "from_api", func(sctx context.Context) error {
			var vErr error
			cleanID, vErr = contracts.ValidatePublicID(publicID)
			instrument.AddEvent(sctx, "validation.result", attribute.Bool("valid", vErr == nil))
			return vErr
		}); err != nil {
			return err
		}
		ev, rErr := s.deps.Repo.GetRollbackByPublicID(ctx, tenantID, cleanID)
		out = ev
		return rErr
	})
	return out, err
}

func (s *AutomatedRollbackService) ListRollbacks(ctx context.Context, tenantID string) ([]contracts.RollbackEvent, error) {
	var out []contracts.RollbackEvent
	err := wrapService(ctx, "list_rollbacks", func(ctx context.Context) error {
		items, rErr := s.deps.Repo.ListRollbacks(ctx, tenantID)
		out = items
		return rErr
	})
	return out, err
}

func (s *AutomatedRollbackService) ReconcileGit(ctx context.Context, in contracts.ReconcileGitInput) (contracts.RollbackEvent, error) {
	var out contracts.RollbackEvent
	err := wrapService(ctx, "reconcile_git", func(ctx context.Context) error {
		if s.policyErr != nil {
			return s.policyErr
		}
		var clean contracts.ReconcileGitInput
		if err := wrapRoleStep(ctx, "schema", "from_api", func(sctx context.Context) error {
			var vErr error
			clean, vErr = contracts.ValidateReconcileGitInput(in)
			instrument.AddEvent(sctx, "validation.result", attribute.Bool("valid", vErr == nil))
			return vErr
		}); err != nil {
			return err
		}
		ev, gErr := s.deps.Repo.GetRollbackByPublicID(ctx, clean.TenantID, clean.PublicID)
		if gErr != nil {
			return gErr
		}
		synced, syncErr := s.deps.GitOps.VerifyRevisionSynced(ctx, clean.TenantID, ev.ServiceName, clean.ArgoCDSyncedSHA)
		if syncErr != nil {
			return syncErr
		}
		return s.applyReconciliation(ctx, ev, clean, synced, &out)
	})
	return out, err
}

func (s *AutomatedRollbackService) applyReconciliation(ctx context.Context, ev *contracts.RollbackEvent, clean contracts.ReconcileGitInput, synced bool, out *contracts.RollbackEvent) error {
	target := contracts.RollbackStatusRevertPROpened
	if clean.RolloutHealthy && synced && clean.MergedSHA == clean.ArgoCDSyncedSHA {
		target = contracts.RollbackStatusRolledBack
	}
	if err := wrapRoleStep(ctx, "machine", "transition", func(mctx context.Context) error {
		instrument.Snapshot(mctx, "machine", instrument.SnapshotField{Key: "from", Value: ev.Status, Class: instrument.DataClassInternal})
		nextStatus, mErr := machines.Transition(ev.Status, target)
		instrument.AddEvent(mctx, "state.transition", attribute.String("from", string(ev.Status)), attribute.String("to", string(target)))
		if mErr != nil {
			return mErr
		}
		ev.Status = nextStatus
		return nil
	}); err != nil {
		return err
	}
	ev.RevertPRURL, ev.ArgoCDSyncedSHA, ev.UpdatedAt = clean.RevertPRURL, clean.ArgoCDSyncedSHA, s.deps.NowFunc()
	if err := s.deps.Repo.UpdateRollbackStatus(ctx, *ev, "automated_rollback.git_reconciled"); err != nil {
		return err
	}
	ev.Version++
	*out = *ev
	return nil
}

func (s *AutomatedRollbackService) ResetBreaker(ctx context.Context, in contracts.ResetBreakerInput) (contracts.ServiceFreeze, error) {
	var out contracts.ServiceFreeze
	err := wrapService(ctx, "reset_breaker", func(ctx context.Context) error {
		var clean contracts.ResetBreakerInput
		if err := wrapRoleStep(ctx, "schema", "from_api", func(sctx context.Context) error {
			var vErr error
			clean, vErr = contracts.ValidateResetBreakerInput(in)
			instrument.AddEvent(sctx, "validation.result", attribute.Bool("valid", vErr == nil))
			return vErr
		}); err != nil {
			return err
		}
		freeze, gErr := s.deps.Repo.GetServiceFreeze(ctx, clean.TenantID, clean.ServiceName)
		if gErr != nil {
			return gErr
		}
		if freeze == nil {
			return sharederrors.NewNotFoundError("service freeze record not found")
		}
		return s.commitBreakerReset(ctx, freeze, clean, &out)
	})
	return out, err
}

func (s *AutomatedRollbackService) commitBreakerReset(ctx context.Context, freeze *contracts.ServiceFreeze, clean contracts.ResetBreakerInput, out *contracts.ServiceFreeze) error {
	_ = wrapRoleStep(ctx, "machine", "breaker_reset", func(mctx context.Context) error {
		instrument.Snapshot(mctx, "machine", instrument.SnapshotField{Key: "from_breaker", Value: freeze.BreakerState, Class: instrument.DataClassInternal})
		instrument.AddEvent(mctx, "state.transition", attribute.String("from", string(freeze.BreakerState)), attribute.String("to", string(contracts.BreakerClosed)))
		return nil
	})
	freeze.BreakerState = contracts.BreakerClosed
	freeze.FrozenUntilNewSHA = false
	freeze.RollbackCountInWindow = 0
	freeze.LastResetBy = clean.ApprovedBy
	freeze.LastResetReason = clean.RootCause
	freeze.UpdatedAt = s.deps.NowFunc()
	if err := s.deps.Repo.ResetServiceBreaker(ctx, *freeze, "automated_rollback.breaker_reset"); err != nil {
		return err
	}
	freeze.Version++
	*out = *freeze
	return nil
}
