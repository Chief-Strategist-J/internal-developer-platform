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
	"errors"
	"fmt"
	"strings"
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
	Repo                ports.RepositoryPort
	Rollout             ports.RolloutPort
	GitOps              ports.GitOpsPort
	GitRevert           ports.GitRevertPort
	Signals             ports.SignalsPort
	ForensicPods        ports.ForensicPodPort
	ForensicTelemetry   ports.ForensicTelemetryPort
	ForensicStore       ports.ForensicStorePort
	Peers               ports.PeerSignalsPort
	Flags               ports.FeatureFlagPort
	Probe               ports.ProbePort
	Notifier            ports.NotifierPort
	DeployHistory       ports.DeployHistoryPort
	Policy              contracts.RollbackPolicyConfig
	Settings            ports.SettingsRepositoryPort
	SettingsBounds      contracts.SettingsBounds
	Outbox              ports.OutboxPort
	Publisher           ports.EventPublisherPort
	OutboxMaxAttempts   int
	FalsePositiveWindow time.Duration
	NowFunc             func() time.Time
	IDFunc              func() string
	Wait                func(ctx context.Context, d time.Duration) error
	Spawn               func(ctx context.Context, run func(context.Context))
}

type AutomatedRollbackService struct {
	deps      ServiceDeps
	policyErr error
}

func waitContext(ctx context.Context, d time.Duration) error {
	if err := contracts.WaitContext(ctx, d); err != nil {
		return instrument.FromExternal(err)
	}
	return nil
}

func NewAutomatedRollbackService(deps ServiceDeps) *AutomatedRollbackService {
	if deps.NowFunc == nil {
		deps.NowFunc = contracts.DefaultClock().Now
	}
	if deps.IDFunc == nil {
		deps.IDFunc = uuid.NewString
	}
	if deps.Wait == nil {
		deps.Wait = waitContext
	}
	if deps.Spawn == nil {
		deps.Spawn = instrument.Launch
	}
	if deps.Settings == nil {
		deps.Settings, _ = deps.Repo.(ports.SettingsRepositoryPort)
	}
	if deps.Outbox == nil {
		deps.Outbox, _ = deps.Repo.(ports.OutboxPort)
	}
	return &AutomatedRollbackService{deps: deps, policyErr: policyError(deps.Policy)}
}

