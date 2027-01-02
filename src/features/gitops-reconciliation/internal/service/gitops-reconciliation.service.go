// Package service provides the pure domain orchestrator for GitOps Reconciliation.
//
// Architectural Blueprint:
// - S1 Command: TriggerReconciliation, IngestWebhook, ConfigureSecretMechanism
// - S2 Query: GetReconciliation, ListReconciliations, InspectDrift, GetSecretMechanismConfig, ValidateSecretManifest
// - Enforces OpenTelemetry end-to-end child tracing (RunTraced / WithSpan), tenant isolation, and Inversion of Control.
// - Depends strictly on abstract outbound ports (GitOpsStorePort, ArgoCDClientPort, SecretMechanismPort).
// - Zero inline comments inside method bodies; execution is traced and returns typed errors.
package service

import (
	"context"
	"encoding/json"
	stderrors "errors"
	"fmt"
	"time"

	"go.opentelemetry.io/otel/attribute"

	"internal-developer-platform/src/features/gitops-reconciliation/internal/contracts"
	"internal-developer-platform/src/features/gitops-reconciliation/internal/domain/machines"
	"internal-developer-platform/src/features/gitops-reconciliation/internal/domain/rules"
	"internal-developer-platform/src/features/gitops-reconciliation/internal/domain/workflows"
	"internal-developer-platform/src/features/gitops-reconciliation/internal/infrastructure/ports"
	"internal-developer-platform/src/infra/observability"
	"internal-developer-platform/src/infra/observability/instrument"
	"internal-developer-platform/src/shared/errors"
	"internal-developer-platform/src/shared/ids"
)

const (
	SpanPrefixGitOps        = "gitops.reconciliation"
	MaxPageSize             = 100
	DefaultPageSize         = 50
	MaxCASRetries           = 3
	defaultWebhookRetention = 14 * 24 * time.Hour
)

type GitOpsReconciliationService struct {
	store         ports.GitOpsStorePort
	argoCD        ports.ArgoCDClientPort
	secretPort    ports.SecretMechanismPort
	outboxPort    ports.OutboxPort
	webhookInbox  ports.WebhookInboxPort
	taskLeasePort ports.TaskLeaseGuardPort
	maxAttempts   int
}

func NewGitOpsReconciliationService(store ports.GitOpsStorePort, argoCD ports.ArgoCDClientPort) *GitOpsReconciliationService {
	var inbox ports.WebhookInboxPort
	if w, ok := store.(ports.WebhookInboxPort); ok {
		inbox = w
	}
	return &GitOpsReconciliationService{
		store:        store,
		argoCD:       argoCD,
		webhookInbox: inbox,
	}
}

func (s *GitOpsReconciliationService) SetSecretAdapter(port ports.SecretMechanismPort) {
	s.secretPort = port
}

func (s *GitOpsReconciliationService) SetOutboxPort(port ports.OutboxPort) {
	s.outboxPort = port
}

func (s *GitOpsReconciliationService) SetWebhookInboxPort(port ports.WebhookInboxPort) {
	s.webhookInbox = port
}

// SetWebhookMaxAttempts stops retrying a webhook after this many failures; 0 retries forever.
func (s *GitOpsReconciliationService) SetWebhookMaxAttempts(attempts int) {
	s.maxAttempts = attempts
}

func (s *GitOpsReconciliationService) SetTaskLeasePort(port ports.TaskLeaseGuardPort) {
	s.taskLeasePort = port
}

func (s *GitOpsReconciliationService) TriggerReconciliation(ctx context.Context, cmd contracts.SyncCommand) (*contracts.SyncResult, error) {
	return observability.RunTraced(ctx, SpanPrefixGitOps+".trigger", func(ctx context.Context) (*contracts.SyncResult, error) {
		lastGoodRev, manifests, replay, err := s.prepareSyncExecution(ctx, cmd)
		if err != nil || replay != nil {
			return replay, err
		}
		return s.runSyncLifecycle(ctx, cmd, lastGoodRev, manifests)
	}, attribute.String("tenant.id", cmd.TenantID), attribute.String("service.id", cmd.ServiceID), attribute.String("app.name", cmd.AppName), attribute.String("target.revision", cmd.TargetRevision))
}

func (s *GitOpsReconciliationService) prepareSyncExecution(ctx context.Context, cmd contracts.SyncCommand) (string, []rules.ResourceManifest, *contracts.SyncResult, error) {
	if err := contracts.ValidateSyncCommand(cmd); err != nil {
		return "", nil, nil, err
	}
	if err := s.evaluateReconciliationPolicyGates(ctx, cmd); err != nil {
		return "", nil, nil, err
	}
	if replay, err := s.checkIdempotencyReplay(ctx, cmd); replay != nil || err != nil {
		return "", nil, replay, err
	}
	if err := s.ensureNoConcurrentSync(ctx, cmd); err != nil {
		return "", nil, nil, err
	}
	manifests, err := s.validateManifestsAndGuardrails(ctx, cmd)
	if err != nil {
		return "", nil, nil, err
	}
	return s.resolveLastGoodRevision(ctx, cmd), manifests, nil, nil
}

