/*
ALGORITHM & ARCHITECTURE BLUEPRINT: DEPLOYMENT ORCHESTRATOR OUTCOME RECOVERY (V.3 role 07)

 1. Role:
    - Finalizes runs whose workflow never recorded an outcome within the configured recovery window,
    writing the failed process_outcome + outbox event under the same keys record-outcome uses.
 2. Invariants:
    - Never re-provisions; skips runs that already have an outcome row; zero goroutines (G-11).
*/
package service

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"internal-developer-platform/src/features/deployment-orchestrator/internal/contracts"
	"internal-developer-platform/src/features/deployment-orchestrator/internal/domain/machines"
	"internal-developer-platform/src/features/deployment-orchestrator/internal/domain/rules"
	"internal-developer-platform/src/features/deployment-orchestrator/internal/infrastructure/ports"
	"internal-developer-platform/src/infra/observability/instrument"
)

const (
	outcomeRecoveryReason  = "outcome recording did not complete within the recovery window"
	outcomeRecoveryOutcome = "failed"
	outcomeRecoveryEvent   = "deployment-orchestrator.deploy-workload.failed.v1"
)

func (s *DeploymentOrchestratorService) WithOutcomeRecovery(window time.Duration, batch int) *DeploymentOrchestratorService {
	s.recoveryWindow = window
	s.recoveryBatch = batch
	return s
}

func (s *DeploymentOrchestratorService) RecoverStaleOutcomes(ctx context.Context) (int, error) {
	return instrument.SpanResult(ctx, "deployment-orchestrator.recover_stale_outcomes.service", func(ctx context.Context) (int, error) {
		lister, hasLister := s.repo.(ports.OutcomeRecoveryPort)
		ledger, hasLedger := s.repo.(ports.OrchestrationDurabilityPort)
		if !hasLister || !hasLedger || s.recoveryWindow <= 0 || s.recoveryBatch <= 0 {
			return 0, nil
		}
		runs, err := lister.ListRunsAwaitingOutcome(ctx, time.Now().UTC().Add(-s.recoveryWindow), s.recoveryBatch)
		if err != nil {
			return 0, err
		}
		recovered := 0
		var errs []error
		for _, run := range runs {
			if recErr := s.recoverRunOutcome(ctx, ledger, run); recErr != nil {
				errs = append(errs, recErr)
				continue
			}
			recovered++
		}
		return recovered, errors.Join(errs...)
	})
}

type atomicRunOutcomeRepo interface {
	SaveRunOutcomeAndOutbox(ctx context.Context, run contracts.DeploymentRun, outcome contracts.ProcessOutcomeRecord, event contracts.OutboxEventRecord, stepRec *contracts.StepResultRecord) error
}

func (s *DeploymentOrchestratorService) recoverRunOutcome(ctx context.Context, ledger ports.OrchestrationDurabilityPort, run contracts.DeploymentRun) error {
	if err := machines.Transition(&run, contracts.RunStatusFailed); err != nil {
		return err
	}
	now := time.Now().UTC()
	run.FailureReason = outcomeRecoveryReason
	run.UpdatedAt = now
	payload, err := json.Marshal(run.WithoutPersonalData())
	if err != nil {
		return err
	}
	outcome := contracts.ProcessOutcomeRecord{
		ID: "pout_" + run.ID, TenantID: run.TenantID, ProcessID: rules.ProcessIDDeployWorkload,
		InstanceID: run.ID, RunID: run.ID, Outcome: outcomeRecoveryOutcome, Reason: outcomeRecoveryReason,
		EndpointURL: run.EndpointURL, Stages: run.Stages, RecordedAt: now,
	}
	event := contracts.OutboxEventRecord{
		ID: "ev_" + run.ID + "_" + outcomeRecoveryOutcome, TenantID: run.TenantID, AggregateID: run.ID,
		EventType: outcomeRecoveryEvent, SchemaVersion: "v1", Visibility: "internal", PayloadJSON: payload, OccurredAt: now,
	}
	fctx, cancel := s.finalizeCtx(ctx)
	defer cancel()
	if atomic, ok := s.repo.(atomicRunOutcomeRepo); ok {
		return atomic.SaveRunOutcomeAndOutbox(fctx, run, outcome, event, nil)
	}
	if err := ledger.SaveOutcomeAndOutbox(fctx, outcome, event); err != nil {
		return err
	}
	return s.repo.UpdateRun(fctx, run)
}