func policyError(p contracts.RollbackPolicyConfig) error {
	if err := p.Validate(); err != nil {
		return instrument.Originate("internal", err)
	}
	if p.SLOTarget > 0 {
		return instrument.Originate("internal", p.ValidateSLO())
	}
	return nil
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

func portStep(ctx context.Context, op string, fn func(context.Context) error) error {
	return wrapRoleStep(ctx, "port", op, fn)
}

func recovered(ctx context.Context, err error, kind string) {
	attrs := []attribute.KeyValue{attribute.String(contracts.AttrRecoveryKind, kind)}
	var origin interface {
		error
		OriginSpanID() string
	}
	if errors.As(err, &origin) {
		attrs = append(attrs, attribute.String(contracts.AttrOriginSpanID, origin.OriginSpanID()))
	}
	instrument.AddEvent(ctx, contracts.EventErrorRecovered, attrs...)
}

func validateInput[T any](ctx context.Context, in T, validate func(T) (T, error)) (T, error) {
	var clean T
	err := wrapRoleStep(ctx, "schema", "from_api", func(sctx context.Context) error {
		var vErr error
		clean, vErr = validate(in)
		instrument.AddEvent(sctx, "validation.result", attribute.Bool("valid", vErr == nil))
		return instrument.Originate("validation", vErr)
	})
	return clean, err
}

func (s *AutomatedRollbackService) triggerGuards(ctx context.Context, clean contracts.TriggerRollbackInput) (bool, error) {
	fastTrack, err := s.checkPostPromotionRule(ctx, clean)
	if err != nil {
		return false, err
	}
	return fastTrack, s.rejectActiveRollout(ctx, clean)
}

func (s *AutomatedRollbackService) EvaluatePreflight(ctx context.Context, in contracts.PreflightInput) (contracts.PreflightDecision, error) {
	var decision contracts.PreflightDecision
	err := wrapService(ctx, "evaluate_preflight", func(ctx context.Context) error {
		derived, dErr := s.resolvePreflight(ctx, in)
		if dErr != nil {
			return dErr
		}
		clean, err := validateInput(ctx, derived, contracts.ValidatePreflightInput)
		if err != nil {
			return err
		}
		ctx, pErr := s.policyFor(ctx, clean.TenantID)
		if pErr != nil {
			return pErr
		}
		freeze, rErr := s.deps.Repo.GetServiceFreeze(ctx, clean.TenantID, clean.ServiceName)
		if rErr != nil {
			return rErr
		}
		return s.preflightRulesStep(ctx, clean, freeze, &decision)
	})
	return decision, err
}

func (s *AutomatedRollbackService) preflightRulesStep(ctx context.Context, clean contracts.PreflightInput, freeze *contracts.ServiceFreeze, decision *contracts.PreflightDecision) error {
	return wrapRoleStep(ctx, "rules", "evaluate_preflight", func(rctx context.Context) error {
		*decision = rules.EvaluatePreflight(clean, freeze, s.pol(ctx))
		if fErr := s.applyFirstDeployGate(ctx, decision, clean); fErr != nil {
			return fErr
		}
		instrument.AddEvent(rctx, "rule.decision", attribute.Bool("allowed", decision.Allowed), attribute.String("path", string(decision.Path)))
		instrument.Snapshot(rctx, "rules", instrument.SnapshotField{Key: "service", Value: clean.ServiceName, Class: instrument.DataClassInternal})
		return nil
	})
}

func (s *AutomatedRollbackService) applyFirstDeployGate(ctx context.Context, decision *contracts.PreflightDecision, clean contracts.PreflightInput) error {
	if !clean.FirstDeploy {
		return nil
	}
	policy := s.pol(ctx)
	if err := policy.ValidateFirstDeploy(); err != nil {
		return instrument.Originate("internal", err)
	}
	clean.ApprovedByRole = approverRoleFromPrincipal(clean.PrincipalRoles, policy.FirstDeployRole)
	if reasons := rules.EvaluateFirstDeploy(clean, s.deps.NowFunc(), policy); len(reasons) > 0 {
		decision.Reasons = append(decision.Reasons, reasons...)
		decision.Allowed, decision.Path = false, contracts.PathBlocked
	}
	return nil
}

func (s *AutomatedRollbackService) CheckFreezeGate(ctx context.Context, in contracts.PreflightInput) (contracts.PreflightDecision, error) {
	var decision contracts.PreflightDecision
	err := wrapService(ctx, "check_freeze_gate", func(ctx context.Context) error {
		clean, err := validateInput(ctx, in, contracts.ValidatePreflightInput)
		if err != nil {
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
		if err := s.deps.Policy.ValidateInconclusive(); err != nil {
			return instrument.Originate("internal", err)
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
		clean, err := validateInput(ctx, in, contracts.ValidateSignalInput)
		if err != nil {
			return err
		}
		ctx, pErr := s.policyFor(ctx, clean.TenantID)
		if pErr != nil {
			return pErr
		}
		clean = s.applySyntheticProbes(ctx, clean)
		return wrapRoleStep(ctx, "rules", "evaluate_signals", func(rctx context.Context) error {
			decision = rules.EvaluateSignals(clean, s.pol(ctx))
			var peerErr error
			decision, peerErr = s.applySharedCause(rctx, clean, decision)
			instrument.AddEvent(rctx, "rule.decision", attribute.String("verdict", string(decision.Verdict)), attribute.String("rule.id", string(decision.RuleID)))
			return peerErr
		})
	})
	return decision, err
}

func (s *AutomatedRollbackService) applySyntheticProbes(ctx context.Context, in contracts.SignalInput) contracts.SignalInput {
	if p := s.pol(ctx); s.deps.Probe == nil || p.ProbeThreshold <= 0 || in.SampleSize >= p.MinSample {
		return in
	}
	var res contracts.ProbeResult
	err := portStep(ctx, "probe.run_probes", func(pctx context.Context) error {
		var pErr error
		res, pErr = s.deps.Probe.RunProbes(pctx, in.TenantID, in.ServiceName, in.RolloutID)
		return pErr
	})
	if err != nil {
		recovered(ctx, err, "signal_errored")
		in.SignalErrored = true
		return in
	}
	in.SyntheticProbesConfigured = true
	if err := wrapRoleStep(ctx, "rules", "probes_healthy", func(rctx context.Context) error {
		in.ProbeFailed = !rules.ProbesHealthy(res, s.pol(ctx))
		instrument.AddEvent(rctx, "rule.decision", attribute.Bool("probe_failed", in.ProbeFailed))
		return nil
	}); err != nil {
		recovered(ctx, err, "signal_errored")
		in.SignalErrored = true
	}
	return in
}

func (s *AutomatedRollbackService) TriggerRollback(ctx context.Context, in contracts.TriggerRollbackInput) (contracts.RollbackEvent, error) {
	var out contracts.RollbackEvent
	err := wrapService(ctx, "trigger_rollback", func(ctx context.Context) error {
		if s.policyErr != nil {
			return s.policyErr
		}
		derived, dErr := s.resolveTrigger(ctx, in)
		if dErr != nil {
			return dErr
		}
		clean, err := validateInput(ctx, derived, contracts.ValidateTriggerRollbackInput)
		if err != nil {
			return err
		}
		ctx, pErr := s.policyFor(ctx, clean.TenantID)
		if pErr != nil {
			return pErr
		}
		ev, rErr := s.guardAndBegin(ctx, clean)
		if rErr != nil {
			return rErr
		}
		s.checkCorrelation(ctx, ev)
		s.deps.Spawn(context.WithoutCancel(ctx), func(bg context.Context) { s.runAbortPipeline(bg, ev, clean) })
		out = ev
		return nil
	})
	return out, err
}

func (s *AutomatedRollbackService) guardAndBegin(ctx context.Context, clean contracts.TriggerRollbackInput) (contracts.RollbackEvent, error) {
	fastTrack, err := s.triggerGuards(ctx, clean)
	if err != nil {
		return contracts.RollbackEvent{}, err
	}
	return s.beginRollback(ctx, clean, fastTrack)
}

func (s *AutomatedRollbackService) checkCorrelation(ctx context.Context, ev contracts.RollbackEvent) {
	if p := s.pol(ctx); p.CorrelationWindow <= 0 || p.ValidateCorrelation() != nil {
		return
	}
	recent, err := s.deps.Repo.ListRollbacks(ctx, ev.TenantID)
	if err != nil {
		recovered(ctx, err, "correlation_skipped")
		instrument.Log(ctx, observability.LogLevelWarn, "correlation check unavailable", observability.String("error", err.Error()))
		return
	}
	hit, msg := s.correlationStep(ctx, recent)
	if !hit {
		return
	}
	if aErr := s.deps.Repo.AppendOutboxEvent(ctx, ev.TenantID, ev.PublicID, string(contracts.LedgerEventPlatformIncident), map[string]string{"tenantId": ev.TenantID, "rollbackId": ev.PublicID, "reason": msg}); aErr != nil {
		recovered(ctx, aErr, "incident_event_dropped")
		instrument.Log(ctx, observability.LogLevelError, "platform incident event not recorded", observability.String("error", aErr.Error()))
	}
	s.notify(ctx, ev, contracts.RuleIDRB06, msg)
}

func (s *AutomatedRollbackService) correlationStep(ctx context.Context, recent []contracts.RollbackEvent) (hit bool, msg string) {
	_ = wrapRoleStep(ctx, "rules", "evaluate_correlation", func(rctx context.Context) error {
		hit, msg = rules.EvaluateCorrelation(recent, s.deps.NowFunc(), s.pol(ctx))
		instrument.AddEvent(rctx, "rule.decision", attribute.Bool("hit", hit))
		return nil
	})
	return hit, msg
}

func (s *AutomatedRollbackService) notify(ctx context.Context, ev contracts.RollbackEvent, rule contracts.RuleID, summary string) {
	if s.deps.Notifier == nil {
		return
	}
	n := contracts.Notification{TenantID: ev.TenantID, ServiceName: ev.ServiceName, PublicID: ev.PublicID, Summary: summary, RuleID: rule, RevertPRURL: ev.RevertPRURL, ForensicBundle: ev.ForensicBundleRef}
	err := portStep(ctx, "notifier.notify", func(pctx context.Context) error {
		return s.deps.Notifier.Notify(pctx, n)
	})
	if err != nil {
		recovered(ctx, err, "notification_dropped")
		instrument.Log(ctx, observability.LogLevelError, "on-call notification failed", observability.String("error", err.Error()))
	}
}

func (s *AutomatedRollbackService) checkPostPromotionRule(ctx context.Context, clean contracts.TriggerRollbackInput) (bool, error) {
	var fastTrack bool
	err := wrapRoleStep(ctx, "rules", "post_promotion", func(rctx context.Context) error {
		ok, ft, msg := rules.CanRollbackPostPromotion(clean, s.pol(ctx))
		fastTrack = ft
		instrument.AddEvent(rctx, "rule.decision", attribute.Bool("allowed", ok), attribute.Bool("fast_track", ft))
		if !ok {
			instrument.Log(rctx, observability.LogLevelWarn, "post-promotion rollback denied by RB-02", observability.String("service", clean.ServiceName))
			return instrument.Originate("rejected", sharederrors.NewRuleViolationError(string(contracts.RuleIDRB02), msg))
		}
		return nil
	})
	return fastTrack, err
}

func (s *AutomatedRollbackService) rejectActiveRollout(ctx context.Context, clean contracts.TriggerRollbackInput) error {
	items, err := s.deps.Repo.ListRollbacks(ctx, clean.TenantID)
	if err != nil {
		return err
	}
	for _, it := range items {
		if it.RolloutID == clean.RolloutID && !it.Status.IsTerminal() {
			return instrument.Originate("conflict", contracts.ErrRolloutAlreadyRollingBack)
		}
	}
	return nil
}

func (s *AutomatedRollbackService) beginRollback(ctx context.Context, clean contracts.TriggerRollbackInput, fastTrack bool) (contracts.RollbackEvent, error) {
	now := s.deps.NowFunc()
	ev := buildRollbackRecord(s.deps.IDFunc(), clean, fastTrack, now)
	return s.persistRollbackAndFreeze(ctx, ev, clean, now)
}

func (s *AutomatedRollbackService) runAbortPipeline(ctx context.Context, ev contracts.RollbackEvent, clean contracts.TriggerRollbackInput) {
	err := wrapService(ctx, "abort_pipeline", func(pctx context.Context) error {
		if cErr := s.completeAbort(pctx, &ev, clean); cErr != nil {
			if errors.Is(cErr, errRevertPRMissing) {
				return cErr
			}
			observability.RecordRollbackOutcome(string(ev.Mode), "failed")
			s.markRollbackFailed(pctx, &ev, cErr)
			return cErr
		}
		return nil
	})
	if err != nil {
		instrument.Log(ctx, observability.LogLevelError, "abort pipeline failed", observability.String("rollback_id", ev.ID), observability.String("error", err.Error()))
	}
}

func (s *AutomatedRollbackService) completeAbort(ctx context.Context, ev *contracts.RollbackEvent, clean contracts.TriggerRollbackInput) error {
	run, err := s.runAbortSteps(ctx, clean, ev.PublicID)
	if err != nil {
		return err
	}
	ev.ForensicBundleRef = run.bundleRef
	if err := s.advanceRollback(ctx, ev, contracts.RollbackStatusAborted, contracts.LedgerEventAborted); err != nil {
		return err
	}
	var prURL string
	err = portStep(ctx, "git_revert.open_signed_revert_pr", func(pctx context.Context) error {
		var gErr error
		prURL, gErr = s.deps.GitRevert.OpenSignedRevertPR(pctx, clean)
		return gErr
	})
	if err != nil {
		return err
	}
	if prURL == "" {
		return s.pageMissingRevertPR(ctx, ev)
	}
	ev.RevertPRURL = prURL
	return s.advanceRollback(ctx, ev, contracts.RollbackStatusRevertPROpened, contracts.LedgerEventRevertPROpened)
}

var errRevertPRMissing = errors.New("revert pull request url missing after abort")

func (s *AutomatedRollbackService) pageMissingRevertPR(ctx context.Context, ev *contracts.RollbackEvent) error {
	ev.PageOutcome = contracts.PageOutcomeOnCall
	observability.RecordRollbackOutcome(string(ev.Mode), "paged")
	s.notify(ctx, *ev, contracts.RuleIDRB04, errRevertPRMissing.Error())
	if err := s.advanceRollback(ctx, ev, contracts.RollbackStatusAborted, contracts.LedgerEventGitSyncPage); err != nil {
		return err
	}
	return instrument.Originate("unavailable", errRevertPRMissing)
}

func (s *AutomatedRollbackService) advanceRollback(ctx context.Context, ev *contracts.RollbackEvent, to contracts.RollbackStatus, event contracts.LedgerEvent) error {
	if err := wrapRoleStep(ctx, "machine", "transition", func(mctx context.Context) error {
		next, mErr := machines.Transition(ev.Status, to)
		instrument.AddEvent(mctx, "state.transition", attribute.String("from", string(ev.Status)), attribute.String("to", string(to)))
		ev.Status = next
		return instrument.Originate("conflict", mErr)
	}); err != nil {
		return err
	}
	ev.UpdatedAt = s.deps.NowFunc()
	if to == contracts.RollbackStatusAborted && ev.StableAt == nil {
		stable := ev.UpdatedAt
		ev.StableAt = &stable
	}
	if err := s.deps.Repo.UpdateRollbackStatus(ctx, *ev, string(event)); err != nil {
		return err
	}
	ev.Version++
	return nil
}

func (s *AutomatedRollbackService) markRollbackFailed(ctx context.Context, ev *contracts.RollbackEvent, cause error) {
	if err := s.advanceRollback(ctx, ev, contracts.RollbackStatusFailed, contracts.LedgerEventFailed); err != nil {
		instrument.Log(ctx, observability.LogLevelError, "rollback failure could not be recorded", observability.String("rollback_id", ev.ID), observability.String("cause", cause.Error()), observability.String("error", err.Error()))
	}
}

type abortRun struct {
	publicID  string
	pod       contracts.CanaryPod
	bundleRef string
	complete  bool
}

type stepFunc func(ctx context.Context, clean contracts.TriggerRollbackInput, run *abortRun) error

func (s *AutomatedRollbackService) runAbortSteps(ctx context.Context, clean contracts.TriggerRollbackInput, publicID string) (*abortRun, error) {
	run := &abortRun{publicID: publicID}
	for _, st := range workflows.BuildExecutionSteps(clean.Mode, clean.QuarantinePod) {
		if err := s.runWorkflowStep(ctx, st, clean, run); err != nil {
			return nil, err
		}
	}
	return run, nil
}

func (s *AutomatedRollbackService) stepHandlers() map[contracts.StepName]stepFunc {
	return map[contracts.StepName]stepFunc{
		contracts.StepSetCanaryWeightZero: func(c context.Context, in contracts.TriggerRollbackInput, _ *abortRun) error {
			return portStep(c, "rollout.set_canary_weight_zero", func(p context.Context) error {
				return s.deps.Rollout.SetCanaryWeightZero(p, in.TenantID, in.ServiceName, in.RolloutID)
			})
		},
		contracts.StepVerifyCanaryRPSZero: func(c context.Context, in contracts.TriggerRollbackInput, _ *abortRun) error {
			return s.checkCanaryDrained(c, in)
		},
		contracts.StepVerifyStableCapacity: func(c context.Context, in contracts.TriggerRollbackInput, _ *abortRun) error {
			return portStep(c, "rollout.verify_stable_capacity", func(p context.Context) error {
				return s.deps.Rollout.VerifyStableCapacity(p, in.TenantID, in.ServiceName, in.RolloutID)
			})
		},
		contracts.StepScaleDownCanary: func(c context.Context, in contracts.TriggerRollbackInput, _ *abortRun) error {
			if err := s.waitScaleDownDelay(c); err != nil {
				return err
			}
			return portStep(c, "rollout.scale_down_canary", func(p context.Context) error {
				return s.deps.Rollout.ScaleDownCanary(p, in.TenantID, in.ServiceName, in.RolloutID)
			})
		},
		contracts.StepCaptureForensics:     s.bestEffort(s.captureForensics),
		contracts.StepIsolateQuarantinePod: s.bestEffort(s.isolateForensicPod),
		contracts.StepDisableFeatureFlags:  s.bestEffort(s.disableFlags),
	}
}

func (s *AutomatedRollbackService) runWorkflowStep(ctx context.Context, st workflows.AbortStep, clean contracts.TriggerRollbackInput, run *abortRun) error {
	return wrapRoleStep(ctx, "workflow", string(st.Name), func(wctx context.Context) error {
		instrument.AddEvent(wctx, "workflow.step", attribute.String("step", string(st.Name)), attribute.String("rule.id", string(st.RuleID)))
		if handler, ok := s.stepHandlers()[st.Name]; ok {
			return handler(wctx, clean, run)
		}
		return nil
	})
}

func (s *AutomatedRollbackService) checkCanaryDrained(ctx context.Context, clean contracts.TriggerRollbackInput) error {
	if err := s.deps.Wait(ctx, s.pol(ctx).DrainDuration); err != nil {
		return err
	}
	var drained bool
	err := portStep(ctx, "signals.verify_canary_rps_zero", func(pctx context.Context) error {
		var sErr error
		drained, sErr = s.deps.Signals.VerifyCanaryRPSZero(pctx, clean.TenantID, clean.ServiceName, clean.RolloutID)
		return sErr
	})
	if err != nil {
		return err
	}
	if !drained {
		instrument.Log(ctx, observability.LogLevelWarn, "canary traffic drain incomplete", observability.String("service", clean.ServiceName))
		return instrument.Originate("conflict", sharederrors.NewConflictError("RB-01: canary request rate is not zero; scale-down blocked"))
	}
	return nil
}

func buildRollbackRecord(id string, clean contracts.TriggerRollbackInput, fastTrack bool, now time.Time) contracts.RollbackEvent {
	pubID := generatePublicID()
	return contracts.RollbackEvent{
		ID: id, PublicID: pubID, TenantID: clean.TenantID, ServiceName: clean.ServiceName,
		RolloutID: clean.RolloutID, AbortedSHA: clean.AbortedSHA, TargetSHA: clean.TargetSHA,
		Mode: clean.Mode, Status: contracts.RollbackStatusAborting, Reason: clean.Reason,
		FastTracked: fastTrack, DeployRunID: clean.DeployRunID, ImageDigest: clean.ImageDigest,
		CorrelationID: clean.CorrelationID, Version: 1, CreatedAt: now, UpdatedAt: now,
	}
}

func (s *AutomatedRollbackService) persistRollbackAndFreeze(ctx context.Context, ev contracts.RollbackEvent, clean contracts.TriggerRollbackInput, now time.Time) (contracts.RollbackEvent, error) {
	existing, err := s.deps.Repo.GetServiceFreeze(ctx, clean.TenantID, clean.ServiceName)
	if err != nil {
		return contracts.RollbackEvent{}, err
	}
	var freeze contracts.ServiceFreeze
	if err := wrapRoleStep(ctx, "rules", "apply_freeze_breaker", func(rctx context.Context) error {
		freeze = rules.ApplyRollbackToFreeze(existing, [2]string{s.deps.IDFunc(), clean.CorrelationID}, clean, now, s.pol(ctx))
		instrument.AddEvent(rctx, "rule.decision", attribute.String("breaker", string(freeze.BreakerState)), attribute.Int("window_count", freeze.RollbackCountInWindow))
		return nil
	}); err != nil {
		return contracts.RollbackEvent{}, err
	}
	if err := s.deps.Repo.SaveRollbackAndFreeze(ctx, ev, freeze, string(contracts.LedgerEventInitiated)); err != nil {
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
			return instrument.Originate("validation", vErr)
		}); err != nil {
			return err
		}
		ev, rErr := s.deps.Repo.GetRollbackByPublicID(ctx, tenantID, cleanID)
		out = ev
		return rErr
	})
	return out, err
}