func (s *GitOpsReconciliationService) executeReconciliationPlan(ctx context.Context, manifests []rules.ResourceManifest) workflows.WorkflowExecution {
	ctx, span := observability.GetTracer().StartSpan(ctx, "gitops.workflow.execute_plan",
		attribute.Int("manifest.count", len(manifests)),
	)
	defer span.End()
	batches := workflows.PlanWaveBatches(workflows.PlanReconciliationDAG(manifests))
	instrument.SetAttrs(ctx, attribute.Int("wave.batch_count", len(batches)))
	return workflows.ExecuteReconciliationPlan(manifests)
}

func (s *GitOpsReconciliationService) runSyncLifecycle(ctx context.Context, cmd contracts.SyncCommand, lastGoodRev string, manifests []rules.ResourceManifest) (*contracts.SyncResult, error) {
	execution := s.executeReconciliationPlan(ctx, manifests)
	record := buildInitialRecord(cmd, lastGoodRev)
	if err := s.store.Save(ctx, record); err != nil {
		return nil, err
	}
	inProgressPhase, err := s.advanceSyncStateMachine(ctx, record.SyncPhase, machines.EventStartSync)
	if err != nil {
		return nil, err
	}
	record.SyncPhase = inProgressPhase
	hooksApplied, appHealth, syncErr := s.dispatchArgoCDSync(ctx, cmd)
	if rules.ShouldTriggerRollback(syncErr, appHealth, lastGoodRev) {
		recordRecovered(ctx, syncErr)
		return s.executeStatefulRollback(ctx, &record, lastGoodRev, syncErr)
	}
	if syncErr != nil {
		return nil, s.handleFailedSync(ctx, &record, inProgressPhase, cmd.TargetRevision, syncErr)
	}
	return s.finalizeSuccessRecord(ctx, &record, inProgressPhase, execution, hooksApplied)
}

func (s *GitOpsReconciliationService) IngestWebhook(
	ctx context.Context,
	in contracts.WebhookIngressInput,
) (*contracts.GitOpsWebhookResult, error) {
	return observability.RunTraced(ctx, SpanPrefixGitOps+".webhook", func(ctx context.Context) (*contracts.GitOpsWebhookResult, error) {
		if s.webhookInbox == nil {
			return nil, errors.NewDownstreamUnavailableError("webhook inbox store is not configured")
		}
		if err := contracts.ValidateWebhookPayload(in.Payload); err != nil {
			return nil, err
		}
		if err := s.persistWebhookInbox(ctx, in); err != nil {
			return nil, err
		}
		return &contracts.GitOpsWebhookResult{
			Accepted: true, RefreshedApps: make([]string, 0), TriggeredSyncs: make([]string, 0),
			Message: fmt.Sprintf("webhook queued for async processing on branch %s", in.Payload.Branch),
		}, nil
	}, attribute.String("repository.url", in.Payload.RepositoryURL), attribute.String("branch", in.Payload.Branch), attribute.String("commit.sha", in.Payload.CommitSHA))
}

func (s *GitOpsReconciliationService) persistWebhookInbox(ctx context.Context, in contracts.WebhookIngressInput) error {
	now := time.Now().UTC()
	retention := in.Retention
	if retention <= 0 {
		retention = defaultWebhookRetention
	}
	rec := contracts.WebhookInboxRecord{
		TenantID: in.TenantID, ID: in.DeliveryKey, DeliveryKey: in.DeliveryKey,
		RepositoryURL: in.Payload.RepositoryURL, Branch: in.Payload.Branch, CommitSHA: in.Payload.CommitSHA,
		Body: in.Body, ReceivedAt: now, ExpiresAt: now.Add(retention),
	}
	ev := contracts.OutboxEvent{
		ID: fmt.Sprintf("evt-wh-%s", ids.Hex(13)), TenantID: in.TenantID, AggregateID: in.DeliveryKey,
		EventType: contracts.OutboxEventWebhookReceived, AppName: in.Payload.Branch,
		Revision: in.Payload.CommitSHA, OccurredAt: now,
	}
	return s.webhookInbox.SaveWebhookInboxWithOutbox(ctx, rec, ev)
}

func (s *GitOpsReconciliationService) ProcessPendingWebhooks(ctx context.Context, limit int) (int, error) {
	return observability.RunTraced(ctx, SpanPrefixGitOps+".process_webhook_inbox", func(ctx context.Context) (int, error) {
		if s.webhookInbox == nil {
			return 0, errors.NewDownstreamUnavailableError("webhook inbox store is not configured")
		}
		items, err := s.webhookInbox.FetchPendingWebhooks(ctx, s.maxAttempts, limit)
		if err != nil {
			return 0, err
		}
		processed := 0
		var failures []error
		for _, item := range items {
			pErr := instrument.Span(ctx, contracts.SpanWebhookInboxItem, func(itemCtx context.Context) error {
				return s.processSingleWebhook(itemCtx, item)
			})
			if pErr != nil {
				failures = append(failures, pErr)
				continue
			}
			processed++
		}
		return processed, stderrors.Join(failures...)
	}, attribute.Int("webhook_inbox.batch_limit", limit))
}

func (s *GitOpsReconciliationService) processSingleWebhook(ctx context.Context, item contracts.WebhookInboxRecord) error {
	evCtx := observability.WithTenantID(ctx, item.TenantID)
	var payload contracts.GitOpsWebhookPayload
	if err := json.Unmarshal(item.Body, &payload); err != nil {
		err = instrument.FromExternal(err)
		return stderrors.Join(err, s.webhookInbox.MarkWebhookFailed(evCtx, item.TenantID, item.ID))
	}
	if _, err := s.argoCD.RefreshAppsForRepo(evCtx, payload.RepositoryURL, payload.Branch); err != nil {
		return stderrors.Join(err, s.webhookInbox.MarkWebhookFailed(evCtx, item.TenantID, item.ID))
	}
	return s.webhookInbox.MarkWebhookProcessed(evCtx, item.TenantID, item.ID)
}

func (s *GitOpsReconciliationService) InspectDrift(
	ctx context.Context,
	tenantID string,
	reconciliationID string,
) (*contracts.DetailedDriftReport, error) {
	return observability.RunTraced(ctx, SpanPrefixGitOps+".inspect_drift", func(ctx context.Context) (*contracts.DetailedDriftReport, error) {
		record, err := s.store.GetByID(ctx, tenantID, reconciliationID)
		if err != nil {
			return nil, err
		}
		if record == nil {
			return nil, errors.NewNotFoundError("reconciliation record not found")
		}

		return s.argoCD.GetDetailedDrift(ctx, record.AppName, record.TargetRevision)
	},
		attribute.String("tenant.id", tenantID),
		attribute.String("reconciliation.id", reconciliationID),
	)
}

func (s *GitOpsReconciliationService) ValidateSecretManifest(
	ctx context.Context,
	mechanism contracts.SecretMechanismType,
	hasPlaintextData bool,
	pluginInjectsValues bool,
) contracts.SecretSyncValidationResult {
	res, _ := observability.RunTraced(ctx, SpanPrefixGitOps+".validate_secret_manifest", func(ctx context.Context) (contracts.SecretSyncValidationResult, error) {
		return rules.EvaluateSecretInGitOpsPath(mechanism, hasPlaintextData, pluginInjectsValues), nil
	}, attribute.String("secret.mechanism", string(mechanism)))
	return res
}

func (s *GitOpsReconciliationService) ConfigureSecretMechanism(
	ctx context.Context,
	cfg contracts.SecretBackendConfig,
) (*contracts.SecretBackendConfig, error) {
	return observability.RunTraced(ctx, SpanPrefixGitOps+".configure_secret_mechanism", func(ctx context.Context) (*contracts.SecretBackendConfig, error) {
		if s.secretPort == nil {
			return nil, errors.NewInternalError("secret mechanism port not configured")
		}
		if err := rules.ValidateSecretMechanismConfig(cfg); err != nil {
			return nil, err
		}
		return s.secretPort.ConfigureSecretMechanism(ctx, cfg)
	},
		attribute.String("tenant.id", cfg.TenantID),
		attribute.String("secret.mechanism", string(cfg.Mechanism)),
	)
}

func (s *GitOpsReconciliationService) GetSecretMechanismConfig(
	ctx context.Context,
	tenantID string,
) (*contracts.SecretBackendConfig, error) {
	return observability.RunTraced(ctx, SpanPrefixGitOps+".get_secret_mechanism_config", func(ctx context.Context) (*contracts.SecretBackendConfig, error) {
		if s.secretPort == nil {
			return nil, errors.NewInternalError("secret mechanism port not configured")
		}
		return s.secretPort.GetSecretMechanismConfig(ctx, tenantID)
	}, attribute.String("tenant.id", tenantID))
}

func (s *GitOpsReconciliationService) GetReconciliation(ctx context.Context, tenantID string, id string) (*contracts.ReconciliationRecord, error) {
	return observability.RunTraced(ctx, SpanPrefixGitOps+".get", func(ctx context.Context) (*contracts.ReconciliationRecord, error) {
		if tenantID == "" || id == "" {
			return nil, errors.NewValidationError("tenantId and id are required")
		}
		return s.store.GetByID(ctx, tenantID, id)
	},
		attribute.String("tenant.id", tenantID),
		attribute.String("reconciliation.id", id),
	)
}

func (s *GitOpsReconciliationService) ListReconciliations(ctx context.Context, filter contracts.FilterCriteria) ([]contracts.ReconciliationRecord, error) {
	return observability.RunTraced(ctx, SpanPrefixGitOps+".list", func(ctx context.Context) ([]contracts.ReconciliationRecord, error) {
		if filter.TenantID == "" {
			return nil, errors.NewValidationError("tenantId is required")
		}
		scoped := applyFilterAllowlist(filter)
		return s.store.List(ctx, scoped)
	},
		attribute.String("tenant.id", filter.TenantID),
		attribute.String("service.id", filter.ServiceID),
	)
}