func (s *AutomatedRollbackService) ListRollbacks(ctx context.Context, tenantID, lastID string, limit int) ([]contracts.RollbackEvent, error) {
	var out []contracts.RollbackEvent
	err := wrapService(ctx, "list_rollbacks", func(ctx context.Context) error {
		items, rErr := s.deps.Repo.PageRollbacks(ctx, tenantID, lastID, limit)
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
		clean, err := validateInput(ctx, in, contracts.ValidateReconcileGitInput)
		if err != nil {
			return err
		}
		ctx, pErr := s.policyFor(ctx, clean.TenantID)
		if pErr != nil {
			return pErr
		}
		ev, gErr := s.deps.Repo.GetRollbackByPublicID(ctx, clean.TenantID, clean.PublicID)
		if gErr != nil {
			return gErr
		}
		if err := requireVersion(clean.ExpectedVersion, ev.Version); err != nil {
			return err
		}
		if ev.Status.IsTerminal() {
			return instrument.Originate("conflict", contracts.ErrRollbackTerminal)
		}
		var synced bool
		syncErr := portStep(ctx, "gitops.verify_revision_synced", func(pctx context.Context) error {
			var vErr error
			synced, vErr = s.deps.GitOps.VerifyRevisionSynced(pctx, clean.TenantID, ev.ServiceName, clean.ArgoCDSyncedSHA)
			return vErr
		})
		if syncErr != nil {
			return syncErr
		}
		return s.applyReconciliation(ctx, ev, clean, synced, &out)
	})
	return out, err
}