func (s *GitOpsReconciliationService) evaluateReconciliationPolicyGates(ctx context.Context, cmd contracts.SyncCommand) error {
	return observability.WithSpan(ctx, SpanPrefixGitOps+".policy_gates", func(ctx context.Context) error {
		if err := rules.EvaluateSourceTrust(cmd.ProjectEnforcesSig, cmd.CommitSigned, cmd.AllowedSigningKey, cmd.RoleReviewed); err != nil {
			return err
		}
		if err := rules.EvaluateSyncWindow(cmd.AllowWindowExists, cmd.InAllowWindow, cmd.InDenyWindow, cmd.IsManualSync, cmd.WindowAllowsManual); err != nil {
			return err
		}
		if !rules.ShouldRetryFailedSHA(cmd.TargetRevision, cmd.LastFailedSHA) {
			return errors.NewConflictError("sync refused: target revision matches last failed SHA — resolve the failure before retrying")
		}
		if err := rules.EvaluateBreakGlassAutoSyncGuard(cmd.EmergencyChangePending, cmd.EmergencyCommittedAndSigned); err != nil {
			return err
		}
		return s.checkTaskLeaseGate(ctx, cmd)
	}, attribute.String("app.name", cmd.AppName))
}

func (s *GitOpsReconciliationService) checkTaskLeaseGate(ctx context.Context, cmd contracts.SyncCommand) error {
	if s.taskLeasePort == nil || (!cmd.TaskLeaseRequired && cmd.LeaseToken == "" && !cmd.TokenExpired && !cmd.LeaseExpired) {
		return nil
	}
	leaseRes, leaseErr := instrument.SpanResult(ctx, contracts.SpanTaskLease, func(ctx context.Context) (ports.TaskLeaseResult, error) {
		return s.taskLeasePort.EvaluateTaskLease(ctx, ports.TaskLeaseRequest{
			TenantID: cmd.TenantID, TaskType: "gitops.reconcile",
			LeaseToken: cmd.LeaseToken, TokenExpired: cmd.TokenExpired, LeaseExpired: cmd.LeaseExpired,
		})
	})
	if leaseErr != nil {
		return leaseErr
	}
	if !leaseRes.Granted {
		return errors.NewUnauthorizedError(leaseRes.Reason)
	}
	return nil
}

func (s *GitOpsReconciliationService) checkIdempotencyReplay(ctx context.Context, cmd contracts.SyncCommand) (*contracts.SyncResult, error) {
	existing, err := s.store.GetByIdempotencyKey(ctx, cmd.TenantID, cmd.IdempotencyKey)
	if err != nil || existing == nil {
		return nil, err
	}
	return &contracts.SyncResult{
		Reconciliation: *existing,
		AppliedHooks:   0,
		Message:        "idempotent replay",
	}, nil
}

func (s *GitOpsReconciliationService) ensureNoConcurrentSync(ctx context.Context, cmd contracts.SyncCommand) error {
	records, err := s.store.List(ctx, contracts.FilterCriteria{
		TenantID:  cmd.TenantID,
		ServiceID: cmd.ServiceID,
		Limit:     10,
	})
	if err != nil {
		return err
	}
	for _, r := range records {
		if r.AppName == cmd.AppName && !rules.CanInitiateSync(r.SyncPhase) {
			return errors.NewConflictError("concurrent reconciliation already in progress for app: " + cmd.AppName)
		}
	}
	return nil
}

func (s *GitOpsReconciliationService) resolveLastGoodRevision(ctx context.Context, cmd contracts.SyncCommand) string {
	if cmd.LastKnownGoodRevision != "" {
		return cmd.LastKnownGoodRevision
	}
	latestSynced, err := s.store.GetLatestSyncedRecord(ctx, cmd.TenantID, cmd.ServiceID)
	if err != nil {
		recordRecovered(ctx, err)
		return ""
	}
	if latestSynced != nil {
		return latestSynced.CurrentRevision
	}
	return ""
}

func (s *GitOpsReconciliationService) validateManifestsAndGuardrails(ctx context.Context, cmd contracts.SyncCommand) ([]rules.ResourceManifest, error) {
	return observability.RunTraced(ctx, SpanPrefixGitOps+".validate_manifests", func(ctx context.Context) ([]rules.ResourceManifest, error) {
		manifests, _, err := s.argoCD.DiffManifests(ctx, cmd.AppName, cmd.TargetRevision)
		if err != nil {
			return nil, err
		}
		for _, m := range manifests {
			if err := s.validateSingleManifestGuardrail(ctx, cmd, m); err != nil {
				return nil, err
			}
		}
		return manifests, nil
	}, attribute.String("app.name", cmd.AppName), attribute.String("target.revision", cmd.TargetRevision))
}

func (s *GitOpsReconciliationService) validateSingleManifestGuardrail(ctx context.Context, cmd contracts.SyncCommand, m rules.ResourceManifest) error {
	if err := rules.ValidateTenantProjectGuardrails(true, m.Kind); err != nil {
		return err
	}
	if m.Kind == "Secret" {
		if err := s.validateSecretManifestRule(ctx, cmd.TenantID, m); err != nil {
			return err
		}
	}
	if ownerApp, exists := cmd.OwnerAppMap[m.Kind+"/"+m.Name]; exists {
		if err := rules.ValidateSharedResourceOwnership(ownerApp, cmd.AppName); err != nil {
			return err
		}
	}
	if cmd.Prune {
		return rules.ValidatePruneSafety(m.Kind, m.Annotations)
	}
	return nil
}

func (s *GitOpsReconciliationService) validateSecretManifestRule(ctx context.Context, tenantID string, m rules.ResourceManifest) error {
	mech := contracts.SecretMechanismSealedSecrets
	if s.secretPort != nil {
		cfg, cfgErr := s.secretPort.GetSecretMechanismConfig(ctx, tenantID)
		if cfgErr != nil {
			recordRecovered(ctx, cfgErr)
		} else if cfg != nil {
			mech = cfg.Mechanism
		}
	}
	hasPlaintext := m.Annotations != nil && m.Annotations["gitops.idp/has-plaintext-secret"] == "true"
	if secRes := rules.EvaluateSecretInGitOpsPath(mech, hasPlaintext, false); !secRes.Allowed {
		return errors.NewForbiddenError(secRes.Reason)
	}
	return nil
}

func buildInitialRecord(cmd contracts.SyncCommand, lastGoodRev string) contracts.ReconciliationRecord {
	now := time.Now().UTC()
	return contracts.ReconciliationRecord{
		ID:                    cmd.ID,
		TenantID:              cmd.TenantID,
		ServiceID:             cmd.ServiceID,
		AppName:               cmd.AppName,
		TargetRevision:        cmd.TargetRevision,
		CurrentRevision:       "",
		LastKnownGoodRevision: lastGoodRev,
		SyncPhase:             contracts.SyncPhasePending,
		HealthStatus:          contracts.HealthStatusProgressing,
		RollbackTriggered:     false,
		IdempotencyKey:        cmd.IdempotencyKey,
		Version:               1,
		CreatedAt:             now,
		UpdatedAt:             now,
	}
}

func (s *GitOpsReconciliationService) advanceSyncStateMachine(ctx context.Context, current contracts.SyncPhase, event machines.TransitionEvent) (contracts.SyncPhase, error) {
	return observability.RunTraced(ctx, SpanPrefixGitOps+".state_transition", func(ctx context.Context) (contracts.SyncPhase, error) {
		return machines.TransitionSyncState(current, event)
	}, attribute.String("sync.phase.from", string(current)), attribute.String("sync.event", string(event)))
}

func (s *GitOpsReconciliationService) dispatchArgoCDSync(ctx context.Context, cmd contracts.SyncCommand) (int, contracts.HealthStatus, error) {
	var hooksApplied int
	var appHealth contracts.HealthStatus = contracts.HealthStatusHealthy
	var syncErr error

	syncErr = observability.WithSpan(ctx, SpanPrefixGitOps+".argocd_sync", func(ctx context.Context) error {
		hooksApplied, syncErr = s.argoCD.TriggerSync(ctx, cmd.AppName, cmd.TargetRevision, cmd.Prune, cmd.DryRun)
		if syncErr == nil {
			_, health, _, err := s.argoCD.GetApplicationStatus(ctx, cmd.AppName)
			if err != nil {
				recordRecovered(ctx, err)
			} else {
				appHealth = health
			}
		}
		return syncErr
	}, attribute.String("app.name", cmd.AppName), attribute.String("target.revision", cmd.TargetRevision))

	return hooksApplied, appHealth, syncErr
}

type atomicGitOpsOutboxStore interface {
	UpdateWithOutbox(ctx context.Context, record contracts.ReconciliationRecord, event contracts.OutboxEvent) error
}

func buildGitOpsOutboxEvent(eventType contracts.OutboxEventType, record contracts.ReconciliationRecord) contracts.OutboxEvent {
	return contracts.OutboxEvent{
		ID: fmt.Sprintf("evt-%s-%s", record.ID, ids.Hex(13)), TenantID: record.TenantID,
		AggregateID: record.ID, EventType: eventType, AppName: record.AppName,
		Revision: record.CurrentRevision, OccurredAt: time.Now().UTC(),
	}
}

func (s *GitOpsReconciliationService) updateWithOutbox(ctx context.Context, opName string, eventType contracts.OutboxEventType, record *contracts.ReconciliationRecord) error {
	ev := buildGitOpsOutboxEvent(eventType, *record)
	if atomic, ok := s.store.(atomicGitOpsOutboxStore); ok {
		return s.retryTransaction(ctx, opName, func(txCtx context.Context) error {
			return atomic.UpdateWithOutbox(txCtx, *record, ev)
		})
	}
	if err := s.retryTransaction(ctx, opName, func(txCtx context.Context) error { return s.store.Update(txCtx, *record) }); err != nil {
		return err
	}
	if s.outboxPort == nil {
		return nil
	}
	return s.outboxPort.Enqueue(ctx, ev)
}