func (s *AutomatedRollbackService) applyReconciliation(ctx context.Context, ev *contracts.RollbackEvent, clean contracts.ReconcileGitInput, synced bool, out *contracts.RollbackEvent) error {
	if ev.Status.IsTerminal() {
		return instrument.Originate("conflict", contracts.ErrRollbackTerminal)
	}
	target := contracts.RollbackStatusRevertPROpened
	if clean.RolloutHealthy && synced && clean.MergedSHA == clean.ArgoCDSyncedSHA {
		target = contracts.RollbackStatusRolledBack
	}
	if err := wrapRoleStep(ctx, "machine", "transition", func(mctx context.Context) error {
		instrument.Snapshot(mctx, "machine", instrument.SnapshotField{Key: "from", Value: ev.Status, Class: instrument.DataClassInternal})
		nextStatus, mErr := machines.Transition(ev.Status, target)
		instrument.AddEvent(mctx, "state.transition", attribute.String("from", string(ev.Status)), attribute.String("to", string(target)))
		if mErr != nil {
			return instrument.Originate("conflict", mErr)
		}
		ev.Status = nextStatus
		return nil
	}); err != nil {
		return err
	}
	ev.RevertPRURL, ev.ArgoCDSyncedSHA, ev.UpdatedAt = clean.RevertPRURL, clean.ArgoCDSyncedSHA, s.deps.NowFunc()
	eventType := s.gitSyncEvent(ctx, ev, target)
	if err := s.deps.Repo.UpdateRollbackStatus(ctx, *ev, string(eventType)); err != nil {
		return err
	}
	ev.Version++
	*out = *ev
	return nil
}