func (s *GitOpsReconciliationService) handleFailedSync(
	ctx context.Context,
	record *contracts.ReconciliationRecord,
	inProgressPhase contracts.SyncPhase,
	targetRevision string,
	syncErr error,
) error {
	failedPhase, err := machines.TransitionSyncState(inProgressPhase, machines.EventFailSync)
	if err != nil {
		return stderrors.Join(syncErr, err)
	}
	record.SyncPhase = failedPhase
	record.HealthStatus = contracts.HealthStatusDegraded
	record.LastFailedSHA = targetRevision
	if err := s.retryTransaction(ctx, "update_failed", func(txCtx context.Context) error {
		record.Version = record.Version + 1
		ev := buildGitOpsOutboxEvent(contracts.OutboxEventReconciliationFailed, *record)
		if atomic, ok := s.store.(atomicGitOpsOutboxStore); ok {
			return atomic.UpdateWithOutbox(txCtx, *record, ev)
		}
		if err := s.store.Update(txCtx, *record); err != nil {
			return err
		}
		return s.enqueueOutbox(txCtx, ev)
	}); err != nil {
		return err
	}
	return contracts.WithCause(errors.NewConflictError("argocd sync failed: "+syncErr.Error()), syncErr)
}

func (s *GitOpsReconciliationService) finalizeSuccessRecord(
	ctx context.Context,
	record *contracts.ReconciliationRecord,
	inProgressPhase contracts.SyncPhase,
	execution workflows.WorkflowExecution,
	hooksApplied int,
) (*contracts.SyncResult, error) {
	finalPhase, err := s.advanceSyncStateMachine(ctx, inProgressPhase, machines.EventCompleteSync)
	if err != nil {
		return nil, err
	}
	record.SyncPhase = finalPhase
	record.HealthStatus = workflows.DetermineFinalHealth(executionHasFailure(execution))
	record.CurrentRevision = record.TargetRevision
	if err := s.updateWithOutbox(ctx, "update_synced", contracts.OutboxEventReconciliationSucceeded, record); err != nil {
		return nil, err
	}
	record.Version++
	return &contracts.SyncResult{Reconciliation: *record, AppliedHooks: hooksApplied, Message: "reconciliation completed successfully"}, nil
}

func executionHasFailure(execution workflows.WorkflowExecution) bool {
	for _, step := range execution.Steps {
		if !step.Passed {
			return true
		}
	}
	return false
}

func (s *GitOpsReconciliationService) executeStatefulRollback(
	ctx context.Context,
	record *contracts.ReconciliationRecord,
	restoreRevision string,
	cause error,
) (*contracts.SyncResult, error) {
	return observability.RunTraced(ctx, SpanPrefixGitOps+".rollback", func(ctx context.Context) (*contracts.SyncResult, error) {
		rollingBackPhase, err := s.transitionToRollingBack(ctx, record)
		if err != nil {
			return nil, err
		}
		return s.completeRollbackRecord(ctx, record, rollingBackPhase, restoreRevision, cause)
	},
		attribute.String("tenant.id", record.TenantID),
		attribute.String("service.id", record.ServiceID),
		attribute.String("failed.revision", record.TargetRevision),
		attribute.String("restored.revision", restoreRevision),
	)
}

func (s *GitOpsReconciliationService) transitionToRollingBack(ctx context.Context, record *contracts.ReconciliationRecord) (contracts.SyncPhase, error) {
	rollingBackPhase, err := machines.TransitionSyncState(record.SyncPhase, machines.EventTriggerRollback)
	if err != nil {
		return "", err
	}
	record.SyncPhase = rollingBackPhase
	record.RollbackTriggered = true
	if err := s.updateWithOutbox(ctx, "update_rolling_back", contracts.OutboxEventRollbackTriggered, record); err != nil {
		return "", err
	}
	return rollingBackPhase, nil
}

func (s *GitOpsReconciliationService) completeRollbackRecord(
	ctx context.Context,
	record *contracts.ReconciliationRecord,
	rollingBackPhase contracts.SyncPhase,
	restoreRevision string,
	cause error,
) (*contracts.SyncResult, error) {
	causeMsg := "deployment health check failed"
	if cause != nil {
		causeMsg = cause.Error()
	}
	record.RollbackDetails = &contracts.RollbackResult{
		PreviousRevision: record.TargetRevision, RestoredRevision: restoreRevision, Reason: causeMsg, Success: true,
	}
	restoredPhase, err := machines.TransitionSyncState(rollingBackPhase, machines.EventCompleteRollback)
	if err != nil {
		return nil, err
	}
	record.SyncPhase, record.HealthStatus, record.CurrentRevision = restoredPhase, contracts.HealthStatusHealthy, restoreRevision
	record.Version++
	if err := s.retryTransaction(ctx, "update_rollback_complete", func(txCtx context.Context) error {
		return s.store.Update(txCtx, *record)
	}); err != nil {
		return nil, err
	}
	return &contracts.SyncResult{
		Reconciliation: *record, AppliedHooks: 1, Message: fmt.Sprintf("deployment failed; recorded rollback to %s", restoreRevision),
	}, nil
}

func (s *GitOpsReconciliationService) retryTransaction(ctx context.Context, opName string, fn func(ctx context.Context) error) error {
	return observability.WithSpan(ctx, SpanPrefixGitOps+".retry_tx."+opName, func(txCtx context.Context) error {
		var lastErr error
		for attempt := 1; attempt <= MaxCASRetries; attempt++ {
			lastErr = instrument.Span(txCtx, contracts.SpanRetryAttempt, fn, attribute.Int("retry.attempt", attempt))
			if lastErr == nil {
				return nil
			}
			if !errors.IsConflictError(lastErr) {
				return lastErr
			}
		}
		return lastErr
	}, attribute.String("tx.operation", opName))
}

func (s *GitOpsReconciliationService) enqueueOutbox(ctx context.Context, ev contracts.OutboxEvent) error {
	if s.outboxPort == nil {
		return nil
	}
	return observability.WithSpan(ctx, SpanPrefixGitOps+".outbox_emit", func(outboxCtx context.Context) error {
		return s.outboxPort.Enqueue(outboxCtx, ev)
	}, attribute.String("outbox.event_type", string(ev.EventType)), attribute.String("aggregate.id", ev.AggregateID))
}

func (s *GitOpsReconciliationService) RelayPendingOutboxEvents(
	ctx context.Context, limit int, publishFn func(ctx context.Context, event contracts.OutboxEvent) error,
) (int, error) {
	return observability.RunTraced(ctx, SpanPrefixGitOps+".outbox_relay", func(ctx context.Context) (int, error) {
		if publishFn == nil {
			return 0, errors.NewDownstreamUnavailableError("outbox publisher is not configured")
		}
		if s.outboxPort == nil {
			err := errors.NewInternalError("outbox port not configured")
			observability.GetLogger().Error(ctx, "outbox relay failed: outbox port not configured", observability.String("error", err.Error()))
			return 0, err
		}
		events, err := s.fetchOutboxBatch(ctx, limit)
		if err != nil {
			return 0, err
		}
		observability.CurrentSpan(ctx).SetAttributes(attribute.Int("outbox.fetched_count", len(events)))
		return s.relayOutboxBatch(ctx, events, publishFn)
	}, attribute.Int("outbox.batch_limit", limit))
}

func (s *GitOpsReconciliationService) fetchOutboxBatch(ctx context.Context, limit int) ([]contracts.OutboxEvent, error) {
	return observability.RunTraced(ctx, SpanPrefixGitOps+".outbox_relay.fetch", func(fetchCtx context.Context) ([]contracts.OutboxEvent, error) {
		fetched, fetchErr := s.outboxPort.FetchUnpublished(fetchCtx, limit)
		if fetchErr != nil {
			observability.GetLogger().Error(fetchCtx, "failed to fetch unpublished outbox events",
				observability.Int("batch_limit", limit), observability.String("error", fetchErr.Error()))
			return nil, fetchErr
		}
		observability.CurrentSpan(fetchCtx).SetAttributes(attribute.Int("outbox.fetched_count", len(fetched)))
		return fetched, nil
	}, attribute.Int("outbox.batch_limit", limit))
}

func (s *GitOpsReconciliationService) relayOutboxBatch(ctx context.Context, events []contracts.OutboxEvent, publishFn func(context.Context, contracts.OutboxEvent) error) (int, error) {
	relayed := 0
	var failed []error
	blocked := map[[2]string]bool{}
	for _, ev := range events {
		aggregate := [2]string{ev.TenantID, ev.AggregateID}
		if blocked[aggregate] {
			continue
		}
		published, err := s.relaySingleOutboxEvent(ctx, ev, publishFn)
		if err == nil {
			relayed++
			continue
		}
		failed = append(failed, err)
		if published {
			break
		}
		blocked[aggregate] = true
	}
	observability.CurrentSpan(ctx).SetAttributes(attribute.Int("outbox.relayed_count", relayed))
	return relayed, stderrors.Join(failed...)
}

func (s *GitOpsReconciliationService) relaySingleOutboxEvent(
	ctx context.Context, ev contracts.OutboxEvent, publishFn func(ctx context.Context, event contracts.OutboxEvent) error,
) (published bool, err error) {
	eventCtx := observability.WithTenantID(ctx, ev.TenantID)
	err = observability.WithSpan(eventCtx, SpanPrefixGitOps+".outbox_relay.process_event", func(evCtx context.Context) error {
		if err := publishOutboxEvent(evCtx, ev, publishFn); err != nil {
			return err
		}
		published = true
		if err := s.outboxPort.MarkPublished(evCtx, ev.ID); err != nil {
			observability.GetLogger().Error(evCtx, "failed to mark gitops outbox event published",
				observability.String("event_id", ev.ID), observability.String("event_type", string(ev.EventType)), observability.String("error", err.Error()))
			return err
		}
		observability.GetLogger().Info(evCtx, "relayed gitops outbox event",
			observability.String("event_id", ev.ID), observability.String("event_type", string(ev.EventType)),
			observability.String("aggregate_id", ev.AggregateID), observability.String("app_name", ev.AppName), observability.String("revision", ev.Revision))
		return nil
	},
		attribute.String("tenant.id", ev.TenantID), attribute.String("outbox.event_id", ev.ID),
		attribute.String("outbox.event_type", string(ev.EventType)), attribute.String("aggregate.id", ev.AggregateID),
		attribute.String("app.name", ev.AppName), attribute.String("git.revision", ev.Revision),
	)
	return published, err
}