func (s *AutomatedRollbackService) gitSyncEvent(ctx context.Context, ev *contracts.RollbackEvent, target contracts.RollbackStatus) contracts.LedgerEvent {
	if target == contracts.RollbackStatusRolledBack {
		synced := ev.UpdatedAt
		ev.GitSyncedAt = &synced
		stable := stableOrCreated(ev)
		observability.RecordRollbackOutcome(string(ev.Mode), "rolled_back")
		observability.ObserveRollbackDetectToStable(stable.Sub(ev.CreatedAt))
		observability.ObserveRollbackGitSync(synced.Sub(stable))
		return contracts.LedgerEventGitReconciled
	}
	page, msg := s.gitSyncStep(ctx, ev)
	if page == contracts.PageOutcomeNone {
		return contracts.LedgerEventGitReconciled
	}
	ev.PageOutcome = page
	instrument.Log(ctx, observability.LogLevelWarn, msg, observability.String("service", ev.ServiceName))
	s.notify(ctx, *ev, contracts.RuleIDRB04, msg)
	observability.RecordRollbackOutcome(string(ev.Mode), "paged")
	return contracts.LedgerEventGitSyncPage
}

func (s *AutomatedRollbackService) gitSyncStep(ctx context.Context, ev *contracts.RollbackEvent) (page contracts.PageOutcome, msg string) {
	_ = wrapRoleStep(ctx, "rules", "evaluate_git_sync", func(rctx context.Context) error {
		page, msg = rules.EvaluateGitSync(stableOrCreated(ev), ev.UpdatedAt, s.pol(ctx))
		instrument.AddEvent(rctx, "rule.decision", attribute.String("page_outcome", string(page)))
		return nil
	})
	return page, msg
}