func publishOutboxEvent(ctx context.Context, ev contracts.OutboxEvent, publishFn func(context.Context, contracts.OutboxEvent) error) error {
	if publishFn == nil {
		return errors.NewDownstreamUnavailableError("outbox publisher is not configured")
	}
	return observability.WithSpan(ctx, SpanPrefixGitOps+".outbox_relay.publish", func(pubCtx context.Context) error {
		origin := instrument.ExtractMap(pubCtx, map[string]string{"traceparent": ev.Traceparent})
		pubErr := instrument.ProducerSpan(origin, SpanPrefixGitOps+".outbox_relay.publish", func(c context.Context) error {
			return publishFn(c, ev)
		})
		if pubErr != nil {
			observability.GetLogger().Error(pubCtx, "failed to publish gitops outbox event",
				observability.String("event_id", ev.ID), observability.String("event_type", string(ev.EventType)),
				observability.String("aggregate_id", ev.AggregateID), observability.String("error", pubErr.Error()))
			return pubErr
		}
		return nil
	}, attribute.String("outbox.event_id", ev.ID), attribute.String("outbox.event_type", string(ev.EventType)))
}

func (s *GitOpsReconciliationService) ExecuteFleetRingRollout(ctx context.Context, cmd contracts.FleetRolloutCommand) (*contracts.FleetRolloutResult, error) {
	return observability.RunTraced(ctx, SpanPrefixGitOps+".fleet_rollout", func(ctx context.Context) (*contracts.FleetRolloutResult, error) {
		if cmd.TenantID == "" || cmd.AppName == "" || cmd.TargetRevision == "" {
			return nil, errors.NewValidationError("tenantId, appName, and targetRevision are required").At("appName", "targetRevision")
		}
		return s.runFleetRingPhases(ctx, cmd)
	}, attribute.String("tenant.id", cmd.TenantID), attribute.String("app.name", cmd.AppName))
}

func (s *GitOpsReconciliationService) runFleetRingPhases(ctx context.Context, cmd contracts.FleetRolloutCommand) (*contracts.FleetRolloutResult, error) {
	ringOrder := []contracts.ClusterRing{
		contracts.ClusterRingCanary, contracts.ClusterRingStaging, contracts.ClusterRingProdWave1, contracts.ClusterRingProdWave2,
	}
	result := &contracts.FleetRolloutResult{
		AppName: cmd.AppName, TargetRevision: cmd.TargetRevision, Results: make([]contracts.FleetTargetResult, 0, len(cmd.Targets)),
	}
	for _, ring := range ringOrder {
		ringResults := s.executeSingleRing(ctx, cmd, ring)
		result.Results = append(result.Results, ringResults...)
		if len(ringResults) > 0 {
			if err := rules.EvaluateFleetRingHealth(ringResults); err != nil {
				result.Halted, result.HaltedRing = true, ring
				return result, err
			}
		}
	}
	return result, nil
}

func (s *GitOpsReconciliationService) executeSingleRing(ctx context.Context, cmd contracts.FleetRolloutCommand, ring contracts.ClusterRing) []contracts.FleetTargetResult {
	var ringResults []contracts.FleetTargetResult
	for _, target := range cmd.Targets {
		if target.Ring != ring {
			continue
		}
		clusterApp := cmd.AppName + "-" + target.ClusterName
		_, syncErr := s.argoCD.TriggerSync(ctx, clusterApp, cmd.TargetRevision, false, false)
		phase, health, errMsg := contracts.SyncPhaseSynced, contracts.HealthStatusHealthy, ""
		if syncErr != nil {
			recordRecovered(ctx, syncErr)
			phase, health, errMsg = contracts.SyncPhaseFailed, contracts.HealthStatusDegraded, "sync failed"
		} else if _, h, _, hErr := s.argoCD.GetApplicationStatus(ctx, clusterApp); hErr != nil {
			recordRecovered(ctx, hErr)
		} else {
			health = h
		}
		ringResults = append(ringResults, contracts.FleetTargetResult{
			ClusterName: target.ClusterName, Ring: ring, SyncPhase: phase, HealthStatus: health, Error: errMsg,
		})
	}
	return ringResults
}

func recordRecovered(ctx context.Context, err error) {
	var origin interface{ OriginSpanID() string }
	var attrs []attribute.KeyValue
	if stderrors.As(err, &origin) {
		attrs = append(attrs, attribute.String("app.error.origin_span_id", origin.OriginSpanID()))
	}
	instrument.AddEvent(ctx, "error.recovered", attrs...)
}

func applyFilterAllowlist(filter contracts.FilterCriteria) contracts.FilterCriteria {
	if filter.Limit <= 0 {
		filter.Limit = DefaultPageSize
	} else if filter.Limit > MaxPageSize {
		filter.Limit = MaxPageSize
	}
	if filter.Offset < 0 {
		filter.Offset = 0
	}
	return filter
}