func (s *AutomatedRollbackService) GetServiceFreeze(ctx context.Context, tenantID, serviceName string) (*contracts.ServiceFreeze, error) {
	var out *contracts.ServiceFreeze
	err := wrapService(ctx, "get_service_freeze", func(ctx context.Context) error {
		svc, err := validateInput(ctx, serviceName, contracts.NormalizeServiceName)
		if err != nil {
			return err
		}
		freeze, err := s.deps.Repo.GetServiceFreeze(ctx, tenantID, svc)
		if err != nil {
			return err
		}
		if freeze == nil {
			return instrument.Originate("not_found", sharederrors.NewNotFoundError("service freeze record not found"))
		}
		out = freeze
		return nil
	})
	return out, err
}

func (s *AutomatedRollbackService) ResetBreaker(ctx context.Context, in contracts.ResetBreakerInput) (contracts.ServiceFreeze, error) {
	var out contracts.ServiceFreeze
	err := wrapService(ctx, "reset_breaker", func(ctx context.Context) error {
		clean, err := validateInput(ctx, in, contracts.ValidateResetBreakerInput)
		if err != nil {
			return err
		}
		freeze, gErr := s.deps.Repo.GetServiceFreeze(ctx, clean.TenantID, clean.ServiceName)
		if gErr != nil {
			return gErr
		}
		if freeze == nil {
			return instrument.Originate("not_found", sharederrors.NewNotFoundError("service freeze record not found"))
		}
		if err := requireVersion(clean.ExpectedVersion, freeze.Version); err != nil {
			return err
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
	if err := s.deps.Repo.ResetServiceBreaker(ctx, *freeze, string(contracts.LedgerEventBreakerReset)); err != nil {
		return err
	}
	freeze.Version++
	*out = *freeze
	return nil
}

func (s *AutomatedRollbackService) bestEffort(run stepFunc) stepFunc {
	return func(ctx context.Context, clean contracts.TriggerRollbackInput, abort *abortRun) error {
		err := wrapRoleStep(ctx, "workflow", "best_effort_step", func(bctx context.Context) error {
			return run(bctx, clean, abort)
		})
		if err != nil {
			recovered(ctx, err, "best_effort_continue")
			instrument.AddEvent(ctx, "workflow.step.degraded", attribute.String("error", err.Error()))
			instrument.Log(ctx, observability.LogLevelWarn, "best-effort abort step failed; abort continues", observability.String("service", clean.ServiceName), observability.String("error", err.Error()))
		}
		return nil
	}
}

func (s *AutomatedRollbackService) captureForensics(ctx context.Context, clean contracts.TriggerRollbackInput, run *abortRun) error {
	if s.deps.ForensicPods == nil || s.deps.ForensicTelemetry == nil || s.deps.ForensicStore == nil {
		return instrument.NewError("unavailable", "RB-10: forensic capture ports are not wired")
	}
	var pods []contracts.CanaryPod
	err := portStep(ctx, "forensic_pods.list_canary_pods", func(pctx context.Context) error {
		var lErr error
		pods, lErr = s.deps.ForensicPods.ListCanaryPods(pctx, clean.TenantID, clean.ServiceName, clean.RolloutID)
		return lErr
	})
	if err != nil || len(pods) == 0 {
		return firstNonNil(err, instrument.NewError("unavailable", "RB-10: no canary pod available to capture"))
	}
	run.pod = pods[0]
	var plan []contracts.ForensicArtifact
	if err := wrapRoleStep(ctx, "rules", "plan_forensic_artifacts", func(context.Context) error {
		plan = rules.PlanForensicArtifacts(clean.HeapDumpApprovedBy)
		return nil
	}); err != nil {
		return err
	}
	captured, firstErr := s.captureArtifacts(ctx, clean, run, plan)
	if err := wrapRoleStep(ctx, "rules", "forensic_capture_complete", func(rctx context.Context) error {
		run.complete = rules.ForensicCaptureComplete(plan, captured)
		instrument.AddEvent(rctx, "rule.decision", attribute.Bool("complete", run.complete))
		return nil
	}); err != nil {
		return err
	}
	return firstErr
}

func firstNonNil(errs ...error) error {
	for _, err := range errs {
		if err != nil {
			return err
		}
	}
	return nil
}

func (s *AutomatedRollbackService) captureArtifacts(ctx context.Context, clean contracts.TriggerRollbackInput, run *abortRun, plan []contracts.ForensicArtifact) ([]contracts.ForensicArtifact, error) {
	var captured []contracts.ForensicArtifact
	var firstErr error
	for _, artifact := range plan {
		ref, err := s.captureArtifact(ctx, clean, run, artifact)
		if err != nil {
			firstErr = firstNonNil(firstErr, err)
			continue
		}
		captured = append(captured, artifact)
		run.bundleRef = ref[:strings.LastIndex(ref, "/")]
	}
	return captured, firstErr
}

func (s *AutomatedRollbackService) captureArtifact(ctx context.Context, clean contracts.TriggerRollbackInput, run *abortRun, artifact contracts.ForensicArtifact) (string, error) {
	key, err := contracts.ForensicObjectKey(clean.TenantID, run.publicID, artifact)
	if err != nil {
		return "", instrument.Originate("validation", err)
	}
	data, err := s.collectArtifact(ctx, clean, run, artifact)
	if err != nil {
		return "", err
	}
	var ref string
	err = portStep(ctx, "forensic_store.put_object", func(pctx context.Context) error {
		var pErr error
		ref, pErr = s.deps.ForensicStore.PutObject(pctx, clean.TenantID, key, data)
		return pErr
	})
	return ref, err
}

func (s *AutomatedRollbackService) collectArtifact(ctx context.Context, clean contracts.TriggerRollbackInput, run *abortRun, artifact contracts.ForensicArtifact) ([]byte, error) {
	var data []byte
	err := portStep(ctx, "forensic_telemetry.collect", func(pctx context.Context) error {
		var cErr error
		data, cErr = s.readArtifact(pctx, clean, run, artifact)
		return cErr
	})
	return data, err
}

func (s *AutomatedRollbackService) readArtifact(ctx context.Context, clean contracts.TriggerRollbackInput, run *abortRun, artifact contracts.ForensicArtifact) ([]byte, error) {
	switch artifact {
	case contracts.ForensicArtifactLogs:
		return s.deps.ForensicPods.CollectPodLogs(ctx, run.pod.Name)
	case contracts.ForensicArtifactTraces:
		return s.deps.ForensicTelemetry.CollectTraces(ctx, clean.ServiceName)
	default:
		instrument.AddEvent(ctx, "forensic.profile", attribute.String("artifact", string(artifact)), attribute.String("heap_approved_by", clean.HeapDumpApprovedBy))
		return s.deps.ForensicTelemetry.CollectProfile(ctx, run.pod.IP, artifact)
	}
}

func (s *AutomatedRollbackService) WatchQuarantinedPods(ctx context.Context) error {
	return wrapService(ctx, "watch_quarantined_pods", func(sctx context.Context) error {
		return portStep(sctx, "forensic_pods.watch_quarantined_pods", s.deps.ForensicPods.WatchQuarantinedPods)
	})
}

func (s *AutomatedRollbackService) ReapExpiredQuarantines(ctx context.Context) (int, error) {
	var reaped int
	err := wrapService(ctx, "reap_expired_quarantines", func(ctx context.Context) error {
		var rErr error
		reaped, rErr = s.reapQuarantines(ctx)
		return rErr
	})
	return reaped, err
}

func (s *AutomatedRollbackService) reapQuarantines(ctx context.Context) (int, error) {
	var pods []contracts.QuarantinedPod
	err := portStep(ctx, "forensic_pods.list_quarantined_pods", func(pctx context.Context) error {
		var lErr error
		pods, lErr = s.deps.ForensicPods.ListQuarantinedPods(pctx)
		return lErr
	})
	if err != nil {
		return 0, err
	}
	now := s.deps.NowFunc()
	reaped := 0
	var failures []error
	for _, pod := range pods {
		if pod.ExpiresAt.IsZero() {
			failures = append(failures, instrument.NewError("internal", fmt.Sprintf("EC-R15: quarantined pod %s has no readable expiry; it is never reaped until fixed", pod.Name)))
			continue
		}
		expired := false
		if rErr := wrapRoleStep(ctx, "rules", "quarantine_expired", func(rctx context.Context) error {
			expired = rules.QuarantineExpired(pod, now)
			instrument.AddEvent(rctx, "rule.decision", attribute.Bool("expired", expired))
			return nil
		}); rErr != nil {
			failures = append(failures, rErr)
			continue
		}
		if !expired {
			continue
		}
		if dErr := portStep(ctx, "forensic_pods.delete_quarantined_pod", func(pctx context.Context) error {
			return s.deps.ForensicPods.DeleteQuarantinedPod(pctx, pod.Name)
		}); dErr != nil {
			failures = append(failures, fmt.Errorf("EC-R15: delete quarantined pod %s: %w", pod.Name, dErr))
			continue
		}
		reaped++
	}
	return reaped, errors.Join(failures...)
}

func (s *AutomatedRollbackService) isolateForensicPod(ctx context.Context, in contracts.TriggerRollbackInput, run *abortRun) error {
	if run.pod.Name == "" {
		return instrument.NewError("unavailable", "RB-11: no canary pod was found to quarantine")
	}
	return portStep(ctx, "forensic_pods.isolate_canary_pod", func(pctx context.Context) error {
		return s.deps.ForensicPods.IsolateCanaryPod(pctx, in.TenantID, in.RolloutID, run.pod.Name, s.pol(ctx).QuarantineTTL)
	})
}

func (s *AutomatedRollbackService) disableFlags(ctx context.Context, clean contracts.TriggerRollbackInput, _ *abortRun) error {
	if len(clean.FeatureFlags) == 0 {
		return nil
	}
	if s.deps.Flags == nil {
		return instrument.NewError("unavailable", "D-RB-FLAGS: no feature-flag provider is wired")
	}
	return portStep(ctx, "flags.disable_flags", func(pctx context.Context) error {
		return s.deps.Flags.DisableFlags(pctx, clean.TenantID, clean.ServiceName, clean.FeatureFlags)
	})
}

func (s *AutomatedRollbackService) applySharedCause(ctx context.Context, in contracts.SignalInput, decision contracts.SignalDecision) (contracts.SignalDecision, error) {
	if !decision.ShouldAbort || decision.RuleID != contracts.RuleIDRB07 || in.Dependency == "" {
		return decision, nil
	}
	if err := s.pol(ctx).ValidatePeerCheck(); err != nil {
		return decision, instrument.Originate("internal", err)
	}
	if s.deps.Peers == nil {
		return decision, instrument.NewError("unavailable", "EC-R02: peer signals port is not wired")
	}
	var peers []contracts.PeerSample
	err := portStep(ctx, "peers.peer_error_samples", func(pctx context.Context) error {
		var pErr error
		peers, pErr = s.deps.Peers.PeerErrorSamples(pctx, in.TenantID, in.Dependency, in.ServiceName)
		return pErr
	})
	if err != nil {
		recovered(ctx, err, "abort_decision_stands")
		instrument.Log(ctx, observability.LogLevelWarn, "peer check unavailable; abort decision stands", observability.String("service", in.ServiceName), observability.String("error", err.Error()))
		return decision, nil
	}
	return rules.EvaluateSharedDependency(decision, peers, s.pol(ctx)), nil
}

func stableOrCreated(ev *contracts.RollbackEvent) time.Time {
	if ev.StableAt != nil {
		return *ev.StableAt
	}
	return ev.CreatedAt
}

// requireVersion rejects a write whose If-Match version is no longer the stored one; zero means no precondition.
func requireVersion(expected, current int64) error {
	if expected != 0 && expected != current {
		return instrument.Originate("conflict", sharederrors.NewPreconditionFailedError("If-Match does not match the current version"))
	}
	return nil
}
